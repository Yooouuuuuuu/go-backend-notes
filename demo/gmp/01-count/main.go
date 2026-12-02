package main

import (
	"fmt"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"
)

func main() {
	fmt.Println("邏輯 CPU 數 NumCPU     =", runtime.NumCPU())
	fmt.Println("P 的數量 GOMAXPROCS    =", runtime.GOMAXPROCS(0)) // 傳 0 只查詢、不修改

	var wg sync.WaitGroup
	for i := 0; i < 100000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			time.Sleep(2 * time.Second) // G 進入等待，不佔用 M
		}()
	}
	time.Sleep(500 * time.Millisecond)

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Println("G 的數量 NumGoroutine  =", runtime.NumGoroutine())
	fmt.Println("M 的數量（建立過的執行緒）=", pprof.Lookup("threadcreate").Count())
	fmt.Printf("goroutine stack 佔用   = %.1f MB（平均每個 %.1f KB）\n",
		float64(ms.StackInuse)/1024/1024,
		float64(ms.StackInuse)/1024/float64(runtime.NumGoroutine()))
	wg.Wait()
}