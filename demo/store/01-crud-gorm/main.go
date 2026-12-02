// store/01-crud-gorm/main.go
package main

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

// ===== biz：跟原本的實驗 1 完全相同 =====

type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type UserRepo interface {
	Create(ctx context.Context, name string) (*User, error)
	FindByID(ctx context.Context, id int64) (*User, error)
}

var (
	ErrNameTooShort = kerrors.BadRequest("NAME_TOO_SHORT", "name must be at least 3 characters")
	ErrNameTaken    = kerrors.Conflict("NAME_TAKEN", "name already taken")
	ErrUserNotFound = kerrors.NotFound("USER_NOT_FOUND", "user not found")
)

type UserUsecase struct{ repo UserRepo }

func (uc *UserUsecase) Register(ctx context.Context, name string) (*User, error) {
	if len(name) < 3 {
		return nil, ErrNameTooShort
	}
	return uc.repo.Create(ctx, name)
}

func (uc *UserUsecase) Get(ctx context.Context, id int64) (*User, error) {
	return uc.repo.FindByID(ctx, id)
}

// ===== data：用 GORM 實作 =====

// PO：對應資料表。gorm 標籤告訴 GORM 欄位的規則
type userPO struct {
	ID        int64  `gorm:"primaryKey;autoIncrement"`
	Name      string `gorm:"size:64;uniqueIndex;not null"`
	CreatedAt time.Time
}

func (userPO) TableName() string { return "gorm_users" }

type userRepo struct{ db *gorm.DB }

func NewUserRepo(db *gorm.DB) UserRepo { return &userRepo{db: db} }

func (r *userRepo) Create(ctx context.Context, name string) (*User, error) {
	po := userPO{Name: name}
	// 沒有寫 SQL。WithContext(ctx) 不能省，省了就不受逾時控制
	if err := r.db.WithContext(ctx).Create(&po).Error; err != nil {
		var me *gomysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 {
			return nil, ErrNameTaken
		}
		return nil, err
	}
	return &User{ID: po.ID, Name: po.Name}, nil // PO → DO
}

func (r *userRepo) FindByID(ctx context.Context, id int64) (*User, error) {
	var po userPO
	err := r.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &User{ID: po.ID, Name: po.Name}, nil
}

// ===== main =====

func main() {
	gdb, err := gorm.Open(mysql.Open(lab.MySQLDSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info), // 印出每一句 SQL
	})
	if err != nil {
		panic(err)
	}
	// GORM 底下還是 database/sql 的連線池，取出來設定與監看
	sqlDB, err := gdb.DB()
	if err != nil {
		panic(err)
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(10)

	// 依 struct 自動建表
	if err := gdb.AutoMigrate(&userPO{}); err != nil {
		panic(err)
	}

	uc := &UserUsecase{repo: NewUserRepo(gdb)}

	srv := khttp.NewServer(khttp.Address(":8000"), khttp.Timeout(2*time.Second))
	r := srv.Route("/")
	lab.Route(r, "/users/add", "/lab.v1.User/Add", func(ctx context.Context, q url.Values) (any, error) {
		return uc.Register(ctx, q.Get("name"))
	})
	lab.Route(r, "/users/get", "/lab.v1.User/Get", func(ctx context.Context, q url.Values) (any, error) {
		id, err := strconv.ParseInt(q.Get("id"), 10, 64)
		if err != nil {
			return nil, kerrors.BadRequest("INVALID_ID", "id must be a number")
		}
		return uc.Get(ctx, id)
	})

	lab.Watch(sqlDB, nil)
	lab.Run(srv)
}