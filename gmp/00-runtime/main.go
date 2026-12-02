package main

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
)

func main() {
	// 1. 查詢：核心數與 P 的數量
	fmt.Println("== 1. NumCPU / GOMAXPROCS ==")
	fmt.Println("邏輯核心數 NumCPU()     =", runtime.NumCPU())
	fmt.Println("P 的數量 GOMAXPROCS(0)  =", runtime.GOMAXPROCS(0)) // 傳 0 只查詢

	// 2. 查詢：目前有幾個 G
	fmt.Println("\n== 2. NumGoroutine ==")
	fmt.Println("啟動時          =", runtime.NumGoroutine())
	stop := make(chan struct{})
	for i := 0; i < 5; i++ {
		go func() { <-stop }() // 等到 stop 被關閉才結束
	}
	fmt.Println("多開 5 個之後   =", runtime.NumGoroutine())
	close(stop)
	time.Sleep(10 * time.Millisecond)
	fmt.Println("它們結束之後    =", runtime.NumGoroutine())

	// 3. Gosched：主動讓出 P
	fmt.Println("\n== 3. Gosched ==")
	prev := runtime.GOMAXPROCS(1) // 暫時只留一個 P，順序才固定
	done := make(chan struct{})
	go func() {
		fmt.Println("  子 G：輪到我了")
		close(done)
	}()
	fmt.Println("  main：Gosched 之前（子 G 已建立，但 P 還在我手上）")
	runtime.Gosched() // main 讓出 P，回到佇列排隊
	fmt.Println("  main：Gosched 之後")
	<-done
	runtime.GOMAXPROCS(prev) // 還原

	// 4. LockOSThread：把 G 綁在同一條執行緒上
	fmt.Println("\n== 4. LockOSThread ==")
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		fmt.Println("  沒綁定：用過的執行緒數 =", countThreads())
	}()
	go func() {
		defer wg.Done()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		fmt.Println("  有綁定：用過的執行緒數 =", countThreads())
	}()
	wg.Wait()

	// 5. GC：手動觸發垃圾回收
	fmt.Println("\n== 5. GC ==")
	data := make([]byte, 100<<20) // 配置 100 MB
	data[0] = 1
	fmt.Printf("  配置 100 MB 後 heap = %d MB\n", heapMB())
	data = nil   // 不再引用，變成垃圾
	runtime.GC() // 立刻回收，會等到回收完成才返回
	fmt.Printf("  手動 GC 之後   heap = %d MB\n", heapMB())

	// 6. 排程器內部的函式是小寫開頭，外部無法呼叫。
	//    把下一行的註解拿掉，編譯就會失敗：
	// runtime.handoffp(nil)
}

// countThreads 讓目前的 G 反覆睡眠再醒來，統計它總共在幾條不同的執行緒上跑過
func countThreads() int {
	seen := map[int]bool{}
	for i := 0; i < 2000; i++ {
		seen[syscall.Gettid()] = true
		time.Sleep(50 * time.Microsecond) // 每次醒來都可能換到別的 M
	}
	return len(seen)
}

func heapMB() uint64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc >> 20
}