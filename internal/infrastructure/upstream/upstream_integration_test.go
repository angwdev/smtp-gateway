//go:build integration

package upstream_test

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/angwdev/smtp-gateway/internal/config"
	"github.com/angwdev/smtp-gateway/internal/infrastructure/tlsutil"
	"github.com/angwdev/smtp-gateway/internal/infrastructure/upstream"
)

const (
	testUser = "gateway"
	testPass = "upstream-secret"
)

// ---- fake upstream, auth mechanisms configurable per test -----------------

type fakeBackend struct{ mechs []string }

func (b *fakeBackend) NewSession(*gosmtp.Conn) (gosmtp.Session, error) {
	return &fakeSession{mechs: b.mechs}, nil
}

type fakeSession struct{ mechs []string }

func (s *fakeSession) AuthMechanisms() []string { return s.mechs }

func (s *fakeSession) Auth(mech string) (sasl.Server, error) {
	switch mech {
	case sasl.Plain:
		return sasl.NewPlainServer(func(_, u, p string) error {
			if u != testUser || p != testPass {
				return gosmtp.ErrAuthFailed
			}
			return nil
		}), nil
	case sasl.Login:
		return &fakeLoginServer{}, nil
	default:
		return nil, gosmtp.ErrAuthUnsupported
	}
}

func (s *fakeSession) Mail(string, *gosmtp.MailOptions) error { return nil }
func (s *fakeSession) Rcpt(string, *gosmtp.RcptOptions) error { return nil }
func (s *fakeSession) Data(io.Reader) error                   { return nil }
func (s *fakeSession) Reset()                                 {}
func (s *fakeSession) Logout() error                          { return nil }

// fakeLoginServer is a minimal server side of SASL LOGIN: go-sasl ships only
// the client half (the mechanism is obsolete), so the fake upstream needs
// its own, matching the client's initial-response username then a
// challenge-response password (emersion/go-sasl login.go).
type fakeLoginServer struct {
	gotUser string
	step    int
}

func (l *fakeLoginServer) Next(response []byte) (challenge []byte, done bool, err error) {
	switch l.step {
	case 0:
		l.gotUser = string(response)
		l.step++
		return []byte("Password:"), false, nil
	case 1:
		l.step++
		if l.gotUser != testUser || string(response) != testPass {
			return nil, false, gosmtp.ErrAuthFailed
		}
		return nil, true, nil
	default:
		return nil, false, gosmtp.ErrAuthFailed
	}
}

// startFakeServer listens in plain TCP; tlsConfig, when set, only turns on
// the STARTTLS capability (section 2.5: the plain listener handles both
// "none" and "starttls" dials).
func startFakeServer(t *testing.T, mechs []string, tlsConfig *tls.Config) (host string, port int) {
	t.Helper()
	srv := gosmtp.NewServer(&fakeBackend{mechs: mechs})
	srv.Domain = "upstream.test"
	srv.AllowInsecureAuth = true
	srv.TLSConfig = tlsConfig
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go srv.Serve(ln) //nolint:errcheck // test server, Close() below ends Serve
	t.Cleanup(func() { _ = srv.Close() })
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port
}

// startFakeTLSServer listens with an immediate TLS handshake, like a real
// SMTPS port.
func startFakeTLSServer(t *testing.T, mechs []string, tlsConfig *tls.Config) (host string, port int) {
	t.Helper()
	srv := gosmtp.NewServer(&fakeBackend{mechs: mechs})
	srv.Domain = "upstream.test"
	srv.AllowInsecureAuth = true
	srv.TLSConfig = tlsConfig
	ln, err := tls.Listen("tcp", "127.0.0.1:0", tlsConfig)
	require.NoError(t, err)
	go srv.Serve(ln) //nolint:errcheck // test server, Close() below ends Serve
	t.Cleanup(func() { _ = srv.Close() })
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port
}

func selfSignedConfig(t *testing.T) *tls.Config {
	t.Helper()
	loader, err := tlsutil.NewSelfSigned(t.TempDir(), "upstream.test")
	require.NoError(t, err)
	return loader.Config()
}

func cfgFor(host string, port int, mode string) config.Upstream {
	return config.Upstream{
		Host: host, Port: port, TLSMode: mode, TLSSkipVerify: true,
		Username: testUser, Password: testPass, HeloName: "gateway.test", Timeout: 5 * time.Second,
	}
}

// ---- tests ------------------------------------------------------------

func TestConfigReturnsWhatItWasBuiltWith(t *testing.T) {
	cfg := cfgFor("127.0.0.1", 25, "none")
	assert.Equal(t, cfg, upstream.New(cfg).Config())
}

func TestDialPlainAuth(t *testing.T) {
	host, port := startFakeServer(t, []string{sasl.Plain}, nil)
	c, err := upstream.New(cfgFor(host, port, "none")).Dial(context.Background())
	require.NoError(t, err)
	_ = c.Close() //nolint:errcheck // test cleanup
}

func TestDialLoginAuth(t *testing.T) {
	host, port := startFakeServer(t, []string{sasl.Login}, nil)
	c, err := upstream.New(cfgFor(host, port, "none")).Dial(context.Background())
	require.NoError(t, err)
	_ = c.Close() //nolint:errcheck // test cleanup
}

func TestDialAuthFailure(t *testing.T) {
	host, port := startFakeServer(t, []string{sasl.Plain}, nil)
	cfg := cfgFor(host, port, "none")
	cfg.Password = "wrong"
	_, err := upstream.New(cfg).Dial(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "upstream auth")
}

func TestDialNoSupportedMechanism(t *testing.T) {
	host, port := startFakeServer(t, nil, nil)
	_, err := upstream.New(cfgFor(host, port, "none")).Dial(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "neither AUTH PLAIN nor AUTH LOGIN")
}

func TestDialWithoutUsernameSkipsAuth(t *testing.T) {
	host, port := startFakeServer(t, nil, nil)
	cfg := cfgFor(host, port, "none")
	cfg.Username = ""
	c, err := upstream.New(cfg).Dial(context.Background())
	require.NoError(t, err)
	_ = c.Close() //nolint:errcheck // test cleanup
}

func TestDialConnectionRefused(t *testing.T) {
	_, err := upstream.New(cfgFor("127.0.0.1", 1, "none")).Dial(context.Background())
	require.Error(t, err)
}

func TestDialHelloFailureClosesTheClient(t *testing.T) {
	// validateLine rejects a CRLF in the local name before any network
	// round trip, so err and a non-nil client both come out of the
	// default case, exercising the "if c != nil" cleanup branch.
	host, port := startFakeServer(t, []string{sasl.Plain}, nil)
	cfg := cfgFor(host, port, "none")
	cfg.HeloName = "bad\r\nname"
	_, err := upstream.New(cfg).Dial(context.Background())
	require.Error(t, err)
}

func TestDialStartTLSSuccess(t *testing.T) {
	host, port := startFakeServer(t, []string{sasl.Plain}, selfSignedConfig(t))
	c, err := upstream.New(cfgFor(host, port, "starttls")).Dial(context.Background())
	require.NoError(t, err)
	_ = c.Close() //nolint:errcheck // test cleanup
}

func TestDialStartTLSUnsupportedByServer(t *testing.T) {
	// No TLSConfig on the fake server: it never advertises STARTTLS, so
	// NewClientStartTLS fails without a client (the "c == nil" cleanup path).
	host, port := startFakeServer(t, []string{sasl.Plain}, nil)
	_, err := upstream.New(cfgFor(host, port, "starttls")).Dial(context.Background())
	require.Error(t, err)
}

func TestDialTLSSuccess(t *testing.T) {
	tlsConfig := selfSignedConfig(t)
	host, port := startFakeTLSServer(t, []string{sasl.Plain}, tlsConfig)
	c, err := upstream.New(cfgFor(host, port, "tls")).Dial(context.Background())
	require.NoError(t, err)
	_ = c.Close() //nolint:errcheck // test cleanup
}

func TestDialTLSHandshakeFailure(t *testing.T) {
	// A plain-text server answering a "tls" mode dial fails the handshake.
	host, port := startFakeServer(t, []string{sasl.Plain}, nil)
	_, err := upstream.New(cfgFor(host, port, "tls")).Dial(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tls handshake")
}

func TestProbeSucceeds(t *testing.T) {
	host, port := startFakeServer(t, []string{sasl.Plain}, nil)
	d, err := upstream.New(cfgFor(host, port, "none")).Probe(context.Background())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, d, time.Duration(0))
}

func TestProbeFails(t *testing.T) {
	_, err := upstream.New(cfgFor("127.0.0.1", 1, "none")).Probe(context.Background())
	require.Error(t, err)
}

// scriptedServer answers DATA as told and remembers the envelope.
type scriptedServer struct {
	fakeSession
	data func() error
	from string
	rcpt int
}

func (s *scriptedServer) NewSession(*gosmtp.Conn) (gosmtp.Session, error) { return s, nil }
func (s *scriptedServer) Mail(from string, _ *gosmtp.MailOptions) error {
	if from == "bad@example.com" {
		return &gosmtp.SMTPError{Code: 553, EnhancedCode: gosmtp.EnhancedCode{5, 7, 1}, Message: "Sender address rejected"}
	}
	s.from = from
	return nil
}

func (s *scriptedServer) Rcpt(to string, _ *gosmtp.RcptOptions) error {
	if to == "nobody@example.com" {
		return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 1, 1}, Message: "No such user"}
	}
	s.rcpt++
	return nil
}

func (s *scriptedServer) Data(r io.Reader) error {
	_, _ = io.Copy(io.Discard, r)
	return s.data()
}

func TestSend(t *testing.T) {
	server := &scriptedServer{data: func() error { return nil }}
	srv := gosmtp.NewServer(server)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go srv.Serve(ln) //nolint:errcheck // ends with Close below
	t.Cleanup(func() { _ = srv.Close() })
	cfg := config.Upstream{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, TLSMode: "none", HeloName: "gw.test", Timeout: 5 * time.Second}
	ctx, msg := context.Background(), []byte("Subject: hi\r\n\r\nhello\r\n")
	two := []string{"a@example.com", "b@example.com"}

	reply, err := upstream.New(cfg).Send(ctx, "agent@example.com", two, msg)
	require.NoError(t, err)
	assert.NotEmpty(t, reply)
	assert.Equal(t, "agent@example.com", server.from)
	assert.Equal(t, 2, server.rcpt)

	_, err = upstream.New(cfg).Send(ctx, "bad@example.com", two, msg)
	require.ErrorContains(t, err, "Sender address rejected")
	_, err = upstream.New(cfg).Send(ctx, "agent@example.com", []string{"a@example.com", "nobody@example.com"}, msg)
	require.ErrorContains(t, err, "nobody@example.com")

	fixed := cfg
	fixed.EnvelopeFrom = "bounce@example.com"
	_, err = upstream.New(fixed).Send(ctx, "agent@example.com", two, msg)
	require.NoError(t, err)
	assert.Equal(t, "bounce@example.com", server.from)

	server.data = func() error {
		return &gosmtp.SMTPError{Code: 554, EnhancedCode: gosmtp.EnhancedCode{5, 7, 1}, Message: "Looks like spam"}
	}
	_, err = upstream.New(cfg).Send(ctx, "agent@example.com", two, msg)
	require.ErrorContains(t, err, "Looks like spam")
	assert.NotContains(t, err.Error(), "may have been delivered")

	// The server takes the message and goes quiet: the caller must learn that
	// a second try could send it twice.
	quiet := make(chan struct{})
	t.Cleanup(func() { close(quiet) })
	server.data = func() error { <-quiet; return nil }
	short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	_, err = upstream.New(cfg).Send(short, "agent@example.com", two, msg)
	require.ErrorContains(t, err, "may have been delivered")

	gone := cfg
	gone.Port = 1
	_, err = upstream.New(gone).Send(ctx, "agent@example.com", two, msg)
	require.ErrorContains(t, err, "connect")
}
