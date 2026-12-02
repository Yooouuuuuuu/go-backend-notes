package main

import (
	"context"
	"fmt"
	nethttp "net/http"

	"github.com/go-kratos/kratos/v2"
	kerrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// layer 產生一個只會印出「前半／後半」的 middleware
func layer(name string) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req interface{}) (interface{}, error) {
			fmt.Println("  ", name, "前半")
			reply, err := next(ctx, req)
			fmt.Println("  ", name, "後半，err =", err)
			return reply, err
		}
	}
}

// gate 在名字是 blocked 時直接回錯誤，不呼叫 next
func gate() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req interface{}) (interface{}, error) {
			if req.(string) == "blocked" {
				fmt.Println("   gate 擋下，不往內走")
				return nil, kerrors.Forbidden("BLOCKED", "this name is blocked")
			}
			return next(ctx, req)
		}
	}
}

// filter 是 net/http 層級的處理，在路由與解碼之前
func filter(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		fmt.Println("Filter 前半：", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
		fmt.Println("Filter 後半")
	})
}

func main() {
	srv := khttp.NewServer(
		khttp.Address(":8000"),
		khttp.Filter(filter),
		khttp.Middleware(layer("A"), layer("B"), gate(), layer("C")),
	)

	srv.Route("/").GET("/hello/{name}", func(ctx khttp.Context) error {
		khttp.SetOperation(ctx, "/lab.v1.Greeter/SayHello")
		h := ctx.Middleware(func(ctx context.Context, req interface{}) (interface{}, error) {
			fmt.Println("      業務方法執行")
			return map[string]string{"message": "hello " + req.(string)}, nil
		})
		out, err := h(ctx, ctx.Vars().Get("name"))
		if err != nil {
			return err
		}
		return ctx.Result(200, out)
	})

	if err := kratos.New(kratos.Server(srv)).Run(); err != nil {
		panic(err)
	}
}