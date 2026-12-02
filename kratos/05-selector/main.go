package main

import (
	"context"

	"github.com/go-kratos/kratos/v2"
	kerrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware"
	"github.com/go-kratos/kratos/v2/middleware/selector"
	"github.com/go-kratos/kratos/v2/transport"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

const (
	opLogin   = "/lab.v1.User/Login"
	opProfile = "/lab.v1.User/GetProfile"
)

// auth 檢查 Authorization header。真實專案這裡是 JWT 或簽名驗證
func auth() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req interface{}) (interface{}, error) {
			tr, ok := transport.FromServerContext(ctx) // 從 ctx 取出這次請求的傳輸資訊
			if !ok || tr.RequestHeader().Get("Authorization") != "Bearer secret" {
				return nil, kerrors.Unauthorized("UNAUTHORIZED", "missing or invalid token")
			}
			return next(ctx, req)
		}
	}
}

func route(op, message string) khttp.HandlerFunc {
	return func(ctx khttp.Context) error {
		khttp.SetOperation(ctx, op)
		h := ctx.Middleware(func(ctx context.Context, req interface{}) (interface{}, error) {
			return map[string]string{"operation": op, "message": message}, nil
		})
		out, err := h(ctx, nil)
		if err != nil {
			return err
		}
		return ctx.Result(200, out)
	}
}

func main() {
	srv := khttp.NewServer(
		khttp.Address(":8000"),
		khttp.Middleware(
			selector.Server(auth()).
				Match(func(ctx context.Context, operation string) bool {
					return operation != opLogin // true 代表要套用 auth；登入不套用
				}).
				Build(),
		),
	)
	r := srv.Route("/")
	r.GET("/login", route(opLogin, "不需要 token"))
	r.GET("/profile", route(opProfile, "需要 token 才看得到"))

	if err := kratos.New(kratos.Server(srv)).Run(); err != nil {
		panic(err)
	}
}