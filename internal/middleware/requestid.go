package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/yashbhoomkar/email-agent/internal/logx"
	"log/slog"
)

const HeaderRequestID = "X-Request-ID"

type ctxKey int

const reqIDKey ctxKey = 1

// RequestID attaches a correlation id to the context and response headers.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get(HeaderRequestID)
		if reqID == "" {
			reqID = randomID()
		}
		w.Header().Set(HeaderRequestID, reqID)

		// Augment any logger already in context with req_id.
		logger := logx.From(r.Context()).With(slog.String("req_id", reqID))
		ctx := context.WithValue(logx.Into(r.Context(), logger), reqIDKey, reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func randomID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
