// open/02-envelope/main.go
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/Yooouuuuuuu/go-backend-notes/demo/open/kit"
	"github.com/Yooouuuuuuu/go-backend-notes/demo/store/lab"
)

type Item struct {
	ID   string `json:"id"` // ID 用字串
	Name string `json:"name"`
}

// 假資料：55 筆，id 從 1 到 55
var items = func() []Item {
	out := make([]Item, 0, 55)
	for i := 1; i <= 55; i++ {
		out = append(out, Item{ID: strconv.Itoa(i), Name: fmt.Sprintf("item-%02d", i)})
	}
	return out
}()

// page_token 是「上一頁最後一筆的 id」編碼後的字串，對呼叫者不透明
func encodeToken(lastID int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(lastID)))
}

func decodeToken(token string) (int, error) {
	if token == "" {
		return 0, nil // 沒帶 token 就是第一頁
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(string(b))
}

func listItems(ctx context.Context, in *kit.Input) (any, error) {
	size := 10 // 預設值
	if s := in.Query.Get("page_size"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return nil, kerrors.BadRequest("INVALID_PAGE_SIZE", "page_size must be a positive number")
		}
		size = n
	}
	if size > 20 {
		size = 20 // 上限：超過就當成上限
	}
	after, err := decodeToken(in.Query.Get("page_token"))
	if err != nil {
		return nil, kerrors.BadRequest("INVALID_PAGE_TOKEN", "page_token is invalid")
	}

	// 相當於 SQL 的 WHERE id > after ORDER BY id LIMIT size
	page := []Item{}
	last := after
	for i := after; i < len(items) && len(page) < size; i++ {
		page = append(page, items[i])
		last = i + 1
	}
	next := ""
	if last < len(items) {
		next = encodeToken(last)
	}
	return map[string]any{"items": page, "next_page_token": next}, nil
}

func getItem(ctx context.Context, in *kit.Input) (any, error) {
	id, err := strconv.Atoi(in.Vars.Get("id"))
	if err != nil {
		return nil, kerrors.BadRequest("INVALID_ID", "id must be a number")
	}
	if id < 1 || id > len(items) {
		return nil, kerrors.NotFound("ITEM_NOT_FOUND", "item not found")
	}
	return items[id-1], nil
}

// 模擬資料層回傳了普通的 Go error
func boom(ctx context.Context, in *kit.Input) (any, error) {
	return nil, errors.New("dial tcp 10.0.0.8:3306: connect: connection refused")
}

func main() {
	opts := []khttp.ServerOption{
		khttp.Address(":8000"),
		khttp.Timeout(2 * time.Second),
	}
	if len(os.Args) > 1 && os.Args[1] == "default" {
		fmt.Println("使用 Kratos 預設的輸出格式")
	} else {
		fmt.Println("使用統一的輸出格式")
		opts = append(opts,
			khttp.Filter(kit.RequestID),
			khttp.ResponseEncoder(kit.EncodeResponse),
			khttp.ErrorEncoder(kit.EncodeError),
			khttp.NotFoundHandler(kit.NotFound),
			khttp.MethodNotAllowedHandler(kit.MethodNotAllowed),
		)
	}
	srv := khttp.NewServer(opts...)
	r := srv.Route("/")
	kit.Handle(r, "GET", "/v1/items", "/open.v1.Item/List", listItems)
	kit.Handle(r, "GET", "/v1/items/{id}", "/open.v1.Item/Get", getItem)
	kit.Handle(r, "GET", "/v1/boom", "/open.v1.Item/Boom", boom)

	lab.Run(srv)
}