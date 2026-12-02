// store/03-timeout/main.go
package main

import (
	"context"
	"database/sql"
	"net/url"
	"time"

	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

var db *sql.DB

// 有傳 ctx：查詢要 3 秒，但 ctx 的期限是 1 秒
func withCtx(ctx context.Context, q url.Values) (any, error) {
	var n int
	if err := db.QueryRowContext(ctx, "SELECT SLEEP(3)").Scan(&n); err != nil {
		return nil, err
	}
	return map[string]string{"result": "query finished"}, nil
}

// 沒傳 ctx：QueryRow 沒有 Context 版本的參數，驅動程式不知道有期限
func withoutCtx(ctx context.Context, q url.Values) (any, error) {
	var n int
	if err := db.QueryRow("SELECT SLEEP(3)").Scan(&n); err != nil {
		return nil, err
	}
	return map[string]string{"result": "query finished"}, nil
}

func main() {
	db = lab.OpenMySQL(5)

	srv := khttp.NewServer(khttp.Address(":8000"), khttp.Timeout(time.Second)) // 期限 1 秒
	r := srv.Route("/")
	lab.Route(r, "/with", "/lab.v1.Timeout/With", withCtx)
	lab.Route(r, "/without", "/lab.v1.Timeout/Without", withoutCtx)

	lab.Watch(db, nil)
	lab.Run(srv)
}