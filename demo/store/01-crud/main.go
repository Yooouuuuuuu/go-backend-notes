// store/01-crud/main.go
package main

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strconv"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/go-sql-driver/mysql"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

// ===== biz：業務物件、repo 介面、業務規則 =====

type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type UserRepo interface {
	Create(ctx context.Context, name string) (*User, error)
	FindByID(ctx context.Context, id int64) (*User, error)
}

// 業務錯誤用 Kratos 的錯誤，才會有狀態碼與 reason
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

// ===== data：用 SQL 實作 repo 介面 =====

type userRepo struct{ db *sql.DB }

func NewUserRepo(db *sql.DB) UserRepo { return &userRepo{db: db} }

func (r *userRepo) Create(ctx context.Context, name string) (*User, error) {
	// ? 是參數的位置，值另外傳，不拼進 SQL 字串
	res, err := r.db.ExecContext(ctx, "INSERT INTO users (name) VALUES (?)", name)
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 { // 1062 = 違反唯一索引
			return nil, ErrNameTaken
		}
		return nil, err // 其他錯誤原樣往上，會變成 500
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &User{ID: id, Name: name}, nil
}

func (r *userRepo) FindByID(ctx context.Context, id int64) (*User, error) {
	var u User
	err := r.db.QueryRowContext(ctx, "SELECT id, name FROM users WHERE id = ?", id).Scan(&u.ID, &u.Name)
	if errors.Is(err, sql.ErrNoRows) { // 查不到資料
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// ===== main：建表、組裝、註冊路由 =====

func main() {
	db := lab.OpenMySQL(10)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS users (
		id   BIGINT AUTO_INCREMENT PRIMARY KEY,
		name VARCHAR(64) NOT NULL UNIQUE,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		panic(err)
	}

	uc := &UserUsecase{repo: NewUserRepo(db)}

	srv := khttp.NewServer(khttp.Address(":8000"), khttp.Timeout(2*time.Second))
	r := srv.Route("/")

	// 為了能直接用 curl 測，新增也用 GET。正式的 API 新增要用 POST。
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

	lab.Watch(db, nil)
	lab.Run(srv)
}