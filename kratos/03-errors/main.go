package main

import (
	"context"
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"os"

	"github.com/go-kratos/kratos/v2"
	kerrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// 模擬 service 方法：依名字回傳不同結果
func getUser(ctx context.Context, name string) (interface{}, error) {
	switch name {
	case "ghost":
		// 業務錯誤：有狀態碼、有 reason
		return nil, kerrors.NotFound("USER_NOT_FOUND", "user ghost not found")
	case "db":
		// 一般的 Go 錯誤：模擬底層直接冒上來的錯誤
		return nil, fmt.Errorf("dial tcp 10.0.0.8:3306: connect: connection refused")
	case "boom":
		panic("nil pointer somewhere")
	}
	return map[string]string{"name": name}, nil
}

// 自訂 ErrorEncoder：5xx 不對外透露細節
func maskEncoder(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	se := kerrors.FromError(err)
	if se.Code >= 500 {
		fmt.Println("[只寫進日誌的內部錯誤]", err)
		se = kerrors.New(int(se.Code), "INTERNAL", "internal error")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(int(se.Code))
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"code": se.Code, "reason": se.Reason, "message": se.Message,
	})
}

func main() {
	opts := []khttp.ServerOption{
		khttp.Address(":8000"),
		khttp.Middleware(recovery.Recovery()),
	}
	if len(os.Args) > 1 && os.Args[1] == "mask" {
		opts = append(opts, khttp.ErrorEncoder(maskEncoder))
		fmt.Println("使用自訂 ErrorEncoder")
	}
	srv := khttp.NewServer(opts...)

	srv.Route("/").GET("/users/{name}", func(ctx khttp.Context) error {
		khttp.SetOperation(ctx, "/lab.v1.User/GetUser")
		h := ctx.Middleware(func(ctx context.Context, req interface{}) (interface{}, error) {
			return getUser(ctx, req.(string))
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