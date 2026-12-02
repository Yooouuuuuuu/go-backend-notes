package main

import (
	"sync"
	"time"
)

// 純 CPU 運算，不會主動讓出
func burn(d time.Duration) {
	start := time.Now()
	for time.Since(start) < d {
		for i := 0; i < 1e6; i++ {
		}
	}
}

func main() {
	var wg sync.WaitGroup
	// 由「同一個」goroutine 連續建立 2000 個 G：
	// 先塞進目前這個 P 的本地佇列（上限 256），滿了溢出到全域佇列，
	// 其他 P 再透過 work stealing 來分擔。
	for i := 0; i < 2000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			burn(20 * time.Millisecond)
		}()
	}
	wg.Wait()
}