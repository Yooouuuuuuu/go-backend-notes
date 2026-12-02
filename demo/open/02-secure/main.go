// open/03-secure/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/redis/go-redis/v9"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/open/kit"
	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

// 接入方的清單。正式環境存在資料庫，而且密鑰要加密保存
var apps = map[string]string{
	"demo": "demo-secret",
}

const window = 5 * time.Minute // 時間戳允許的誤差，也是 nonce 要記多久

// verify 是驗簽的 Filter：檢查身分、時間戳、簽章、nonce
func verify(rdb *redis.Client) khttp.FilterFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" { // 白名單：不需要驗簽的路徑
				next.ServeHTTP(w, r)
				return
			}
			deny := func(why, reason, message string) {
				fmt.Println("  [驗簽] 拒絕：", why) // 詳細原因只寫在伺服器日誌
				kit.EncodeError(w, r, kerrors.Unauthorized(reason, message))
			}

			app := r.Header.Get(kit.HeaderAppKey)
			ts := r.Header.Get(kit.HeaderTimestamp)
			nonce := r.Header.Get(kit.HeaderNonce)
			sig := r.Header.Get(kit.HeaderSignature)
			if app == "" || ts == "" || nonce == "" || sig == "" {
				deny("缺少必要的 header", "INVALID_SIGNATURE", "signature verification failed")
				return
			}

			// 1. 身分：查出這個接入方的密鑰
			secret, ok := apps[app]
			if !ok {
				deny("不認得的 AppKey "+app, "INVALID_SIGNATURE", "signature verification failed")
				return
			}

			// 2. 時間戳：跟伺服器時間差太多就拒絕
			sec, err := strconv.ParseInt(ts, 10, 64)
			if err != nil {
				deny("時間戳格式錯誤", "INVALID_SIGNATURE", "signature verification failed")
				return
			}
			diff := time.Since(time.Unix(sec, 0))
			if diff > window || diff < -window {
				w.Header().Set("X-Server-Time", strconv.FormatInt(time.Now().Unix(), 10))
				deny(fmt.Sprintf("時間戳相差 %v", diff.Round(time.Second)), "TIMESTAMP_EXPIRED", "timestamp out of range")
				return
			}

			// 3. 簽章：讀出原始的 body，用同樣的方式算一次再比對
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)) // body 最大 1MB
			if err != nil {
				kit.EncodeError(w, r, kerrors.BadRequest("BODY_TOO_LARGE", "request body too large"))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body)) // 放回去，後面的 handler 還要讀
			want := kit.Sign(secret, kit.Canonical(r.Method, r.URL.Path, r.URL.RawQuery, ts, nonce, body))
			if !kit.SameSignature(want, sig) {
				deny("簽章不符", "INVALID_SIGNATURE", "signature verification failed")
				return
			}

			// 4. nonce：不存在才寫入。寫入失敗代表這個 nonce 用過了
			first, err := rdb.SetNX(r.Context(), "nonce:"+app+":"+nonce, "1", window).Result()
			if err != nil { // Redis 壞了：寧可拒絕，不能放行
				kit.EncodeError(w, r, kerrors.ServiceUnavailable("NONCE_STORE_UNAVAILABLE", "please retry later"))
				return
			}
			if !first {
				deny("nonce 重複："+nonce, "REPLAYED", "request already received")
				return
			}

			// 通過：把接入方的身分放進 ctx，交給後面的層
			next.ServeHTTP(w, r.WithContext(kit.WithApp(r.Context(), app)))
		})
	}
}

var orderSeq atomic.Int64

func createOrder(ctx context.Context, in *kit.Input) (any, error) {
	var req struct {
		SKU string `json:"sku"`
		Qty int    `json:"qty"`
	}
	if err := json.Unmarshal(in.Body, &req); err != nil || req.SKU == "" || req.Qty <= 0 {
		return nil, kerrors.BadRequest("INVALID_ORDER", "sku and qty are required")
	}
	id := orderSeq.Add(1)
	fmt.Printf("  [業務] %s 建立訂單 %d：%s x %d\n", kit.AppFrom(ctx), id, req.SKU, req.Qty)
	return map[string]any{
		"order_id": strconv.FormatInt(id, 10),
		"app":      kit.AppFrom(ctx),
		"sku":      req.SKU,
		"qty":      req.Qty,
	}, nil
}

func main() {
	rdb := lab.OpenRedis()

	srv := khttp.NewServer(
		khttp.Address(":8000"),
		khttp.Timeout(2*time.Second),
		khttp.Filter(kit.RequestID, verify(rdb)), // 順序：先 request id，再驗簽
		khttp.ResponseEncoder(kit.EncodeResponse),
		khttp.ErrorEncoder(kit.EncodeError),
		khttp.NotFoundHandler(kit.NotFound),
		khttp.MethodNotAllowedHandler(kit.MethodNotAllowed),
	)
	r := srv.Route("/")
	kit.Handle(r, "POST", "/v1/orders", "/open.v1.Order/Create", createOrder)
	kit.Handle(r, "GET", "/healthz", "/open.v1.Health/Check", func(ctx context.Context, in *kit.Input) (any, error) {
		return map[string]string{"status": "ok"}, nil
	})

	lab.Run(srv)
}