// open/04-sender/main.go
// Webhook 的送出方，聽 8000 埠。扮演「我們的平台」。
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

	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/open/kit"
	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

const (
	target      = "http://127.0.0.1:9000/hooks/orders" // 商家登記的網址
	secret      = "whsec_demo"                         // 與商家共用的密鑰
	maxAttempts = 4
	perAttempt  = 2 * time.Second // 每次嘗試最多等多久
)

type Event struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	Data      any       `json:"data"`
}

var (
	queue     = make(chan Event, 100) // 待投遞的事件。正式環境是資料庫裡的 outbox 表
	delivered atomic.Int64
	failed    atomic.Int64
	start     = time.Now()
)

func logf(format string, a ...any) {
	fmt.Printf("  [%6.2fs] %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, a...))
}

// post 做一次投遞
func post(ctx context.Context, ev Event, body []byte) error {
	ctx, cancel := context.WithTimeout(ctx, perAttempt)
	defer cancel()

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(ctx, "POST", target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Id", ev.ID)
	req.Header.Set("X-Webhook-Timestamp", ts)
	req.Header.Set("X-Webhook-Signature", kit.SignWebhook(secret, ts, body))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("對方回 %d", resp.StatusCode)
	}
	return nil
}

// deliver 投遞一個事件：失敗就退避重試，到上限為止
func deliver(ctx context.Context, ev Event) {
	body, err := json.Marshal(ev) // 只編碼一次，重試時送出完全相同的位元組
	if err != nil {
		logf("%s 無法編碼：%v", ev.ID, err)
		return
	}
	backoff := time.Second
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err := post(ctx, ev, body)
		if err == nil {
			logf("%s 第 %d 次投遞成功", ev.ID, attempt)
			delivered.Add(1)
			return
		}
		logf("%s 第 %d 次投遞失敗：%v", ev.ID, attempt, err)
		if ctx.Err() != nil { // 我們自己的 ctx 已經結束，再試也沒用
			logf("%s 的 ctx 已結束（%v），停止重試", ev.ID, ctx.Err())
			break
		}
		if attempt < maxAttempts {
			logf("%s 等 %v 後重試", ev.ID, backoff)
			time.Sleep(backoff)
			backoff *= 2
		}
	}
	failed.Add(1)
	logf("%s 放棄，記入失敗清單", ev.ID)
}

func pay(ctx context.Context, in *kit.Input) (any, error) {
	ev := Event{
		ID:        "evt_" + kit.NewID(),
		Type:      "order.paid",
		CreatedAt: time.Now().UTC(),
		Data:      map[string]any{"order_id": in.Vars.Get("id"), "amount": 500},
	}
	switch in.Query.Get("mode") {
	case "sync": // 錯誤示範一：在請求裡直接投遞，對方慢我們就慢
		deliver(ctx, ev)
	case "reqctx": // 錯誤示範二：丟到背景，卻用了請求的 ctx
		go func() {
			time.Sleep(50 * time.Millisecond) // 模擬稍後才輪到它執行
			deliver(ctx, ev)
		}()
	default: // 正確做法：放進佇列就回應，由背景的 worker 投遞
		select {
		case queue <- ev:
		default:
			logf("%s 佇列滿了", ev.ID)
		}
	}
	return map[string]any{"paid": true, "event_id": ev.ID}, nil
}

func main() {
	// 兩個背景 worker，同時最多投遞兩個事件
	for i := 0; i < 2; i++ {
		go func() {
			for ev := range queue {
				deliver(context.Background(), ev) // 背景工作用不會被請求取消的 ctx
			}
		}()
	}

	srv := khttp.NewServer(
		khttp.Address(":8000"),
		khttp.Timeout(10*time.Second),
		khttp.Filter(kit.RequestID),
		khttp.ResponseEncoder(kit.EncodeResponse),
		khttp.ErrorEncoder(kit.EncodeError),
	)
	r := srv.Route("/")
	kit.Handle(r, "POST", "/v1/orders/{id}/pay", "/open.v1.Order/Pay", pay)
	r.GET("/stats", func(ctx khttp.Context) error {
		return ctx.Result(200, map[string]int64{"delivered": delivered.Load(), "failed": failed.Load()})
	})

	lab.Watch(nil, nil)
	lab.Run(srv)
}