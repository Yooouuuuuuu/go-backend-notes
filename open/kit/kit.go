// open/kit/kit.go
// OpenAPI 與 Webhook 實驗共用的工具：路由、request id、統一的回應與錯誤、簽章。
package kit

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// ===== 路由 =====

// Input 是每個 API 拿到的輸入：路徑變數、查詢參數、原始的 body。
type Input struct {
	Vars  url.Values
	Query url.Values
	Body  []byte
}

type Handler func(ctx context.Context, in *Input) (any, error)

// Handle 把 Handler 掛到「方法 + 路徑」上。它是 store/lab 的 Route 加上 POST 與 body 的版本。
func Handle(r *khttp.Router, method, path, op string, fn Handler) {
	r.Handle(method, path, func(ctx khttp.Context) error {
		khttp.SetOperation(ctx, op)
		body, err := io.ReadAll(ctx.Request().Body)
		if err != nil {
			return kerrors.BadRequest("BAD_BODY", "cannot read request body")
		}
		in := &Input{Vars: ctx.Vars(), Query: ctx.Query(), Body: body}
		h := ctx.Middleware(func(c context.Context, req any) (any, error) {
			return fn(c, req.(*Input))
		})
		out, err := h(ctx, in)
		if err != nil {
			return err
		}
		return ctx.Result(200, out)
	})
}

// ===== request id =====

const HeaderRequestID = "X-Request-Id"

type requestIDKey struct{}

// NewID 產生 16 個十六進位字元的隨機字串。
func NewID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// RequestID 是一個 Filter：替每個請求產生編號，放進 ctx 與回應的 header。
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := NewID()
		w.Header().Set(HeaderRequestID, id)
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// ===== 接入方的身分 =====

type appKey struct{}

func WithApp(ctx context.Context, app string) context.Context {
	return context.WithValue(ctx, appKey{}, app)
}

func AppFrom(ctx context.Context) string {
	app, _ := ctx.Value(appKey{}).(string)
	return app
}

// ===== 統一的回應與錯誤 =====

type envelope struct {
	Code      int    `json:"code"`
	Reason    string `json:"reason,omitempty"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	RequestID string `json:"request_id"`
}

// EncodeResponse 把成功的結果包成統一的格式。給 khttp.ResponseEncoder 用。
func EncodeResponse(w http.ResponseWriter, r *http.Request, v any) error {
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(envelope{
		Code: 0, Message: "ok", Data: v, RequestID: RequestIDFrom(r.Context()),
	})
}

// EncodeError 把錯誤轉成統一的格式。給 khttp.ErrorEncoder 用，Filter 裡也可以直接呼叫。
func EncodeError(w http.ResponseWriter, r *http.Request, err error) {
	se := kerrors.FromError(err)
	code, reason, message := int(se.Code), se.Reason, se.Message
	switch {
	case errors.Is(err, context.DeadlineExceeded): // 逾時：轉成 504
		code, reason, message = 504, "TIMEOUT", "request timeout"
	case code >= 500 && reason == "": // 不是我們主動回的錯誤：只寫日誌，對外遮蔽
		fmt.Printf("  [內部錯誤] request_id=%s %v\n", RequestIDFrom(r.Context()), err)
		reason, message = "INTERNAL", "internal error"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(envelope{
		Code: code, Reason: reason, Message: message, RequestID: RequestIDFrom(r.Context()),
	})
}

// NotFound 與 MethodNotAllowed 讓 404、405 也走統一的格式。
var (
	NotFound = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		EncodeError(w, r, kerrors.NotFound("ROUTE_NOT_FOUND", "no such route"))
	})
	MethodNotAllowed = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		EncodeError(w, r, kerrors.New(405, "METHOD_NOT_ALLOWED", "method not allowed"))
	})
)

// ===== 簽章 =====

const (
	HeaderAppKey    = "X-App-Key"
	HeaderTimestamp = "X-Timestamp"
	HeaderNonce     = "X-Nonce"
	HeaderSignature = "X-Signature"
)

// Canonical 組出待簽字串。用戶端與伺服器都呼叫這個函式，確保組法一致。
func Canonical(method, path, rawQuery, timestamp, nonce string, body []byte) string {
	sum := sha256.Sum256(body)
	return strings.Join([]string{
		method, path, rawQuery, timestamp, nonce, hex.EncodeToString(sum[:]),
	}, "\n")
}

// Sign 用密鑰對一段文字算 HMAC-SHA256，回傳十六進位字串。
func Sign(secret, message string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// SameSignature 用固定時間的方式比對兩個簽章。
func SameSignature(a, b string) bool {
	return hmac.Equal([]byte(a), []byte(b))
}

// SignWebhook 是 Webhook 用的簽章：對「時間戳.body」簽。
func SignWebhook(secret, timestamp string, body []byte) string {
	return Sign(secret, timestamp+"."+string(body))
}