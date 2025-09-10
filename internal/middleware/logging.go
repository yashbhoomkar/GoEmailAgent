package middleware

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/yashbhoomkar/email-agent/internal/logx"
	"log/slog"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	size   int
}

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.size += n
	return n, err
}

// AccessLog logs each request with method, path, dur, status, size, ua, ip.
func AccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}

		logger := logx.From(r.Context()).With(
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("query", r.URL.RawQuery),
			slog.String("remote_ip", clientIP(r)),
			slog.String("user_agent", r.UserAgent()),
		)

		ctx := logx.Into(r.Context(), logger)
		next.ServeHTTP(rec, r.WithContext(ctx))

		logger.Info("http_request",
			slog.Int("status", rec.status),
			slog.Int("bytes", rec.size),
			slog.Duration("dur", time.Since(start)),
		)
	})
}

func clientIP(r *http.Request) string {
	// honor common proxy headers if present
	for _, h := range []string{"X-Forwarded-For", "X-Real-IP"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			parts := strings.Split(v, ",")
			return strings.TrimSpace(parts[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
