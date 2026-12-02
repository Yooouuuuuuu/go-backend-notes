package main

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"runtime/pprof"
	"syscall"
	"time"
)

const n = 200

func threads() int { return pprof.Lookup("threadcreate").Count() }

func main() {
	mode := "chan"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	fmt.Printf("模式=%s  啟動前 M=%d\n", mode, threads())

	switch mode {
	case "chan": // 使用者態阻塞：G 掛到 channel 的等待佇列，M 繼續跑別的 G
		ch := make(chan int)
		for i := 0; i < n; i++ {
			go func() { <-ch }()
		}

	case "net": // 網路 I/O：fd 交給 netpoller，G 掛起，M 不阻塞
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			panic(err)
		}
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func() { c.Read(make([]byte, 1)) }() // 永遠等不到資料
			}
		}()
		for i := 0; i < n; i++ {
			c, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				panic(err)
			}
			go func() { c.Read(make([]byte, 1)) }()
		}

	case "syscall": // 阻塞式系統呼叫：M 卡在核心裡，P 被 hand off 給別的 M
		var p [2]int
		if err := syscall.Pipe(p[:]); err != nil {
			panic(err)
		}
		for i := 0; i < n; i++ {
			go func() { syscall.Read(p[0], make([]byte, 1)) }() // 直接 read(2)，不經 netpoller
		}
	}

	time.Sleep(time.Second)
	fmt.Printf("%d 個 goroutine 阻塞後  G=%d  M=%d\n", n, runtime.NumGoroutine(), threads())
}