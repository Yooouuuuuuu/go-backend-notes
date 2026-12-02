// open/call/main.go
// 會簽章的用戶端：組出待簽字串、算簽章、送出請求。可以用參數模擬各種攻擊。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/open/kit"
)

type headers []string

func (h *headers) String() string     { return strings.Join(*h, ", ") }
func (h *headers) Set(v string) error { *h = append(*h, v); return nil }

func main() {
	base := flag.String("base", "http://127.0.0.1:8000", "伺服器位址")
	method := flag.String("X", "GET", "HTTP 方法")
	path := flag.String("path", "/healthz", "路徑")
	query := flag.String("q", "", "查詢參數，例如 a=1&b=2")
	data := flag.String("d", "", "body")
	key := flag.String("key", "demo", "AppKey")
	secret := flag.String("secret", "demo-secret", "AppSecret")
	age := flag.Duration("age", 0, "把時間戳往回調多久，例如 10m")
	tamper := flag.String("tamper", "", "簽完之後把 body 換成這個內容，模擬被篡改")
	repeat := flag.Int("n", 1, "同一個簽好的請求送幾次，模擬重放")
	show := flag.Bool("v", false, "印出待簽字串與簽章")
	var extra headers
	flag.Var(&extra, "H", `額外的 header，例如 -H "Idempotency-Key: k1"，可以重複`)
	flag.Parse()

	body := []byte(*data)
	ts := strconv.FormatInt(time.Now().Add(-*age).Unix(), 10)
	nonce := kit.NewID()
	canonical := kit.Canonical(*method, *path, *query, ts, nonce, body)
	sig := kit.Sign(*secret, canonical)
	if *show {
		fmt.Printf("待簽字串：\n%s\n簽章：%s\n\n", canonical, sig)
	}
	if *tamper != "" {
		body = []byte(*tamper) // 簽章是用原本的 body 算的
	}

	url := *base + *path
	if *query != "" {
		url += "?" + *query
	}
	for i := 1; i <= *repeat; i++ {
		req, err := http.NewRequest(*method, url, bytes.NewReader(body))
		if err != nil {
			fmt.Println("建立請求失敗：", err)
			return
		}
		req.Header.Set(kit.HeaderAppKey, *key)
		req.Header.Set(kit.HeaderTimestamp, ts)
		req.Header.Set(kit.HeaderNonce, nonce)
		req.Header.Set(kit.HeaderSignature, sig)
		for _, h := range extra {
			k, v, ok := strings.Cut(h, ":")
			if ok {
				req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
			}
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Println("送出失敗：", err)
			return
		}
		out, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("第 %d 次：%d %s", i, resp.StatusCode, out)
		if len(out) == 0 || out[len(out)-1] != '\n' {
			fmt.Println()
		}
	}
}