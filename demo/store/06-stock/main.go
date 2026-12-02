// store/06-stock/main.go
package main

import (
	"context"
	"database/sql"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

var (
	db   *sql.DB
	sold atomic.Int64 // 伺服器認為賣出了幾件

	errSoldOut = kerrors.Conflict("SOLD_OUT", "sold out")
)

// 寫法一：先讀再寫。兩個步驟之間別人可以插進來
func buyNaive(ctx context.Context) error {
	var qty int
	if err := db.QueryRowContext(ctx, "SELECT qty FROM stock WHERE id = 1").Scan(&qty); err != nil {
		return err
	}
	if qty <= 0 {
		return errSoldOut
	}
	if _, err := db.ExecContext(ctx, "UPDATE stock SET qty = qty - 1 WHERE id = 1"); err != nil {
		return err
	}
	return nil
}

// 寫法二：條件式 UPDATE。檢查和扣減在同一句 SQL 裡，由資料庫保證
func buySafe(ctx context.Context) error {
	res, err := db.ExecContext(ctx, "UPDATE stock SET qty = qty - 1 WHERE id = 1 AND qty > 0")
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 { // 沒有任何一列被改到，代表 qty 已經是 0
		return errSoldOut
	}
	return nil
}

// 寫法三：交易加上 SELECT ... FOR UPDATE。先把這一列鎖住，別人要等
func buyLock(ctx context.Context) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // 已經 Commit 的話這行沒有作用

	var qty int
	if err := tx.QueryRowContext(ctx, "SELECT qty FROM stock WHERE id = 1 FOR UPDATE").Scan(&qty); err != nil {
		return err
	}
	if qty <= 0 {
		return errSoldOut
	}
	if _, err := tx.ExecContext(ctx, "UPDATE stock SET qty = qty - 1 WHERE id = 1"); err != nil {
		return err
	}
	return tx.Commit()
}

func main() {
	db = lab.OpenMySQL(50)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS stock (
		id  INT PRIMARY KEY,
		qty INT NOT NULL
	)`); err != nil {
		panic(err)
	}

	srv := khttp.NewServer(khttp.Address(":8000"), khttp.Timeout(10*time.Second))
	r := srv.Route("/")

	lab.Route(r, "/reset", "/lab.v1.Stock/Reset", func(ctx context.Context, q url.Values) (any, error) {
		qty, err := strconv.Atoi(q.Get("qty"))
		if err != nil {
			return nil, kerrors.BadRequest("INVALID_QTY", "qty must be a number")
		}
		if _, err := db.ExecContext(ctx, "REPLACE INTO stock (id, qty) VALUES (1, ?)", qty); err != nil {
			return nil, err
		}
		sold.Store(0)
		return map[string]int{"qty": qty}, nil
	})

	lab.Route(r, "/buy", "/lab.v1.Stock/Buy", func(ctx context.Context, q url.Values) (any, error) {
		buy := buyNaive
		switch q.Get("mode") {
		case "safe":
			buy = buySafe
		case "lock":
			buy = buyLock
		}
		if err := buy(ctx); err != nil {
			return nil, err
		}
		sold.Add(1)
		return map[string]bool{"ok": true}, nil
	})

	lab.Route(r, "/stock", "/lab.v1.Stock/Get", func(ctx context.Context, q url.Values) (any, error) {
		var qty int
		if err := db.QueryRowContext(ctx, "SELECT qty FROM stock WHERE id = 1").Scan(&qty); err != nil {
			return nil, err
		}
		return map[string]int64{"qty": int64(qty), "sold": sold.Load()}, nil
	})

	lab.Watch(db, nil)
	lab.Run(srv)
}