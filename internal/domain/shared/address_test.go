package shared

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsAddress(t *testing.T) {
	for _, ok := range []string{"agent@example.com", "a.b+c@mail.example.com", "x@a-b.co"} {
		assert.True(t, IsAddress(ok), ok)
	}
	for _, bad := range []string{"", "example.com", "@example.com", "*@example.com ", "a@localhost", "Ana <a@example.com>", "a@b.co, c@d.co",
		"a@b.co\r\nBcc: x@y.z", "a@b@c.co", "\"a b\"@example.com", "ana@ex\u00e4mple.com", strings.Repeat("a", 65) + "@example.com",
		"a@" + strings.Repeat("a.", 130) + "com"} {
		assert.False(t, IsAddress(bad), bad)
	}
}
