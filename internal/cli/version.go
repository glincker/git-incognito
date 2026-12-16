package cli

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// Set at release time with -ldflags "-X github.com/glincker/git-incognito/internal/cli.version=v1.2.3" (same for commit and date).
var (
	version = "dev"
	commit  = ""
	date    = ""
)

func init() { commands["version"] = cmdVersion }

type versionInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	GoVersion string `json:"go_version"`
}

// currentVersion fills gaps left by a plain `go build` or `go install` from the embedded build info.
func currentVersion() versionInfo {
	v := versionInfo{Version: version, Commit: commit, Date: date, GoVersion: runtime.Version()}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return v
	}
	if v.Version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		v.Version = bi.Main.Version
	}
	for _, s := range bi.Settings {
		switch {
		case s.Key == "vcs.revision" && v.Commit == "":
			v.Commit = s.Value
		case s.Key == "vcs.time" && v.Date == "":
			v.Date = s.Value
		}
	}
	return v
}

func cmdVersion(c *Ctx, _ []string) error {
	v := currentVersion()
	cm, d := v.Commit, v.Date
	if cm == "" {
		cm = "unknown"
	}
	if len(cm) > 12 {
		cm = cm[:12]
	}
	if d == "" {
		d = "unknown"
	}
	c.Emit(v, fmt.Sprintf("git-incognito %s (commit %s, built %s, %s)", v.Version, cm, d, v.GoVersion))
	return nil
}
