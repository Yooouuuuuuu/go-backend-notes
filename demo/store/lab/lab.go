// store/lab/lab.go
// 六個實驗共用的工具：連線、路由、狀態監看。
package lab

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"runtime/pprof"
	"time"

	"github.com/go-kratos/kratos/v2"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	_ "github.com/go-sql-driver/mysql" // 只為了註冊 "mysql" 這個驅動程式
	"github.com/redis/go-redis/v9"
)

const (
	MySQLDSN  = "root:lab@tcp(127.0.0.1:3306)/lab?parseTime=true"
	RedisAddr = "127.0.0.1:6379"
)

// OpenMySQL 建立連線池。maxOpen 是最多同時開幾條連線。
func OpenMySQL(maxOpen int) *sql.DB {
	db, err := sql.Open("mysql", MySQLDSN) // 這一行還沒有真的連線
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(maxOpen)            // 最多同時開幾條
	db.SetMaxIdleConns(maxOpen)            // 閒置時最多留幾條
	db.SetConnMaxLifetime(5 * time.Minute) // 一條連線最多用多久就換新的

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil { // 這裡才真的連一次
		fmt.Println("連不上 MySQL：", err)
		os.Exit(1)
	}
	fmt.Println("MySQL 已連線，連線池上限 =", maxOpen)
	return db
}

// OpenRedis 建立 Redis 用戶端，它內部也有自己的連線池。
func OpenRedis() *redis.Client {
	rdb := redis.NewClient(&redis.Options{
		Addr:         RedisAddr,
		PoolSize:     50,
		DialTimeout:  time.Second,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Println("連不上 Redis：", err)
		os.Exit(1)
	}
	fmt.Println("Redis 已連線")
	return rdb
}

// Handler 是實驗裡每個 API 的形狀：收 ctx 與查詢參數，回傳結果或錯誤。
type Handler func(ctx context.Context, q url.Values) (any, error)

// Route 把 Handler 掛到一個 GET 路徑上。
// 內容就是 Kratos 講義實驗 1 那段手寫的 handler，抽出來共用。
func Route(r *khttp.Router, path, op string, fn Handler) {
	r.GET(path, func(ctx khttp.Context) error {
		khttp.SetOperation(ctx, op)
		h := ctx.Middleware(func(ctx context.Context, req any) (any, error) {
			return fn(ctx, req.(url.Values))
		})
		out, err := h(ctx, ctx.Query())
		if err != nil {
			return err
		}
		return ctx.Result(200, out)
	})
}

// Watch 每秒檢查一次狀態，有變化才印出來。db 或 rdb 可以傳 nil。
func Watch(db *sql.DB, rdb *redis.Client) {
	go func() {
		last := ""
		for range time.Tick(time.Second) {
			line := fmt.Sprintf("G=%d M=%d P=%d",
				runtime.NumGoroutine(),
				pprof.Lookup("threadcreate").Count(),
				runtime.GOMAXPROCS(0))
			if db != nil {
				s := db.Stats()
				line += fmt.Sprintf(" | db 開啟=%d 使用中=%d 閒置=%d 排隊次數=%d 排隊總時間=%v",
					s.OpenConnections, s.InUse, s.Idle, s.WaitCount, s.WaitDuration.Round(time.Millisecond))
			}
			if rdb != nil {
				s := rdb.PoolStats()
				line += fmt.Sprintf(" | redis 連線=%d 閒置=%d", s.TotalConns, s.IdleConns)
			}
			if line != last {
				fmt.Println("[監看]", line)
				last = line
			}
		}
	}()
}

// Run 啟動 server，按 Ctrl+C 結束。
func Run(srv *khttp.Server) {
	if err := kratos.New(kratos.Server(srv)).Run(); err != nil {
		panic(err)
	}
}