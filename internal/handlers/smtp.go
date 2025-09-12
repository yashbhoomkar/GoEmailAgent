package handlers

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/smtp"
	"os"
	"strconv"

	"github.com/jordan-wright/email"
	"github.com/yashbhoomkar/email-agent/internal/logx"
)

type AttachmentReq struct {
	Filename      string `json:"filename"`
	ContentBase64 string `json:"content_base64"`
	ContentType   string `json:"content_type,omitempty"`
	Inline        bool   `json:"inline,omitempty"`
	ContentID     string `json:"content_id,omitempty"`
}

type SendEmailReq struct {
	From        string          `json:"from,omitempty"`   // defaults to SMTP_FROM env
	To          []string        `json:"to"`
	Cc          []string        `json:"cc,omitempty"`
	Bcc         []string        `json:"bcc,omitempty"`
	Subject     string          `json:"subject"`
	Text        string          `json:"text,omitempty"`
	HTML        string          `json:"html,omitempty"`
	Attachments []AttachmentReq `json:"attachments,omitempty"`
}

func SmtpSend(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())

	host := getenv("SMTP_HOST", "")
	portStr := getenv("SMTP_PORT", "587")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	defFrom := os.Getenv("SMTP_FROM")
	tlsMode := getenv("SMTP_TLS_MODE", "starttls") // "ssl" (465) or "starttls" (587)

	if host == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "SMTP env not set (SMTP_HOST, SMTP_PORT, SMTP_USER, SMTP_PASS[, SMTP_FROM, SMTP_TLS_MODE])",
		})
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad SMTP_PORT"})
		return
	}

	var req SendEmailReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if len(req.To) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "to: at least one recipient required"})
		return
	}
	if req.From == "" {
		req.From = defFrom
	}
	if req.From == "" {
		req.From = user
	}

	em := email.NewEmail()
	em.From = req.From
	em.To = req.To
	em.Cc = req.Cc
	em.Bcc = req.Bcc
	em.Subject = req.Subject
	if req.Text != "" {
		em.Text = []byte(req.Text)
	}
	if req.HTML != "" {
		em.HTML = []byte(req.HTML)
	}
	// Attachments
	// Attachments
	for _, a := range req.Attachments {
		if a.Filename == "" || a.ContentBase64 == "" {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(a.ContentBase64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "bad base64 for " + a.Filename,
			})
			return
		}
		att, err := em.Attach(bytes.NewReader(data), a.Filename, a.ContentType)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "attach failed: " + err.Error(),
			})
			return
		}
		if a.Inline {
			att.Header.Set("Content-Disposition", "inline")
			if a.ContentID != "" {
				att.Header.Set("Content-ID", "<"+a.ContentID+">")
			}
		}
}


	addr := fmt.Sprintf("%s:%d", host, port)
	auth := smtp.PlainAuth("", user, pass, host)

	switch tlsMode {
	case "ssl": // e.g., port 465
		err = em.SendWithTLS(addr, auth, &tls.Config{ServerName: host})
	default: // "starttls" on 587 (or even 25 if server supports)
		err = em.Send(addr, auth)
	}
	if err != nil {
		l.Error("smtp_send_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "smtp send failed: " + err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}
