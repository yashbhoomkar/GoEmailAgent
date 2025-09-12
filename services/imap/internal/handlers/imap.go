package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/yashbhoomkar/email-agent/services/imap/internal/http/middleware"
	"github.com/yashbhoomkar/email-agent/services/imap/internal/imapx"
)

func getenv(k, d string) string { if v := os.Getenv(k); v != "" { return v }; return d }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func ImapPing(w http.ResponseWriter, r *http.Request) {
	l := slog.With("req_id", middleware.ReqID(r.Context()))
	host := getenv("IMAP_HOST", "")
	user := os.Getenv("IMAP_USER")
	pass := os.Getenv("IMAP_PASS")
	portStr := getenv("IMAP_PORT", "993")
	l.Debug("imap_ping_start", "host", host, "port", portStr)

	if host == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "IMAP env not set (IMAP_HOST, IMAP_USER, IMAP_PASS[, IMAP_PORT, IMAP_MAILBOX])",
		})
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		l.Error("imap_ping_error", "err", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad IMAP_PORT"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	start := time.Now() // <-- declare start
	if err := imapx.Ping(ctx, host, port, user, pass); err != nil {
		l.Error("imap_ping_error", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "imap ping failed: " + err.Error()})
		return
	}

	l.Info("imap_ping_ok", "dur", time.Since(start))
	writeJSON(w, http.StatusOK, map[string]string{"status": "imap_ok"})
}

func ImapMessages(w http.ResponseWriter, r *http.Request) {
	l := slog.With("req_id", middleware.ReqID(r.Context()))
	host := getenv("IMAP_HOST", "")
	user := os.Getenv("IMAP_USER")
	pass := os.Getenv("IMAP_PASS")
	portStr := getenv("IMAP_PORT", "993")
	mbox := getenv("IMAP_MAILBOX", "INBOX")

	limit := 0
	if qs := r.URL.Query().Get("limit"); qs != "" {
		if n, err := strconv.Atoi(qs); err == nil {
			limit = n
		}
	}
	l.Debug("imap_list_start", "host", host, "port", portStr, "mailbox", mbox, "limit", limit)

	if host == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "IMAP env not set (IMAP_HOST, IMAP_USER, IMAP_PASS[, IMAP_PORT, IMAP_MAILBOX])",
		})
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		l.Error("imap_list_error", "err", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad IMAP_PORT"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	start := time.Now() // <-- declare start
	full, err := imapx.ListFull(ctx, host, port, user, pass, mbox, limit)
	if err != nil {
		l.Error("imap_list_error", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "imap list failed: " + err.Error()})
		return
	}
	l.Info("imap_list_ok", "count", len(full), "dur", time.Since(start))

	type mini struct {
		UID     uint32    `json:"uid"`
		From    string    `json:"from"`
		Subject string    `json:"subject"`
		Date    time.Time `json:"date"`
	}
	minis := make([]mini, 0, len(full))
	for _, m := range full {
		from := ""
		if len(m.Envelope.From) > 0 {
			a := m.Envelope.From[0]
			if a.Name != "" {
				from = fmt.Sprintf("%s <%s>", a.Name, a.Email)
			} else {
				from = a.Email
			}
		}
		minis = append(minis, mini{UID: m.UID, From: from, Subject: m.Envelope.Subject, Date: m.Envelope.Date})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox":  mbox,
		"count":    len(minis),
		"messages": minis,
	})
}

func ImapMessagesFull(w http.ResponseWriter, r *http.Request) {
	l := slog.With("req_id", middleware.ReqID(r.Context()))
	host := getenv("IMAP_HOST", "")
	user := os.Getenv("IMAP_USER")
	pass := os.Getenv("IMAP_PASS")
	portStr := getenv("IMAP_PORT", "993")
	mbox := getenv("IMAP_MAILBOX", "INBOX")

	limit := 10 // <-- define limit before logging it
	if qs := r.URL.Query().Get("limit"); qs != "" {
		if n, err := strconv.Atoi(qs); err == nil {
			limit = n
		}
	}
	l.Debug("imap_full_list_start", "host", host, "port", portStr, "mailbox", mbox, "limit", limit)

	if host == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "IMAP env not set (IMAP_HOST, IMAP_USER, IMAP_PASS[, IMAP_PORT, IMAP_MAILBOX])",
		})
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		l.Error("imap_full_list_error", "err", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad IMAP_PORT"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	start := time.Now() // <-- declare start
	msgs, err := imapx.ListFull(ctx, host, port, user, pass, mbox, limit)
	if err != nil {
		l.Error("imap_full_list_error", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "imap full list failed: " + err.Error()})
		return
	}
	l.Info("imap_full_list_ok", "count", len(msgs), "dur", time.Since(start))

	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox":  mbox,
		"count":    len(msgs),
		"messages": msgs,
	})
}
