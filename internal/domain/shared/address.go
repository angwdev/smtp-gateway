package shared

import "regexp"

const maxAddress = 254

var addressRe = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]{1,64}@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

// IsAddress reports whether s is one plain address such as user@example.com:
// no display name, no quoting, ASCII only.
func IsAddress(s string) bool { return len(s) <= maxAddress && addressRe.MatchString(s) }
