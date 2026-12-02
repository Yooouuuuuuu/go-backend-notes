package main

import (
	"context"
	"fmt"
	"time"

	"github.com/go-kratos/kratos/v2"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// 不理會 ctx：模擬忘了把 ctx 傳給資料庫呼叫
func ignoreCtx(ctx context.Context) (interface{}, error) {
	time.Sleep(3 * time.Second)
	return map[string]string{"result": "done after 3s"}, nil
}

// 遵守 ctx：模擬 QueryRowContext(ctx, ...) 這類會感知期限的呼叫
func respectCtx(ctx context.Context) (interface{}, error) {
	select {
	case <-time.After(3 * time.Second):
		return map[string]string{"result": "done after 3s"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func route(op string, fn func(context.Context) (interface{}, error)) khttp.HandlerFunc {
	return func(ctx khttp.Context) error {
		khttp.SetOperation(ctx, op)
		h := ctx.Middleware(func(ctx context.Context, req interface{}) (interface{}, error) {
			if dl, ok := ctx.Deadline(); ok {
				fmt.Printf("%s：ctx 有期限，還剩 %v\n", op, time.Until(dl).Round(time.Millisecond))
			} else {
				fmt.Printf("%s：ctx 沒有期限\n", op)
			}
			start := time.Now()
			out, err := fn(ctx)
			fmt.Printf("%s：業務方法耗時 %v，err = %v\n", op, time.Since(start).Round(time.Millisecond), err)
			return out, err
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
		khttp.Timeout(time.Second), // 每個請求的 ctx 期限是 1 秒
	)
	r := srv.Route("/")
	r.GET("/ignore", route("/lab.v1.Slow/Ignore", ignoreCtx))
	r.GET("/respect", route("/lab.v1.Slow/Respect", respectCtx))

	if err := kratos.New(kratos.Server(srv)).Run(); err != nil {
		panic(err)
	}
}