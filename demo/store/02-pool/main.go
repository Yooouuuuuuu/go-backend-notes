// store/02-pool/main.go
package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"

	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

var db *sql.DB

// 每個請求執行一個固定花 0.1 秒的查詢
func slow(ctx context.Context, q url.Values) (any, error) {
	var n int
	if err := db.QueryRowContext(ctx, "SELECT SLEEP(0.1)").Scan(&n); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func main() {
	size := 5 // 連線池上限，可以用命令列參數改
	if len(os.Args) > 1 {
		n, err := strconv.Atoi(os.Args[1])
		if err != nil {
			fmt.Println("用法：go run ./demo/store/02-pool [連線池上限]")
			return
		}
		size = n
	}
	db = lab.OpenMySQL(size)

	// 逾時設 60 秒，這個實驗只看連線池，不讓逾時干擾
	srv := khttp.NewServer(khttp.Address(":8000"), khttp.Timeout(60*time.Second))
	r := srv.Route("/")
	lab.Route(r, "/slow", "/lab.v1.Pool/Slow", slow)

	lab.Watch(db, nil)
	lab.Run(srv)
}