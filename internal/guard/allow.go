package guard

import (
	"strings"
)

// AllowMarker in an added line, followed by a reason, keeps that line out of
// the scan. A marker with no reason is ignored, so every bypass says why.
const AllowMarker = "gi:allow"

// EnvAllowMax caps the honoured markers per scan. Past it they are ignored
// and the findings stand, so a copied note cannot be waved through line by line.
const EnvAllowMax = "GITINCOGNITO_GUARD_ALLOW_MAX"

// DefAllowMax is the default for EnvAllowMax.
const DefAllowMax = 20

// Allowed is one honoured marker. The reason is kept, the line text is not.
type Allowed struct {
	Path   string `json:"path"`
	Line   int    `json:"line,omitempty"`
	Reason string `json:"reason"`
}

// StripAllowed removes lines that carry an allow marker with a reason and
// reports them. used is how many markers earlier calls of the same scan
// honoured, so the cap holds across the commits of a range. The input is not
// changed.
func StripAllowed(files []File, used int) ([]File, []Allowed) {
	limit := envInt(EnvAllowMax, DefAllowMax) - used
	var allowed []Allowed
	out := make([]File, 0, len(files))
	for _, f := range files {
		if !strings.Contains(f.Added, AllowMarker) {
			out = append(out, f)
			continue
		}
		lines := strings.Split(strings.TrimSuffix(f.Added, "\n"), "\n")
		var kept strings.Builder
		var nums []int
		for i, l := range lines {
			reason, ok := allowReason(l)
			if ok && len(allowed) < limit {
				a := Allowed{Path: f.Path, Reason: reason}
				if i < len(f.Lines) {
					a.Line = f.Lines[i]
				}
				allowed = append(allowed, a)
				continue
			}
			kept.WriteString(l)
			kept.WriteByte('\n')
			if i < len(f.Lines) {
				nums = append(nums, f.Lines[i])
			}
		}
		out = append(out, File{Path: f.Path, Added: kept.String(), Lines: nums})
	}
	return out, allowed
}

func allowReason(line string) (string, bool) {
	_, after, ok := strings.Cut(line, AllowMarker)
	if !ok {
		return "", false
	}
	r := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(after), "-->"))
	r = strings.TrimSpace(strings.TrimSuffix(r, "*/"))
	if r == "" {
		return "", false
	}
	if len(r) > 120 {
		r = r[:120]
	}
	return r, true
}
