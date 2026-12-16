// Package mcp implements a small Model Context Protocol server over stdio
// that exposes one project's private notes to AI agents.
package mcp

import (
	"fmt"
	"strconv"

	"github.com/glincker/git-incognito/internal/envvar"
)

// Mode selects which tools are offered. Read-only is the default.
type Mode string

const (
	ModeReadOnly Mode = "read-only"
	ModeStandard Mode = "standard"
)

func ParseMode(s string) (Mode, error) {
	switch Mode(s) {
	case ModeReadOnly, ModeStandard:
		return Mode(s), nil
	}
	return "", fmt.Errorf("unknown mode %q, use read-only or standard", s)
}

// Env var names for every tunable. Defaults live in defaultLimits.
const (
	EnvMaxReadBytes     = "GITINCOGNITO_MCP_MAX_READ_BYTES"
	EnvMaxWriteBytes    = "GITINCOGNITO_MCP_MAX_WRITE_BYTES"
	EnvMaxListEntries   = "GITINCOGNITO_MCP_MAX_LIST_ENTRIES"
	EnvMaxResults       = "GITINCOGNITO_MCP_MAX_RESULTS"
	EnvMaxMatchesPer    = "GITINCOGNITO_MCP_MAX_MATCHES_PER_FILE"
	EnvMaxScanFiles     = "GITINCOGNITO_MCP_MAX_SCAN_FILES"
	EnvMaxMessageBytes  = "GITINCOGNITO_MCP_MAX_MESSAGE_BYTES"
	EnvSnippetBytes     = "GITINCOGNITO_MCP_SNIPPET_BYTES"
	EnvMaxQueryBytes    = "GITINCOGNITO_MCP_MAX_QUERY_BYTES"
	EnvMaxPathBytes     = "GITINCOGNITO_MCP_MAX_PATH_BYTES"
	defaultMaxRead      = 262144
	defaultMaxWrite     = 262144
	defaultMaxList      = 500
	defaultMaxResults   = 20
	defaultMaxMatches   = 5
	defaultMaxScan      = 5000
	defaultMaxMessage   = 1048576
	defaultSnippetBytes = 200
	defaultMaxQuery     = 256
	defaultMaxPath      = 512
)

// Limits bound every read, write, listing and search.
type Limits struct {
	MaxReadBytes    int
	MaxWriteBytes   int
	MaxListEntries  int
	MaxResults      int
	MaxMatchesPer   int
	MaxScanFiles    int
	MaxMessageBytes int
	SnippetBytes    int
	MaxQueryBytes   int
	MaxPathBytes    int
}

// LimitsFromEnv reads limits through get, ignoring unset or invalid values.
func LimitsFromEnv(get func(string) string) Limits {
	if get == nil {
		get = envvar.Get
	}
	n := func(name string, def int) int {
		if v, err := strconv.Atoi(get(name)); err == nil && v > 0 {
			return v
		}
		return def
	}
	return Limits{
		MaxReadBytes:    n(EnvMaxReadBytes, defaultMaxRead),
		MaxWriteBytes:   n(EnvMaxWriteBytes, defaultMaxWrite),
		MaxListEntries:  n(EnvMaxListEntries, defaultMaxList),
		MaxResults:      n(EnvMaxResults, defaultMaxResults),
		MaxMatchesPer:   n(EnvMaxMatchesPer, defaultMaxMatches),
		MaxScanFiles:    n(EnvMaxScanFiles, defaultMaxScan),
		MaxMessageBytes: n(EnvMaxMessageBytes, defaultMaxMessage),
		SnippetBytes:    n(EnvSnippetBytes, defaultSnippetBytes),
		MaxQueryBytes:   n(EnvMaxQueryBytes, defaultMaxQuery),
		MaxPathBytes:    n(EnvMaxPathBytes, defaultMaxPath),
	}
}
