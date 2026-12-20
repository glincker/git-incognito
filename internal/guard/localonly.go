package guard

import "strings"

// KindLocalSettings marks a per-machine agent file in a commit.
const KindLocalSettings = "local-settings-path"

// LocalOnlyFiles are agent files the tool vendor documents as per-machine and
// not for version control. They often hold approved commands with secrets.
var LocalOnlyFiles = []string{".claude/settings.local.json", "CLAUDE.local.md"}

// IsLocalOnly reports whether p is a local-only file at any depth, so a
// monorepo package folder is covered too.
func IsLocalOnly(p string) bool {
	p = strings.ReplaceAll(p, "\\", "/")
	for _, f := range LocalOnlyFiles {
		if p == f || strings.HasSuffix(p, "/"+f) {
			return true
		}
	}
	return false
}
