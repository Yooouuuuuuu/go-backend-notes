package main

import (
	"context"
	"fmt"
	"time"
)

// 自訂 key 型別，避免跟別的套件撞名
type key string

func show(name string, ctx context.Context) {
	d, ok := ctx.Deadline()
	left := "無期限"
	if ok {
		left = "剩 " + time.Until(d).Round(10*time.Millisecond).String()
	}
	fmt.Printf("%-8s %-10s trace=%-6v user=%-5v err=%v\n",
		name, left, ctx.Value(key("trace")), ctx.Value(key("user")), ctx.Err())
}

func main() {
	root := context.Background()                            // 根：什麼都沒有
	c1, cancel1 := context.WithTimeout(root, 1*time.Second) // server：加期限
	defer cancel1()
	c2 := context.WithValue(c1, key("trace"), "abc123")          // tracing：加 trace ID
	c3 := context.WithValue(c2, key("user"), 42)                 // 認證：加使用者 ID
	c4, cancel4 := context.WithTimeout(c3, 100*time.Millisecond) // data：更短的期限
	defer cancel4()

	fmt.Println("== 剛建立 ==")
	show("root", root)
	show("c1", c1)
	show("c2", c2)
	show("c3", c3)
	show("c4", c4)

	time.Sleep(150 * time.Millisecond)
	fmt.Println("== 150ms 後：只有 c4 到期 ==")
	show("c3", c3)
	show("c4", c4)

	cancel1()
	fmt.Println("== 取消 c1 後：底下全部結束 ==")
	show("root", root)
	show("c1", c1)
	show("c3", c3)

	fmt.Println("== 實際的型別 ==")
	fmt.Printf("%T\n%T\n%T\n", root, c1, c2)
	fmt.Println(c4)
}
