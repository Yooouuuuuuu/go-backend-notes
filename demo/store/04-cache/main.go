// store/04-cache/main.go
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/redis/go-redis/v9"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

var (
	db  *sql.DB
	rdb *redis.Client

	errNotFound = kerrors.NotFound("USER_NOT_FOUND", "user not found")
)

const (
	userTTL    = 30 * time.Second // 正常資料快取 30 秒
	nullTTL    = 10 * time.Second // 「查無此人」只快取 10 秒
	nullMarker = "null"           // 代表「資料庫裡沒有」的記號
)

func key(id int64) string { return fmt.Sprintf("user:%d", id) }

// 查資料庫。多選一欄 SLEEP(0.05)，讓資料庫的成本看得出來
func queryDB(ctx context.Context, id int64) (*User, error) {
	var (
		u User
		z int
	)
	err := db.QueryRowContext(ctx,
		"SELECT id, name, SLEEP(0.05) FROM cache_users WHERE id = ?", id).Scan(&u.ID, &u.Name, &z)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// cache-aside：先查快取，沒有才查資料庫，查到再寫回快取
func getUser(ctx context.Context, id int64) (u *User, from string, err error) {
	s, err := rdb.Get(ctx, key(id)).Result()
	switch {
	case err == nil: // 快取命中
		if s == nullMarker {
			return nil, "cache（空值）", errNotFound
		}
		u = &User{}
		if err := json.Unmarshal([]byte(s), u); err != nil {
			return nil, "cache", err
		}
		return u, "cache", nil
	case !errors.Is(err, redis.Nil): // 不是「沒有這個 key」，而是 Redis 本身出錯
		fmt.Println("  Redis 出錯，改查資料庫：", err)
	}

	// 快取沒有，查資料庫
	u, err = queryDB(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		rdb.Set(ctx, key(id), nullMarker, nullTTL) // 把「沒有」也記下來，擋住重複的查詢
		return nil, "db", errNotFound
	}
	if err != nil {
		return nil, "db", err
	}
	b, _ := json.Marshal(u)
	rdb.Set(ctx, key(id), b, userTTL)
	return u, "db", nil
}

func parseID(q url.Values) (int64, error) {
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil {
		return 0, kerrors.BadRequest("INVALID_ID", "id must be a number")
	}
	return id, nil
}

func main() {
	db = lab.OpenMySQL(20)
	rdb = lab.OpenRedis()

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS cache_users (
		id   BIGINT PRIMARY KEY,
		name VARCHAR(64) NOT NULL
	)`); err != nil {
		panic(err)
	}
	if _, err := db.Exec(`INSERT IGNORE INTO cache_users (id, name) VALUES (1, 'alice'), (2, 'bob')`); err != nil {
		panic(err)
	}

	srv := khttp.NewServer(khttp.Address(":8000"), khttp.Timeout(2*time.Second))
	r := srv.Route("/")

	lab.Route(r, "/user", "/lab.v1.Cache/Get", func(ctx context.Context, q url.Values) (any, error) {
		id, err := parseID(q)
		if err != nil {
			return nil, err
		}
		start := time.Now()
		u, from, err := getUser(ctx, id)
		elapsed := time.Since(start).Round(100 * time.Microsecond)
		fmt.Printf("  id=%d 來源=%s 耗時=%v err=%v\n", id, from, elapsed, err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"user": u, "from": from, "elapsed": elapsed.String()}, nil
	})

	// 改名：先更新資料庫，再刪快取
	lab.Route(r, "/rename", "/lab.v1.Cache/Rename", func(ctx context.Context, q url.Values) (any, error) {
		id, err := parseID(q)
		if err != nil {
			return nil, err
		}
		if _, err := db.ExecContext(ctx, "UPDATE cache_users SET name = ? WHERE id = ?", q.Get("name"), id); err != nil {
			return nil, err
		}
		if err := rdb.Del(ctx, key(id)).Err(); err != nil {
			fmt.Println("  刪快取失敗：", err)
		}
		return map[string]bool{"ok": true}, nil
	})

	lab.Watch(db, rdb)
	lab.Run(srv)
}