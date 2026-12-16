package visca

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// ParseHex decodes a VISCA message written as hex, e.g. "81 01 04 00 02 FF".
// Spaces, colons and 0x prefixes are ignored.
func ParseHex(s string) ([]byte, error) {
	s = strings.NewReplacer(" ", "", ":", "", "0x", "", "0X", "").Replace(s)
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid hex: %w", err)
	}
	return b, nil
}
