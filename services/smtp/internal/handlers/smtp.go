package handlers

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jordan-wright/email"
	"github.com/yashbhoomkar/email-agent/services/smtp/internal/http/middleware"
)

func getenv(k, d string) string { if v := os.Getenv(k); v != "" { return v }; return d }

type sendReq struct {
	From        string   `json:"from,omitempty"` // optional; defaults to SMTP_FROM or SMTP_USER
	To          []string `json:"to"`
	Cc          []string `json:"cc,omitempty"`
	Bcc         []string `json:"bcc,omitempty"`
	Subject     string   `json:"subject"`
	Text        string   `json:"text,omitempty"`
	HTML        string   `json:"html,omitempty"`
	Attachments []string `json:"attachments,omitempty"` // local file paths (dev)
	Inline      []struct {
		Path string `json:"path"`           // file path to embed
		CID  string `json:"cid,omitempty"`  // optional hint; we return the actual CID used
	} `json:"inline,omitempty"`
}

func SMTPPing(w http.ResponseWriter, r *http.Request) {
	l := slog.With("req_id", middleware.ReqID(r.Context()))
	host := getenv("SMTP_HOST", "")
	portStr := getenv("SMTP_PORT", "587")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	mode := strings.ToLower(getenv("SMTP_TLS", "starttls")) // starttls|tls|none

	if host == "" || portStr == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "SMTP env not set (SMTP_HOST, SMTP_PORT[, SMTP_USER, SMTP_PASS, SMTP_TLS])"})
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad SMTP_PORT"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	start := time.Now()
	if err := smtpHandshake(ctx, host, port, user, pass, mode); err != nil {
		l.Error("smtp_ping_error", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "smtp ping failed: " + err.Error()})
		return
	}
	l.Info("smtp_ping_ok", "dur", time.Since(start), "mode", mode, "host", host, "port", port)
	writeJSON(w, http.StatusOK, map[string]string{"status": "smtp_ok"})
}

func SMTPSend(w http.ResponseWriter, r *http.Request) {
	l := slog.With("req_id", middleware.ReqID(r.Context()))
	host := getenv("SMTP_HOST", "")
	portStr := getenv("SMTP_PORT", "587")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	fromDefault := getenv("SMTP_FROM", user)
	mode := strings.ToLower(getenv("SMTP_TLS", "starttls"))

	if host == "" || portStr == "" || user == "" || pass == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "SMTP env not set (SMTP_HOST, SMTP_PORT, SMTP_USER, SMTP_PASS[, SMTP_FROM, SMTP_TLS])"})
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad SMTP_PORT"})
		return
	}

	var req sendReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json: " + err.Error()})
		return
	}
	if len(req.To) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "to is required"})
		return
	}

	em := email.NewEmail()
	em.From = pickFrom(req.From, fromDefault)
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
	for _, p := range req.Attachments {
		if _, err := em.AttachFile(p); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "attach failed: " + err.Error()})
			return
		}
	}
	// Inline embeds (attach + set Content-ID + mark HTMLRelated)
	inlineCIDs := map[string]string{}
	for _, in := range req.Inline {
		a, err := em.AttachFile(in.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "embed failed: " + err.Error()})
			return
		}
		// make sure MIME header exists
		if a.Header == nil {
			a.Header = textproto.MIMEHeader{}
		}
		// pick/generate a CID
		cid := strings.TrimSpace(in.CID)
		if cid == "" {
			cid = fmt.Sprintf("%d-inline", time.Now().UnixNano())
		}
		a.Header.Set("Content-ID", "<"+cid+">")
		a.HTMLRelated = true // mark as related so mailers treat it as inline
		inlineCIDs[in.Path] = cid
	}

	// Send via our custom SMTP client so we handle STARTTLS/TLS modes explicitly.
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	start := time.Now()
	if err := smtpSend(ctx, em, host, port, user, pass, mode); err != nil {
		l.Error("smtp_send_error", "err", err, "to_count", len(req.To), "cc_count", len(req.Cc), "bcc_count", len(req.Bcc))
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "smtp send failed: " + err.Error()})
		return
	}
	l.Info("smtp_send_ok",
		"dur", time.Since(start),
		"mode", mode,
		"to_count", len(req.To),
		"cc_count", len(req.Cc),
		"bcc_count", len(req.Bcc),
		"subject", req.Subject,
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "sent",
		"from":        em.From,
		"to":          req.To,
		"cc":          req.Cc,
		"bcc":         req.Bcc,
		"subject":     req.Subject,
		"inline_cids": inlineCIDs, // path -> CID used
	})
}

func pickFrom(reqFrom, def string) string {
	f := strings.TrimSpace(reqFrom)
	if f == "" {
		f = def
	}
	// Ensure a valid address format
	if _, err := mail.ParseAddress(f); err == nil {
		return f
	}
	// If user passed only mailbox, make it a simple address
	if !strings.Contains(f, "<") && strings.Contains(f, "@") {
		return f
	}
	// Fall back to default if still weird
	return def
}

// smtpHandshake dials SMTP and (optionally) AUTH, without sending a message.
func smtpHandshake(ctx context.Context, host string, port int, user, pass, mode string) error {
	addr := fmt.Sprintf("%s:%d", host, port)
	dialer := &net.Dialer{Timeout: 15 * time.Second}

	var c *smtp.Client
	var conn net.Conn
	var err error

	switch mode {
	case "tls", "smtps":
		tcfg := &tls.Config{ServerName: host}
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tcfg)
		if err != nil {
			return err
		}
		c, err = smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
	default: // "starttls" (default) or "none"
		conn, err = dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return err
		}
		c, err = smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		if mode == "starttls" {
			tcfg := &tls.Config{ServerName: host}
			if ok, _ := c.Extension("STARTTLS"); ok {
				if err := c.StartTLS(tcfg); err != nil {
					_ = c.Quit()
					return err
				}
			}
		}
	}

	// Try AUTH if creds present
	if user != "" && pass != "" {
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
				_ = c.Quit()
				return err
			}
		}
	}
	_ = c.Quit()
	return nil
}

// smtpSend sends the built MIME message via SMTP with STARTTLS/TLS as requested.
func smtpSend(ctx context.Context, em *email.Email, host string, port int, user, pass, mode string) error {
	addr := fmt.Sprintf("%s:%d", host, port)
	dialer := &net.Dialer{Timeout: 20 * time.Second}

	var c *smtp.Client
	var conn net.Conn
	var err error

	switch mode {
	case "tls", "smtps":
		tcfg := &tls.Config{ServerName: host}
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tcfg)
		if err != nil {
			return err
		}
		c, err = smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
	default: // "starttls" (default) or "none"
		conn, err = dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return err
		}
		c, err = smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		if mode == "starttls" {
			tcfg := &tls.Config{ServerName: host}
			if ok, _ := c.Extension("STARTTLS"); ok {
				if err := c.StartTLS(tcfg); err != nil {
					_ = c.Quit()
					return err
				}
			}
		}
	}

	// AUTH
	if user != "" && pass != "" {
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
				_ = c.Quit()
				return err
			}
		}
	}

	// MAIL FROM
	fromAddr, err := mail.ParseAddress(em.From)
	if err != nil {
		_ = c.Quit()
		return fmt.Errorf("bad from: %w", err)
	}
	if err := c.Mail(fromAddr.Address); err != nil {
		_ = c.Quit()
		return err
	}

	// RCPTs (To/Cc/Bcc)
	addrs := append(append([]string{}, em.To...), append(em.Cc, em.Bcc...)...)
	for _, a := range addrs {
		parsed, err := mail.ParseAddress(a)
		if err != nil {
			_ = c.Quit()
			return fmt.Errorf("bad rcpt %q: %w", a, err)
		}
		if err := c.Rcpt(parsed.Address); err != nil {
			_ = c.Quit()
			return err
		}
	}

	// DATA
	wc, err := c.Data()
	if err != nil {
		_ = c.Quit()
		return err
	}
	raw, err := em.Bytes()
	if err != nil {
		_ = wc.Close()
		_ = c.Quit()
		return err
	}
	if _, err := wc.Write(raw); err != nil {
		_ = wc.Close()
		_ = c.Quit()
		return err
	}
	if err := wc.Close(); err != nil {
		_ = c.Quit()
		return err
	}

	return c.Quit()
}
