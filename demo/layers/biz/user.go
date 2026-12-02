// demo/layers/biz/user.go
package biz

import (
	"errors"
	"fmt"
)

// 步驟 1：資料的欄位
type User struct {
	ID   int64
	Name string
}

// 步驟 2：規格。我需要有人能幫我查和存
type UserRepo interface {
	FindByName(name string) (*User, error)
	Save(u *User) error
}

var ErrNameTaken = errors.New("名稱已被使用")

// 步驟 3：執行者，以及它帶著的工具
type UserUsecase struct {
	repo UserRepo // 只認得介面，不知道背後是什麼
}

// 步驟 4：建立執行者
func NewUserUsecase(repo UserRepo) *UserUsecase {
	return &UserUsecase{repo: repo}
}

// 步驟 5：執行者做的事。業務規則：名稱至少 3 個字、不能重複
func (uc *UserUsecase) Register(name string) (*User, error) {
	if len(name) < 3 {
		return nil, fmt.Errorf("名稱太短：%q", name)
	}
	if existing, _ := uc.repo.FindByName(name); existing != nil {
		return nil, ErrNameTaken
	}
	u := &User{Name: name}
	if err := uc.repo.Save(u); err != nil {
		return nil, err
	}
	return u, nil
}
