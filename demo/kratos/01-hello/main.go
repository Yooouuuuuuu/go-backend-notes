package main

import (
	"context"
	"os"

	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

type HelloReply struct {
	Message string `json:"message"`
}

func main() {
	logger := log.NewStdLogger(os.Stdout)

	// server 層：建立 HTTP server，掛上 middleware
	srv := khttp.NewServer(
		khttp.Address(":8000"),
		khttp.Middleware(recovery.Recovery()),
	)

	// 手寫一條路由。正式專案裡這段是 proto 產生的（講義 4.3）
	r := srv.Route("/")
	r.GET("/hello/{name}", func(ctx khttp.Context) error {
		name := ctx.Vars().Get("name")                      // 解碼路徑參數
		khttp.SetOperation(ctx, "/lab.v1.Greeter/SayHello") // 記下 operation
		h := ctx.Middleware(func(ctx context.Context, req interface{}) (interface{}, error) {
			// 最內層：相當於你的 service 方法
			return &HelloReply{Message: "hello " + req.(string)}, nil
		})
		out, err := h(ctx, name) // 穿過 middleware 鏈
		if err != nil {
			return err // 交給 ErrorEncoder
		}
		return ctx.Result(200, out) // 編碼成 JSON
	})

	// App 負責啟動所有 server，並在收到結束訊號時優雅關閉
	app := kratos.New(
		kratos.Name("kratos-lab"),
		kratos.Logger(logger),
		kratos.Server(srv),
	)
	if err := app.Run(); err != nil {
		panic(err)
	}
}