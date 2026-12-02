// demo/layers/data/user.go
package data

import (
	"fmt"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/layers/biz"
)

// 用 map 假裝是資料庫
type userRepo struct {
	rows   map[string]*biz.User
	nextID int64
}

// 回傳型別是 biz.UserRepo：編譯器在這裡檢查 userRepo 有沒有符合規格
func NewUserRepo() biz.UserRepo {
	return &userRepo{rows: map[string]*biz.User{}, nextID: 1}
}

func (r *userRepo) FindByName(name string) (*biz.User, error) {
	fmt.Println("  [data] SELECT ... WHERE name =", name)
	return r.rows[name], nil
}

func (r *userRepo) Save(u *biz.User) error {
	u.ID = r.nextID
	r.nextID++
	r.rows[u.Name] = u
	fmt.Println("  [data] INSERT ...", u.Name, "→ id", u.ID)
	return nil
}
