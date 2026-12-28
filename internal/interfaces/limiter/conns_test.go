package limiter

import (
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refused reports whether the server closed c instead of keeping it open.
func refused(t *testing.T, c net.Conn) bool {
	t.Helper()
	require.NoError(t, c.SetReadDeadline(time.Now().Add(200*time.Millisecond)))
	_, err := c.Read(make([]byte, 1))
	require.Error(t, err)
	return !errors.Is(err, os.ErrDeadlineExceeded)
}

func TestLimitConns(t *testing.T) {
	for name, limits := range map[string][2]int{"per address": {2, 10}, "in total": {10, 2}} {
		t.Run(name, func(t *testing.T) {
			base, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
			require.NoError(t, err)
			ln := LimitConns(base, limits[0], limits[1])
			t.Cleanup(func() { _ = ln.Close() })
			accepted := make(chan net.Conn, 10)
			go func() {
				for {
					c, err := ln.Accept()
					if err != nil {
						return
					}
					accepted <- c
				}
			}()
			dial := func() net.Conn {
				c, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", base.Addr().String())
				require.NoError(t, err)
				t.Cleanup(func() { _ = c.Close() })
				return c
			}

			assert.False(t, refused(t, dial()))
			assert.False(t, refused(t, dial()))
			assert.True(t, refused(t, dial()), "one more than the limit")

			first := <-accepted
			require.NoError(t, first.Close())
			_ = first.Close() // a second Close must not free a second place
			assert.False(t, refused(t, dial()), "a closed connection makes room")
			assert.True(t, refused(t, dial()))
		})
	}
}
