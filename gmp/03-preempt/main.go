package main

import (
	"fmt"
	"runtime"
	"time"
)

func main() {
	runtime.GOMAXPROCS(1) // 只留一個 P，讓問題現形

	go func() {
		for { // 沒有函式呼叫的死迴圈：沒有任何協作式搶佔點
		}
	}()

	time.Sleep(100 * time.Millisecond) // main 讓出 P，死迴圈開始霸佔
	fmt.Println("main 拿回 P 了：死迴圈被搶佔")
}