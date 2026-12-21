package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/testutil"
)

func checkJSON(t *testing.T, proj string) (int, guard.Report) {
	t.Helper()
	code, out := run(t, proj, "guard", "check", "--json")
	var rep guard.Report
	if err := json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &rep); err != nil {
		t.Fatalf("bad json %q: %v", out, err)
	}
	return code, rep
}

func TestGuardBaselineSuppressesKnownFindingsOnly(t *testing.T) {
	proj, note := guarded(t)
	write(t, proj, "docs/guide.md", note)
	testutil.Git(t, proj, "add", "docs/guide.md")
	code, rep := checkJSON(t, proj)
	if code != 2 || len(rep.Findings) == 0 || rep.Findings[0].ID == "" {
		t.Fatalf("want a blocked finding with an id, got %d %+v", code, rep)
	}
	if code, out := run(t, proj, "guard", "baseline"); code != 0 || !strings.Contains(out, "1 added") {
		t.Fatal(code, out)
	}
	code, rep = checkJSON(t, proj)
	if code != 0 || rep.Suppressed != 1 || !rep.OK {
		t.Fatalf("baselined finding must pass and be counted: %d %+v", code, rep)
	}

	write(t, proj, "docs/other.md", note)
	testutil.Git(t, proj, "add", "docs/other.md")
	if code, rep = checkJSON(t, proj); code != 2 || len(rep.Findings) != 1 || rep.Findings[0].Path != "docs/other.md" {
		t.Fatalf("a new path must still block: %d %+v", code, rep)
	}
	if code, out := run(t, proj, "guard", "baseline", "--clear"); code != 0 {
		t.Fatal(code, out)
	}
	if code, _ = checkJSON(t, proj); code != 2 {
		t.Fatal("clearing the baseline must block again")
	}
}

func TestGuardInlineAllowIsReportedAndLogged(t *testing.T) {
	proj, note := guarded(t)
	var allowed strings.Builder
	for _, l := range strings.Split(strings.TrimSuffix(note, "\n"), "\n") {
		allowed.WriteString(l + " <!-- gi:allow public changelog quote -->\n")
	}

	t.Setenv(guard.EnvAllowMax, "1000")
	write(t, proj, "docs/ok.md", allowed.String())
	testutil.Git(t, proj, "add", "docs/ok.md")
	code, rep := checkJSON(t, proj)
	if code != 0 || len(rep.Allowed) == 0 || rep.Allowed[0].Reason != "public changelog quote" {
		t.Fatalf("marked lines are skipped and reported: %d %+v", code, rep)
	}
	if code, out := run(t, proj, "audit", "log"); code != 0 || !strings.Contains(out, "guard-allow") || !strings.Contains(out, "docs/ok.md:") {
		t.Fatalf("each honoured marker is logged: %d %s", code, out)
	}
}

func baselineJSON(t *testing.T, proj string, args ...string) struct {
	OK      bool                  `json:"ok"`
	Added   int                   `json:"added"`
	Removed int                   `json:"removed"`
	Total   int                   `json:"total"`
	Entries []guard.BaselineEntry `json:"entries"`
} {
	t.Helper()
	code, out := run(t, proj, append([]string{"guard", "baseline", "--json"}, args...)...)
	if code != 0 {
		t.Fatalf("guard baseline %v: exit %d: %s", args, code, out)
	}
	var res struct {
		OK      bool                  `json:"ok"`
		Added   int                   `json:"added"`
		Removed int                   `json:"removed"`
		Total   int                   `json:"total"`
		Entries []guard.BaselineEntry `json:"entries"`
	}
	if err := json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &res); err != nil {
		t.Fatalf("bad json %q: %v", out, err)
	}
	return res
}

func TestGuardBaselinePruneStaged(t *testing.T) {
	proj, note := guarded(t)
	write(t, proj, "docs/a.md", note)
	write(t, proj, "docs/b.md", note)
	testutil.Git(t, proj, "add", "docs/a.md", "docs/b.md")
	if res := baselineJSON(t, proj); !res.OK || res.Added != 2 || res.Total != 2 {
		t.Fatalf("want 2 added: %+v", res)
	}

	testutil.Git(t, proj, "reset", "-q", "HEAD", "docs/a.md")
	write(t, proj, "docs/c.md", note)
	testutil.Git(t, proj, "add", "docs/c.md")
	res := baselineJSON(t, proj, "--prune")
	if !res.OK || res.Added != 0 || res.Removed != 1 || res.Total != 1 {
		t.Fatalf("prune should drop docs/a.md and ignore docs/c.md: %+v", res)
	}
	if list := baselineJSON(t, proj, "--list"); len(list.Entries) != 1 || list.Entries[0].Path != "docs/b.md" {
		t.Fatalf("only docs/b.md should remain: %+v", list)
	}
	if code, out := run(t, proj, "guard", "baseline", "--prune"); code != 0 || !strings.Contains(out, "0 removed, 1 total") {
		t.Fatalf("second prune should remove nothing: %d %s", code, out)
	}

	testutil.Git(t, proj, "add", "docs/a.md")
	if code, rep := checkJSON(t, proj); code != 2 || rep.Suppressed != 1 || len(rep.Findings) != 2 {
		t.Fatalf("pruned entry and unbaselined file must block: %d %+v", code, rep)
	}
}

func TestGuardBaselinePruneRange(t *testing.T) {
	proj, note := guarded(t)
	base := testutil.Git(t, proj, "rev-parse", "HEAD")
	write(t, proj, "docs/a.md", note)
	testutil.Git(t, proj, "add", "docs/a.md")
	commit(t, proj, "docs: add note")
	leak := testutil.Git(t, proj, "rev-parse", "HEAD")

	if res := baselineJSON(t, proj, "--range", base+".."+leak); res.Added != 1 || res.Total != 1 {
		t.Fatalf("want 1 added: %+v", res)
	}
	write(t, proj, "docs/ok.md", prose("public", 20))
	testutil.Git(t, proj, "add", "docs/ok.md")
	commit(t, proj, "docs: clean")

	if res := baselineJSON(t, proj, "--prune", "--range", base+".."+leak); res.Removed != 0 || res.Total != 1 {
		t.Fatalf("matching range must keep entry: %+v", res)
	}
	if res := baselineJSON(t, proj, "--prune", "--range", leak+"..HEAD"); res.Removed != 1 || res.Total != 0 {
		t.Fatalf("clean range must drop entry: %+v", res)
	}
	if code, out := run(t, proj, "guard", "check", "--range", base+".."+leak); code != 2 {
		t.Fatalf("pruned range finding must block again: %d %s", code, out)
	}
}
