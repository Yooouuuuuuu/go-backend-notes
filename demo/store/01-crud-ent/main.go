// store/01-crud-ent/main.go
package main

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"entgo.io/ent/dialect"
	entdriver "entgo.io/ent/dialect/sql"
	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/01-crud-ent/ent"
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

// ===== data：用 ent 實作 =====

type userRepo struct{ client *ent.Client }

func NewUserRepo(client *ent.Client) UserRepo { return &userRepo{client: client} }

func (r *userRepo) Create(ctx context.Context, name string) (*User, error) {
	// SetName 是依 schema 產生的方法。欄位名打錯會編譯失敗
	u, err := r.client.User.Create().SetName(name).Save(ctx)
	if err != nil {
		if ent.IsConstraintError(err) { // 違反唯一索引等限制
			return nil, ErrNameTaken
		}
		return nil, err
	}
	return &User{ID: int64(u.ID), Name: u.Name}, nil // ent 的物件 → DO
}

func (r *userRepo) FindByID(ctx context.Context, id int64) (*User, error) {
	u, err := r.client.User.Get(ctx, int(id))
	if ent.IsNotFound(err) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &User{ID: int64(u.ID), Name: u.Name}, nil
}

// ===== main =====

func main() {
	db := lab.OpenMySQL(10) // 同一個 database/sql 連線池

	// 把連線池交給 ent 使用。Debug() 會印出每一句 SQL
	client := ent.NewClient(ent.Driver(entdriver.OpenDB(dialect.MySQL, db))).Debug()

	// 依 schema 自動建表
	if err := client.Schema.Create(context.Background()); err != nil {
		panic(err)
	}

	uc := &UserUsecase{repo: NewUserRepo(client)}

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

	lab.Watch(db, nil)
	lab.Run(srv)
}