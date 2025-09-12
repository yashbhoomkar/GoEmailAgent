package handlers

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/yashbhoomkar/email-agent/internal/imapx"
	"github.com/yashbhoomkar/email-agent/internal/logx"
)

func ImapMessages(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())

	host := getenv("IMAP_HOST", "")
	user := os.Getenv("IMAP_USER")
	pass := os.Getenv("IMAP_PASS")
	portStr := getenv("IMAP_PORT", "993")
	mbox := getenv("IMAP_MAILBOX", "INBOX")

	// Optional: ?limit=100 (latest N); limit<=0 means "all"
	limit := 0
	if qs := r.URL.Query().Get("limit"); qs != "" {
		if n, err := strconv.Atoi(qs); err == nil {
			limit = n
		}
	}

	if host == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "IMAP env not set (IMAP_HOST, IMAP_USER, IMAP_PASS[, IMAP_PORT, IMAP_MAILBOX])",
		})
		return
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad IMAP_PORT"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	// Use the full fetch under the hood, then project a lighter shape
	full, err := imapx.ListMessagesFull(ctx, host, port, user, pass, mbox, limit)
	if err != nil {
		l.Error("imap_list_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "imap list failed: " + err.Error()})
		return
	}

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

		// "Print" them = log each one
		l.Info("imap_message", "uid", m.UID, "from", from, "subject", m.Envelope.Subject, "date", m.Envelope.Date)

		minis = append(minis, mini{
			UID:     m.UID,
			From:    from,
			Subject: m.Envelope.Subject,
			Date:    m.Envelope.Date,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox":  mbox,
		"count":    len(minis),
		"messages": minis, // use ?limit= to constrain
	})
}


func ImapMessagesFull(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())

	host := getenv("IMAP_HOST", "")
	user := os.Getenv("IMAP_USER")
	pass := os.Getenv("IMAP_PASS")
	portStr := getenv("IMAP_PORT", "993")
	mbox := getenv("IMAP_MAILBOX", "INBOX")

	limit := 10 // safer default
	if qs := r.URL.Query().Get("limit"); qs != "" {
		if n, err := strconv.Atoi(qs); err == nil {
			limit = n
		}
	}

	if host == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "IMAP env not set (IMAP_HOST, IMAP_USER, IMAP_PASS[, IMAP_PORT, IMAP_MAILBOX])",
		})
		return
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad IMAP_PORT"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second) // more time for big payloads
	defer cancel()

	msgs, err := imapx.ListMessagesFull(ctx, host, port, user, pass, mbox, limit)
	if err != nil {
		l.Error("imap_full_list_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "imap full list failed: " + err.Error()})
		return
	}

	// Log summary + one liner per msg
	l.Info("imap_full_messages_ok", "count", len(msgs), "mailbox", mbox)
	for _, m := range msgs {
		l.Info("imap_full_message",
			"uid", m.UID, "size", m.Size, "flags", m.Flags, "subject", m.Envelope.Subject)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox":  mbox,
		"count":    len(msgs),
		"messages": msgs,
	})
}
