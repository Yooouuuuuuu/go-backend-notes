// store/05-stampede/main.go
package main

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"sync/atomic"
	"time"

	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

const hotKey = "hot:item"

var (
	db        *sql.DB
	rdb       *redis.Client
	dbQueries atomic.Int64       // 資料庫被查了幾次
	sf        singleflight.Group // 同一個 key 同時只讓一個人去查
)

// 重建快取的成本：一個 0.2 秒的查詢
func loadFromDB(ctx context.Context) (string, error) {
	dbQueries.Add(1)
	var n int
	if err := db.QueryRowContext(ctx, "SELECT SLEEP(0.2)").Scan(&n); err != nil {
		return "", err
	}
	return "hot-value", nil
}

// 一般寫法：沒命中就各自去查資料庫
func getNaive(ctx context.Context) (string, error) {
	v, err := rdb.Get(ctx, hotKey).Result()
	if err == nil {
		return v, nil
	}
	if !errors.Is(err, redis.Nil) {
		return "", err
	}
	v, err = loadFromDB(ctx)
	if err != nil {
		return "", err
	}
	rdb.Set(ctx, hotKey, v, time.Minute)
	return v, nil
}

// singleflight：沒命中時，同時到的請求只有一個去查，其他人等它的結果
func getSingleflight(ctx context.Context) (string, error) {
	v, err := rdb.Get(ctx, hotKey).Result()
	if err == nil {
		return v, nil
	}
	if !errors.Is(err, redis.Nil) {
		return "", err
	}
	out, err, _ := sf.Do(hotKey, func() (interface{}, error) {
		v, err := loadFromDB(ctx)
		if err != nil {
			return "", err
		}
		rdb.Set(ctx, hotKey, v, time.Minute)
		return v, nil
	})
	if err != nil {
		return "", err
	}
	return out.(string), nil
}

func main() {
	db = lab.OpenMySQL(20)
	rdb = lab.OpenRedis()

	srv := khttp.NewServer(khttp.Address(":8000"), khttp.Timeout(10*time.Second))
	r := srv.Route("/")

	lab.Route(r, "/hot", "/lab.v1.Hot/Get", func(ctx context.Context, q url.Values) (any, error) {
		get := getNaive
		if q.Get("mode") == "sf" {
			get = getSingleflight
		}
		v, err := get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]string{"value": v}, nil
	})
	// 模擬快取過期：刪掉 key，計數歸零
	lab.Route(r, "/reset", "/lab.v1.Hot/Reset", func(ctx context.Context, q url.Values) (any, error) {
		if err := rdb.Del(ctx, hotKey).Err(); err != nil {
			return nil, err
		}
		dbQueries.Store(0)
		return map[string]bool{"ok": true}, nil
	})
	lab.Route(r, "/count", "/lab.v1.Hot/Count", func(ctx context.Context, q url.Values) (any, error) {
		return map[string]int64{"db_queries": dbQueries.Load()}, nil
	})

	lab.Watch(db, rdb)
	lab.Run(srv)
}