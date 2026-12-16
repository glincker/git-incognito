// Package envvar resolves environment variables with the legacy prefix as a fallback.
package envvar

import (
	"os"
	"strings"
)

const (
	Prefix       = "GITINCOGNITO_"
	LegacyPrefix = "GITINCOGNITOR_"
)

// Legacy maps a canonical name to its old spelling.
func Legacy(name string) string {
	if rest, ok := strings.CutPrefix(name, Prefix); ok {
		return LegacyPrefix + rest
	}
	return name
}

// Get returns the canonical variable, or the legacy one when the canonical is empty.
func Get(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return os.Getenv(Legacy(name))
}
