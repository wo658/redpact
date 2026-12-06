package agent

import (
	"fmt"
	"unicode"
)

// MaxTokenLen bounds a stored setup token; real ones are far shorter.
const MaxTokenLen = 4096

// CheckToken checks only the shape of a setup token from `claude
// setup-token`: Redpact never calls an API to try it (decision 0011). The
// error never repeats the token.
func CheckToken(token string) error {
	if token == "" {
		return fmt.Errorf("%w: the token is empty", ErrInvalid)
	}
	if len(token) > MaxTokenLen {
		return fmt.Errorf("%w: the token is longer than %d bytes", ErrInvalid, MaxTokenLen)
	}
	for _, c := range token {
		if unicode.IsSpace(c) || unicode.IsControl(c) {
			return fmt.Errorf("%w: the token has spaces, line breaks or control characters; paste only the token", ErrInvalid)
		}
	}
	return nil
}
