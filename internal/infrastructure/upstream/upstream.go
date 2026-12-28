// Package upstream opens authenticated connections to the real mail server.
package upstream

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/angwdev/smtp-gateway/internal/config"
)

// Client opens authenticated connections to the real mail server using the
// single gateway credential.
type Client struct {
	cfg config.Upstream
}

// New returns a Client configured to dial the given upstream.
//
//nolint:gocritic // hugeParam: config.Upstream is passed by value throughout
func New(cfg config.Upstream) *Client { return &Client{cfg: cfg} }

// Config returns the upstream configuration the client was built with.
func (u *Client) Config() config.Upstream { return u.cfg }

// Dial opens and authenticates a connection to the upstream server.
func (u *Client) Dial(ctx context.Context) (*smtp.Client, error) {
	tlsConf := &tls.Config{
		ServerName:         u.cfg.Host,
		InsecureSkipVerify: u.cfg.TLSSkipVerify, //nolint:gosec // operator opt-in via UPSTREAM_TLS_SKIP_VERIFY, not user input
		MinVersion:         tls.VersionTLS12,
	}
	d := net.Dialer{Timeout: u.cfg.Timeout}
	conn, err := d.DialContext(ctx, "tcp", u.cfg.Addr())
	if err != nil {
		return nil, err
	}

	var c *smtp.Client
	switch u.cfg.TLSMode {
	case "tls":
		tc := tls.Client(conn, tlsConf)
		hctx, cancel := context.WithTimeout(ctx, u.cfg.Timeout)
		err = tc.HandshakeContext(hctx)
		cancel()
		if err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("tls handshake: %w", err)
		}
		c = newClient(tc, u.cfg.Timeout)
		err = c.Hello(u.cfg.HeloName)
	case "starttls":
		// NewClientStartTLS greets with "localhost"; once TLS is up the client
		// re-introduces itself, so Hello sets our real name for the session.
		_ = conn.SetDeadline(time.Now().Add(u.cfg.Timeout))
		c, err = smtp.NewClientStartTLS(conn, tlsConf)
		_ = conn.SetDeadline(time.Time{})
		if err == nil {
			c.CommandTimeout = u.cfg.Timeout
			err = c.Hello(u.cfg.HeloName)
		}
	default:
		c = newClient(conn, u.cfg.Timeout)
		err = c.Hello(u.cfg.HeloName)
	}
	if err != nil {
		if c != nil {
			_ = c.Close()
		} else {
			_ = conn.Close()
		}
		return nil, err
	}

	if u.cfg.Username != "" {
		var mech sasl.Client
		switch {
		case c.SupportsAuth("PLAIN"):
			mech = sasl.NewPlainClient("", u.cfg.Username, u.cfg.Password)
		case c.SupportsAuth("LOGIN"):
			mech = sasl.NewLoginClient(u.cfg.Username, u.cfg.Password)
		default:
			_ = c.Close()
			return nil, errors.New("upstream offers neither AUTH PLAIN nor AUTH LOGIN")
		}
		if err := c.Auth(mech); err != nil {
			_ = c.Close()
			return nil, fmt.Errorf("upstream auth: %w", err)
		}
	}
	return c, nil
}

func newClient(conn net.Conn, timeout time.Duration) *smtp.Client {
	c := smtp.NewClient(conn)
	c.CommandTimeout = timeout
	return c
}

// stepTimeout bounds each step of Send up to the message itself, because
// someone is waiting for the answer to an HTTP request.
const stepTimeout = 10 * time.Second

// Send delivers one complete message and returns the server's reply. It is
// all or nothing: when one recipient is refused nobody gets the message.
func (u *Client) Send(ctx context.Context, from string, rcpts []string, msg []byte) (string, error) {
	if u.cfg.EnvelopeFrom != "" {
		from = u.cfg.EnvelopeFrom
	}
	quick := &Client{cfg: u.cfg}
	quick.cfg.Timeout = min(u.cfg.Timeout, stepTimeout)
	c, err := quick.Dial(ctx)
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	// The SMTP client does not take a context; closing the connection ends
	// whatever it is waiting for.
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	defer func() { _ = c.Close() }()

	if err := c.Mail(from, nil); err != nil {
		return "", fmt.Errorf("sender: %w", err)
	}
	for _, r := range rcpts {
		if err := c.Rcpt(r, nil); err != nil {
			return "", fmt.Errorf("recipient %s: %w", r, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return "", fmt.Errorf("message: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return "", fmt.Errorf("message: %w", err)
	}
	resp, err := w.CloseWithResponse()
	var refused *smtp.SMTPError
	if errors.As(err, &refused) {
		return "", fmt.Errorf("message: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("no answer after the message was handed over, so it may have been delivered: %w", err)
	}
	_ = c.Quit()
	return resp.StatusText, nil
}

// Probe connects, authenticates and disconnects, reporting how long it took.
func (u *Client) Probe(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	c, err := u.Dial(ctx)
	if err != nil {
		return time.Since(start), err
	}
	_ = c.Quit()
	return time.Since(start), nil
}
