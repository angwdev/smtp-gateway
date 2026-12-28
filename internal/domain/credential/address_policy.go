package credential

import (
	"strings"

	"github.com/angwdev/smtp-gateway/internal/domain/shared"
)

const maxPatterns = 50

// AddressPolicy lists the addresses a credential may use, as senders or as
// recipients: "*" (any), "user@example.com" (exact), "@example.com" or
// "*@example.com" (a domain) and "@*.example.com" (any subdomain). Empty
// allows everything.
type AddressPolicy []string

// NewAddressPolicy normalises and validates patterns. field names the input
// they came from.
func NewAddressPolicy(field string, patterns []string) (AddressPolicy, error) {
	if len(patterns) > maxPatterns {
		return nil, shared.Invalid(field, "List at most 50 addresses.")
	}
	var out AddressPolicy
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if p != "*" && !strings.Contains(p, "@") {
			return nil, shared.Invalid(field, `"`+p+`" is not an address pattern. Use user@domain, @domain, @*.domain or *.`)
		}
		if len(p) > 255 {
			return nil, shared.Invalid(field, "An address pattern is too long.")
		}
		out = append(out, p)
	}
	return out, nil
}

// Allows reports whether addr matches the policy.
func (p AddressPolicy) Allows(addr string) bool {
	if len(p) == 0 {
		return true
	}
	addr = strings.ToLower(strings.TrimSpace(addr))
	at := strings.LastIndexByte(addr, '@')
	if at <= 0 || at == len(addr)-1 {
		return false
	}
	domain := addr[at+1:]
	for _, pattern := range p {
		pattern = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(pattern)), "*")
		switch {
		case pattern == "": // the pattern was "*"
			return true
		case strings.HasPrefix(pattern, "@*."):
			if strings.HasSuffix(domain, pattern[2:]) {
				return true
			}
		case strings.HasPrefix(pattern, "@"):
			if domain == pattern[1:] {
				return true
			}
		case pattern == addr:
			return true
		}
	}
	return false
}
