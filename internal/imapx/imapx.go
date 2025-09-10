package imapx

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"github.com/emersion/go-imap/client"
)

func Ping(ctx context.Context, host string, port int, username, password string) error {
	addr := fmt.Sprintf("%s:%d", host, port)

	d := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := &tls.Config{ServerName: host}

	c, err := client.DialWithDialerTLS(d, addr, tlsCfg)
	if err != nil {
		return err
	}
	defer func() { _ = c.Logout() }()

	if err := c.Login(username, password); err != nil {
		return err
	}

	// Select INBOX in read-only mode and do a NOOP for a light-weight ping
	if _, err := c.Select("INBOX", true); err != nil {
		return err
	}
	if err := c.Noop(); err != nil {
		return err
	}
	return nil
}
