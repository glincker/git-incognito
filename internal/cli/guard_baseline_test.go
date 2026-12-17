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
