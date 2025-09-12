package imapx

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
)

type Address struct {
	Name    string `json:"name,omitempty"`
	Mailbox string `json:"mailbox,omitempty"`
	Host    string `json:"host,omitempty"`
	Email   string `json:"email,omitempty"`
}

type Envelope struct {
	From      []Address `json:"from,omitempty"`
	Sender    []Address `json:"sender,omitempty"`
	ReplyTo   []Address `json:"reply_to,omitempty"`
	To        []Address `json:"to,omitempty"`
	Cc        []Address `json:"cc,omitempty"`
	Bcc       []Address `json:"bcc,omitempty"`
	MessageID string    `json:"message_id,omitempty"`
	InReplyTo string    `json:"in_reply_to,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	Date      time.Time `json:"date,omitempty"`
}

type BodyPart struct {
	MIMEType    string            `json:"mime_type,omitempty"`
	MIMESubtype string            `json:"mime_subtype,omitempty"`
	Params      map[string]string `json:"params,omitempty"`
	Disposition string            `json:"disposition,omitempty"`
	DispParams  map[string]string `json:"disposition_params,omitempty"`
	Encoding    string            `json:"encoding,omitempty"`
	ID          string            `json:"id,omitempty"`
	Size        uint32            `json:"size,omitempty"`
	Filename    string            `json:"filename,omitempty"`
	IsMultipart bool              `json:"is_multipart"`
	ChildParts  []BodyPart        `json:"child_parts,omitempty"`
}

type MessageFull struct {
	SeqNum       uint32     `json:"seq_num"`
	UID          uint32     `json:"uid"`
	Flags        []string   `json:"flags,omitempty"`
	InternalDate time.Time  `json:"internal_date,omitempty"`
	Size         uint32     `json:"rfc822_size,omitempty"`
	Envelope     Envelope   `json:"envelope"`
	BodyStruct   *BodyPart  `json:"body_structure,omitempty"`
	RawRFC822B64 string     `json:"raw_rfc822_b64,omitempty"`
}

func dialTLS(host string, port int) (*client.Client, error) {
	addr := fmt.Sprintf("%s:%d", host, port)
	d := &net.Dialer{Timeout: 15 * time.Second}
	tlsCfg := &tls.Config{ServerName: host}
	return client.DialWithDialerTLS(d, addr, tlsCfg)
}

func Ping(ctx context.Context, host string, port int, user, pass string) error {
    slog.Debug("imap_dial_start", "host", host, "port", port)
    c, err := dialTLS(host, port); if err != nil { slog.Error("imap_dial_error", "err", err); return err }
    defer func() { _ = c.Logout() }()
    slog.Debug("imap_login_start")
    if err := c.Login(user, pass); err != nil { slog.Error("imap_login_error", "err", err); return err }
    slog.Debug("imap_select_start", "mailbox", "INBOX")
    if _, err := c.Select("INBOX", true); err != nil { slog.Error("imap_select_error", "err", err); return err }
    slog.Debug("imap_noop_start")
    if err := c.Noop(); err != nil { slog.Error("imap_noop_error", "err", err); return err }
    slog.Debug("imap_ping_ok")
    return nil
}

func ListFull(ctx context.Context, host string, port int, user, pass, mailbox string, limit int) ([]MessageFull, error) {
    slog.Debug("imap_dial_start", "host", host, "port", port)
    c, err := dialTLS(host, port); if err != nil { slog.Error("imap_dial_error", "err", err); return nil, err }
    defer func() { _ = c.Logout() }()
    if err := c.Login(user, pass); err != nil { slog.Error("imap_login_error", "err", err); return nil, err }
    slog.Debug("imap_select_start", "mailbox", mailbox)
    if _, err := c.Select(mailbox, true); err != nil { slog.Error("imap_select_error", "err", err); return nil, err }

    slog.Debug("imap_search_start", "mailbox", mailbox)
    crit := imap.NewSearchCriteria(); crit.WithoutFlags = []string{imap.DeletedFlag}
    ids, err := c.Search(crit); if err != nil { slog.Error("imap_search_error", "err", err); return nil, err }
    slog.Debug("imap_search_ok", "count", len(ids), "limit", limit)
    if len(ids) == 0 { return []MessageFull{}, nil }
    if limit > 0 && len(ids) > limit { ids = ids[len(ids)-limit:] }

    seqset := new(imap.SeqSet); seqset.AddNum(ids...)
    section := &imap.BodySectionName{}
    items := []imap.FetchItem{imap.FetchEnvelope, imap.FetchUid, imap.FetchFlags, imap.FetchInternalDate, imap.FetchRFC822Size, imap.FetchBodyStructure, section.FetchItem()}

    slog.Debug("imap_fetch_start", "messages", len(ids))

	ch := make(chan *imap.Message, 64)
	done := make(chan error, 1)
	go func() { done <- c.Fetch(seqset, items, ch) }()

	out := make([]MessageFull, 0, len(ids))
	for m := range ch {
		raw := []byte(nil)
		if r := m.GetBody(section); r != nil {
			var buf bytes.Buffer
			_, _ = io.Copy(&buf, r)
			raw = buf.Bytes()
		}
		out = append(out, MessageFull{
			SeqNum:       m.SeqNum,
			UID:          m.Uid,
			Flags:        m.Flags,
			InternalDate: m.InternalDate,
			Size:         m.Size,
			Envelope:     convertEnvelope(m.Envelope),
			BodyStruct:   convertBodyStruct(m.BodyStructure),
			RawRFC822B64: base64.StdEncoding.EncodeToString(raw),
		})
	}
	if err := <-done; err != nil {
		return nil, err
	}

	slog.Debug("imap_fetch_ok", "returned", len(out))
	return out, nil
}

func convertEnvelope(e *imap.Envelope) Envelope {
	if e == nil {
		return Envelope{}
	}
	return Envelope{
		From:      convertAddrList(e.From),
		Sender:    convertAddrList(e.Sender),
		ReplyTo:   convertAddrList(e.ReplyTo),
		To:        convertAddrList(e.To),
		Cc:        convertAddrList(e.Cc),
		Bcc:       convertAddrList(e.Bcc),
		MessageID: e.MessageId,
		InReplyTo: e.InReplyTo,
		Subject:   e.Subject,
		Date:      e.Date,
	}
}

func convertAddrList(addrs []*imap.Address) []Address {
	if len(addrs) == 0 {
		return nil
	}
	out := make([]Address, 0, len(addrs))
	for _, a := range addrs {
		email := ""
		if a != nil {
			email = fmt.Sprintf("%s@%s", a.MailboxName, a.HostName)
		}
		out = append(out, Address{
			Name:    a.PersonalName,
			Mailbox: a.MailboxName,
			Host:    a.HostName,
			Email:   email,
		})
	}
	return out
}

func convertBodyStruct(bs *imap.BodyStructure) *BodyPart {
	if bs == nil {
		return nil
	}
	p := &BodyPart{
		MIMEType:    bs.MIMEType,
		MIMESubtype: bs.MIMESubType, // capital T is correct in the lib
		Params:      bs.Params,
		Disposition: bs.Disposition,
		DispParams:  bs.DispositionParams,
		Encoding:    bs.Encoding,
		ID:          bs.Id,
		Size:        bs.Size,
		IsMultipart: len(bs.Parts) > 0,
	}
	if fn := bs.Params["name"]; fn != "" {
		p.Filename = fn
	} else if fn := bs.DispositionParams["filename"]; fn != "" {
		p.Filename = fn
	}
	if len(bs.Parts) > 0 {
		p.ChildParts = make([]BodyPart, 0, len(bs.Parts))
		for _, child := range bs.Parts {
			if c := convertBodyStruct(child); c != nil {
				p.ChildParts = append(p.ChildParts, *c)
			}
		}
	}
	return p
}
