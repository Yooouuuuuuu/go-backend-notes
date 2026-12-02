// store/load/main.go
// 壓測程式：同時用 c 個連線，總共發 n 個請求，印出狀態碼分布與延遲。只用標準函式庫。
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

func main() {
	url := flag.String("url", "", "要打的網址")
	c := flag.Int("c", 50, "並發數：同時有幾個請求在進行")
	n := flag.Int("n", 200, "總共發幾個請求")
	t := flag.Duration("t", 30*time.Second, "用戶端自己的逾時")
	flag.Parse()
	if *url == "" {
		fmt.Println(`用法：go run ./demo/store/load -url "http://127.0.0.1:8000/slow" -c 200 -n 600`)
		return
	}

	client := &http.Client{
		Timeout:   *t,
		Transport: &http.Transport{MaxIdleConnsPerHost: *c},
	}

	jobs := make(chan struct{}, *n)
	for i := 0; i < *n; i++ {
		jobs <- struct{}{}
	}
	close(jobs)

	var (
		mu    sync.Mutex
		codes = map[string]int{}
		lats  []time.Duration
		wg    sync.WaitGroup
		start = time.Now()
	)
	for i := 0; i < *c; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				t0 := time.Now()
				key := ""
				resp, err := client.Get(*url)
				if err != nil {
					key = "用戶端錯誤（逾時或連不上）"
				} else {
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
					key = fmt.Sprint(resp.StatusCode)
				}
				d := time.Since(t0)
				mu.Lock()
				codes[key]++
				lats = append(lats, d)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	total := time.Since(start)

	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	pct := func(p float64) time.Duration {
		return lats[int(float64(len(lats)-1)*p)].Round(time.Millisecond)
	}
	fmt.Printf("並發 %d，共 %d 個請求\n", *c, *n)
	fmt.Printf("總耗時   %v\n", total.Round(time.Millisecond))
	fmt.Printf("每秒完成 %.0f 個\n", float64(*n)/total.Seconds())
	fmt.Printf("延遲     p50=%v p95=%v p99=%v 最慢=%v\n", pct(0.50), pct(0.95), pct(0.99), pct(1))
	fmt.Println("狀態碼  ", codes)
}