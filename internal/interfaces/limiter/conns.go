package limiter

import (
	"log/slog"
	"net"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// connListener closes connections above a limit as soon as they arrive.
// Each open connection costs memory before anyone has signed in, so without
// a limit a single client can exhaust it by opening idle ones.
type connListener struct {
	net.Listener
	perIP, total int

	mu   sync.Mutex
	open map[string]int
	n    int
	warn rate.Sometimes
}

// LimitConns wraps ln so that it holds at most total connections, and at most
// perIP from one address.
func LimitConns(ln net.Listener, perIP, total int) net.Listener {
	return &connListener{Listener: ln, perIP: perIP, total: total, open: map[string]int{}, warn: rate.Sometimes{Interval: time.Minute}}
}

// Accept implements net.Listener.
func (l *connListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		ip := c.RemoteAddr().String()
		if host, _, err := net.SplitHostPort(ip); err == nil {
			ip = host
		}
		if l.take(ip) {
			return &limitedConn{Conn: c, release: sync.OnceFunc(func() { l.give(ip) })}, nil
		}
		_ = c.Close()
		l.warn.Do(func() { slog.Warn("connection refused: too many open", "ip", ip, "listener", l.Addr().String()) })
	}
}

func (l *connListener) take(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.n >= l.total || l.open[ip] >= l.perIP {
		return false
	}
	l.n++
	l.open[ip]++
	return true
}

func (l *connListener) give(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.n--
	l.open[ip]--
	if l.open[ip] == 0 {
		delete(l.open, ip)
	}
}

type limitedConn struct {
	net.Conn
	release func()
}

// Close implements net.Conn.
func (c *limitedConn) Close() error {
	defer c.release()
	return c.Conn.Close()
}
