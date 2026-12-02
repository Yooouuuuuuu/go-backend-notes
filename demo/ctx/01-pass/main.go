package main

import (
	"context"
	"fmt"
	"time"
)

var start = time.Now()

func left(ctx context.Context) time.Duration {
	d, _ := ctx.Deadline()
	return time.Until(d).Round(10 * time.Millisecond)
}

func service(ctx context.Context) error {
	fmt.Println("service 剩餘", left(ctx))
	time.Sleep(300 * time.Millisecond) // 假裝在做參數檢查
	return biz(ctx)
}

func biz(ctx context.Context) error {
	fmt.Println("biz     剩餘", left(ctx))
	time.Sleep(300 * time.Millisecond) // 假裝在算業務規則
	return data(ctx)
}

func data(ctx context.Context) error {
	fmt.Println("data    剩餘", left(ctx))
	select {
	case <-time.After(2 * time.Second): // 假裝是一個要 2 秒的慢查詢
		return nil
	case <-ctx.Done(): // 期限到了
		return ctx.Err()
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	err := service(ctx)
	fmt.Println("結果:", err, " 總耗時", time.Since(start).Round(10*time.Millisecond))

	t := time.Now()
	for i := 0; i < 1_000_000; i++ {
		pass(ctx)
	}
	fmt.Println("傳遞 ctx 一次約", time.Since(t)/1_000_000)
}

//go:noinline
func pass(ctx context.Context) context.Context { return ctx }
