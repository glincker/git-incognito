package guard

import (
	"regexp"
	"strings"
)

// Finding kinds that need no fingerprint index, so a CI runner can use them.
const (
	KindSecret = "secret"
	KindCanary = "canary-marker"
)

// canaryMarkerRe is the shape `canary plant` writes. Without the local token
// registry a runner cannot tell whose marker it is, only that one is present.
var canaryMarkerRe = regexp.MustCompile(`<!-- build: [0-9a-f]{24} -->`)

// DetectAdded looks for secret formats and canary markers in added lines. It
// never needs the note index. Findings name the detector and never carry the
// matched value.
func DetectAdded(files []File, ref string, st ScanSettings) []Finding {
	var out []Finding
	for _, f := range files {
		for _, line := range strings.Split(f.Added, "\n") {
			for _, h := range detectLine(line, st) {
				out = append(out, Finding{Kind: KindSecret, Path: f.Path, Ref: ref, Detail: "added line looks like a secret (" + h.detector + ")"})
			}
			if canaryMarkerRe.MatchString(line) {
				out = append(out, Finding{Kind: KindCanary, Path: f.Path, Ref: ref, Detail: "added line carries a canary marker from a private note"})
			}
		}
	}
	return out
}

// DetectText is DetectAdded for one text, such as a commit message.
func DetectText(text, path, ref string, st ScanSettings) []Finding {
	return DetectAdded([]File{{Path: path, Added: text}}, ref, st)
}
