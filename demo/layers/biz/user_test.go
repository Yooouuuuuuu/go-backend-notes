package biz

import (
	"errors"
	"testing"
)

// 假的 repo：用 map 存資料。有 FindByName 和 Save 兩個 method，所以自動符合 UserRepo
type fakeRepo struct {
	rows   map[string]*User
	nextID int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{rows: map[string]*User{}, nextID: 1}
}

func (r *fakeRepo) FindByName(name string) (*User, error) {
	return r.rows[name], nil
}

func (r *fakeRepo) Save(u *User) error {
	u.ID = r.nextID
	r.nextID++
	r.rows[u.Name] = u
	return nil
}

func TestRegister(t *testing.T) {
	uc := NewUserUsecase(newFakeRepo()) // 傳進去的是假的 repo，不需要 DB

	u, err := uc.Register("alice")
	if err != nil || u.ID != 1 {
		t.Fatalf("第一次註冊應該成功，得到 %v, %v", u, err)
	}
	if _, err := uc.Register("al"); err == nil {
		t.Fatal("名稱太短應該失敗")
	}
	if _, err := uc.Register("alice"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("名稱重複應該回傳 ErrNameTaken，得到 %v", err)
	}
}
