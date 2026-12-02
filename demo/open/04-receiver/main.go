// open/04-receiver/main.go
// Webhook 的接收方，聽 9000 埠。扮演「商家的伺服器」。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/transport"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/open/kit"
	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

const secret = "whsec_demo" // 與送出方共用的密鑰

var (
	mode      = "ok" // ok、fail2、slow
	mu        sync.Mutex
	attempts  = map[string]int{} // 每個事件被投遞了幾次
	processed atomic.Int64       // 實際處理了幾個事件
)

func main() {
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	fmt.Println("接收方模式：", mode)
	rdb := lab.OpenRedis()

	srv := khttp.NewServer(khttp.Address(":9000"), khttp.Timeout(30*time.Second))
	r := srv.Route("/")

	kit.Handle(r, "POST", "/hooks/orders", "/merchant.v1.Hook/Orders", func(ctx context.Context, in *kit.Input) (any, error) {
		tr, _ := transport.FromServerContext(ctx)
		id := tr.RequestHeader().Get("X-Webhook-Id")
		ts := tr.RequestHeader().Get("X-Webhook-Timestamp")
		sig := tr.RequestHeader().Get("X-Webhook-Signature")

		// 1. 驗簽：用原始的 body。in.Body 是還沒解析過的位元組
		sec, err := strconv.ParseInt(ts, 10, 64)
		if err != nil || time.Since(time.Unix(sec, 0)).Abs() > 5*time.Minute {
			return nil, kerrors.Unauthorized("INVALID_SIGNATURE", "bad timestamp")
		}
		if !kit.SameSignature(kit.SignWebhook(secret, ts, in.Body), sig) {
			fmt.Println("  驗簽失敗，拒絕")
			return nil, kerrors.Unauthorized("INVALID_SIGNATURE", "bad signature")
		}

		mu.Lock()
		attempts[id]++
		n := attempts[id]
		mu.Unlock()
		fmt.Printf("  收到 %s，第 %d 次投遞\n", id, n)

		// 模擬：每個事件的前兩次投遞都失敗
		if mode == "fail2" && n <= 2 {
			return nil, kerrors.InternalServer("RECEIVER_ERROR", "simulated failure")
		}

		// 2. 去重：這個事件 ID 處理過了嗎
		first, err := rdb.SetNX(ctx, "hook:"+id, "1", 24*time.Hour).Result()
		if err != nil {
			return nil, kerrors.ServiceUnavailable("DEDUP_UNAVAILABLE", "retry later")
		}
		if !first {
			fmt.Println("  重複的事件，略過，仍然回 200")
			return map[string]bool{"received": true, "duplicate": true}, nil
		}

		// 3. 處理
		var ev struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(in.Body, &ev); err != nil {
			return nil, kerrors.BadRequest("INVALID_EVENT", "cannot parse event")
		}
		processed.Add(1)
		fmt.Printf("  處理事件 %s：%s\n", ev.Type, ev.Data)

		// 模擬：處理完了，但回應得太慢
		if mode == "slow" {
			time.Sleep(5 * time.Second)
		}
		return map[string]bool{"received": true}, nil
	})

	r.GET("/stats", func(ctx khttp.Context) error {
		return ctx.Result(200, map[string]int64{"processed": processed.Load()})
	})

	lab.Run(srv)
}