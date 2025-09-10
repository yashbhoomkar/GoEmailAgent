package handlers

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/yashbhoomkar/email-agent/internal/imapx"
	"github.com/yashbhoomkar/email-agent/internal/logx"
)

func ImapPing(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())

	host := getenv("IMAP_HOST", "")
	user := os.Getenv("IMAP_USER")
	pass := os.Getenv("IMAP_PASS")
	portStr := getenv("IMAP_PORT", "993")

	if host == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "IMAP env not set (IMAP_HOST, IMAP_USER, IMAP_PASS[, IMAP_PORT])",
		})
		return
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad IMAP_PORT"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	if err := imapx.Ping(ctx, host, port, user, pass); err != nil {
		l.Error("imap_ping_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "imap ping failed: " + err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "imap_ok"})
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
