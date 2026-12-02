package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"
)

func main() {
	burners := 0
	if len(os.Args) > 1 {
		burners, _ = strconv.Atoi(os.Args[1])
	}

	// 背景負載：純運算、永不主動讓出的 G
	for i := 0; i < burners; i++ {
		go func() {
			for {
			}
		}()
	}

	// 模擬「等資料庫回覆」的請求：每次等 1 ms，量測實際多久才被排到
	const rounds = 100
	var total, worst time.Duration
	for i := 0; i < rounds; i++ {
		start := time.Now()
		time.Sleep(time.Millisecond)                 // G 進入等待，1 ms 後變回可執行
		late := time.Since(start) - time.Millisecond // 多出來的就是排隊時間
		total += late
		if late > worst {
			worst = late
		}
	}

	fmt.Printf("P=%d  純運算 G=%d  平均多等 %v  最久多等 %v\n",
		runtime.GOMAXPROCS(0), burners,
		(total / rounds).Round(time.Microsecond), worst.Round(time.Microsecond))
}