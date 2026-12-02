// open/03-idem/main.go
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware"
	"github.com/go-kratos/kratos/v2/middleware/selector"
	"github.com/go-kratos/kratos/v2/transport"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/redis/go-redis/v9"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/open/kit"
	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

// 為了能直接用 curl 測，這個實驗不驗簽，直接相信 X-App-Key。
// 正式環境這裡是實驗 2 的驗簽 Filter。
func trustAppKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app := r.Header.Get(kit.HeaderAppKey)
		if app == "" {
			kit.EncodeError(w, r, kerrors.Unauthorized("MISSING_APP_KEY", "X-App-Key is required"))
			return
		}
		next.ServeHTTP(w, r.WithContext(kit.WithApp(r.Context(), app)))
	})
}

// ===== 限流：固定窗口，每個接入方各自計數 =====

func rateLimit(rdb *redis.Client, limit int64, window time.Duration) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			// key 裡有「第幾個窗口」，時間一到自然換成新的 key，從 0 開始算
			slot := time.Now().Unix() / int64(window.Seconds())
			key := fmt.Sprintf("rl:%s:%d", kit.AppFrom(ctx), slot)

			n, err := rdb.Incr(ctx, key).Result() // 加 1 並取回新值，是原子操作
			if err != nil {
				fmt.Println("  [限流] Redis 出錯，放行：", err)
				return next(ctx, req)
			}
			if n == 1 {
				rdb.Expire(ctx, key, window) // 第一次建立時設定過期，舊窗口的 key 會自己消失
			}
			if n > limit {
				if tr, ok := transport.FromServerContext(ctx); ok {
					tr.ReplyHeader().Set("Retry-After", strconv.Itoa(int(window.Seconds())))
				}
				return nil, kerrors.New(429, "RATE_LIMITED", "too many requests")
			}
			return next(ctx, req)
		}
	}
}

// ===== 冪等 =====

type idemRecord struct {
	State    string          `json:"state"`     // processing 或 done
	BodyHash string          `json:"body_hash"` // 請求內容的雜湊，用來發現「同一個鍵、不同內容」
	Reply    json.RawMessage `json:"reply,omitempty"`
}

func idempotency(rdb *redis.Client) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			idemKey := tr.RequestHeader().Get("Idempotency-Key")
			if idemKey == "" { // 沒帶冪等鍵：照常執行，不提供保護
				return next(ctx, req)
			}
			in := req.(*kit.Input)
			sum := sha256.Sum256(in.Body)
			hash := hex.EncodeToString(sum[:])
			key := "idem:" + kit.AppFrom(ctx) + ":" + idemKey

			// 1. 占位：不存在才寫入。占位 30 秒，處理到一半當掉也不會永遠卡住
			placeholder, _ := json.Marshal(idemRecord{State: "processing", BodyHash: hash})
			won, err := rdb.SetNX(ctx, key, placeholder, 30*time.Second).Result()
			if err != nil {
				return nil, kerrors.ServiceUnavailable("IDEMPOTENCY_STORE_UNAVAILABLE", "please retry later")
			}

			// 2. 沒占到：這個鍵已經有人在處理或處理完了
			if !won {
				s, err := rdb.Get(ctx, key).Result()
				if err != nil {
					return nil, kerrors.Conflict("IN_PROGRESS", "the first request is still being processed")
				}
				var rec idemRecord
				if err := json.Unmarshal([]byte(s), &rec); err != nil {
					return nil, err
				}
				if rec.BodyHash != hash {
					return nil, kerrors.New(422, "IDEMPOTENCY_KEY_REUSED", "this key was used with a different request")
				}
				if rec.State != "done" {
					return nil, kerrors.Conflict("IN_PROGRESS", "the first request is still being processed")
				}
				tr.ReplyHeader().Set("Idempotent-Replayed", "true")
				return rec.Reply, nil // 直接回上一次的結果，不執行業務
			}

			// 3. 占到了：執行業務
			reply, err := next(ctx, req)
			if err != nil {
				rdb.Del(ctx, key) // 失敗：放掉占位，讓對方可以重試
				return nil, err
			}
			b, err := json.Marshal(reply)
			if err != nil {
				return nil, err
			}
			done, _ := json.Marshal(idemRecord{State: "done", BodyHash: hash, Reply: b})
			rdb.Set(ctx, key, done, 24*time.Hour) // 結果保存 24 小時
			return reply, nil
		}
	}
}

// ===== 業務 =====

var created atomic.Int64 // 實際建立了幾筆訂單

func createOrder(ctx context.Context, in *kit.Input) (any, error) {
	var req struct {
		SKU string `json:"sku"`
	}
	if err := json.Unmarshal(in.Body, &req); err != nil || req.SKU == "" {
		return nil, kerrors.BadRequest("INVALID_ORDER", "sku is required")
	}
	select { // 模擬建立訂單要花 0.3 秒
	case <-time.After(300 * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	id := created.Add(1)
	fmt.Printf("  [業務] %s 建立訂單 %d：%s\n", kit.AppFrom(ctx), id, req.SKU)
	return map[string]string{"order_id": strconv.FormatInt(id, 10), "sku": req.SKU}, nil
}

func main() {
	rdb := lab.OpenRedis()

	// 冪等只套在建立訂單，用 selector 依 operation 指定
	idem := selector.Server(idempotency(rdb)).Match(func(ctx context.Context, operation string) bool {
		return operation == "/open.v1.Order/Create"
	}).Build()

	srv := khttp.NewServer(
		khttp.Address(":8000"),
		khttp.Timeout(2*time.Second),
		khttp.Filter(kit.RequestID, trustAppKey),
		khttp.Middleware(
			rateLimit(rdb, 30, 10*time.Second), // 每個接入方每 10 秒 30 次
			idem,
		),
		khttp.ResponseEncoder(kit.EncodeResponse),
		khttp.ErrorEncoder(kit.EncodeError),
		khttp.NotFoundHandler(kit.NotFound),
		khttp.MethodNotAllowedHandler(kit.MethodNotAllowed),
	)
	r := srv.Route("/")
	kit.Handle(r, "POST", "/v1/orders", "/open.v1.Order/Create", createOrder)
	kit.Handle(r, "GET", "/v1/ping", "/open.v1.Ping/Ping", func(ctx context.Context, in *kit.Input) (any, error) {
		return map[string]string{"pong": kit.AppFrom(ctx)}, nil
	})
	// 這個路徑不經過 middleware，用來看實際建立了幾筆訂單
	r.GET("/stats", func(ctx khttp.Context) error {
		return ctx.Result(200, map[string]int64{"orders_created": created.Load()})
	})

	lab.Run(srv)
}