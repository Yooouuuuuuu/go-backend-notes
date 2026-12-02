// demo/layers/cmd/main.go
package main

import (
	"fmt"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/layers/biz"
	"github.com/Yooouuuuuuu/go-backend-notes/demo/layers/data"
)

func main() {
	repo := data.NewUserRepo()     // 先建 data
	uc := biz.NewUserUsecase(repo) // 再把它交給 biz

	for _, name := range []string{"alice", "al", "alice"} {
		u, err := uc.Register(name)
		if err != nil {
			fmt.Println("註冊", name, "失敗：", err)
			continue
		}
		fmt.Println("註冊", name, "成功，id =", u.ID)
	}
}
