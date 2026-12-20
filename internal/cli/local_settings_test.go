package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/testutil"
)

const localSettings = ".claude/settings.local.json"

func TestLinkHidesLocalSettings(t *testing.T) {
	_, _, proj := linked(t)
	if !project.Excluded(proj, "/"+localSettings) {
		t.Fatal("link must add an anchored exclude line")
	}
	write(t, proj, localSettings, "{}\n")
	if st := testutil.Git(t, proj, "status", "--porcelain"); strings.Contains(st, "settings.local") {
		t.Fatalf("file must be hidden: %q", st)
	}
}

func TestGuardBlocksLocalSettingsAndBaselineAccepts(t *testing.T) {
	_, _, proj := linked(t)
	write(t, proj, localSettings, "{\"permissions\":{\"allow\":[]}}\n")
	testutil.Git(t, proj, "add", "-f", localSettings)
	code, rep := checkJSON(t, proj)
	if code != 2 || len(rep.Findings) != 1 || rep.Findings[0].Kind != guard.KindLocalSettings {
		t.Fatalf("want a blocked local-settings finding, got %d %+v", code, rep)
	}
	if code, out := run(t, proj, "guard", "baseline"); code != 0 {
		t.Fatal(code, out)
	}
	if code, rep = checkJSON(t, proj); code != 0 || rep.Suppressed != 1 {
		t.Fatalf("baseline must accept it: %d %+v", code, rep)
	}
}

func TestDoctorWarnsOnTrackedLocalSettingsWithoutTouchingIt(t *testing.T) {
	_, _, proj := linked(t)
	if code, out := run(t, proj, "doctor", "--json"); code != 0 || !strings.Contains(out, `"local-settings-tracked","level":"ok"`) {
		t.Fatalf("clean repo must be ok: %d %s", code, out)
	}
	write(t, proj, localSettings, "{\"a\":1}\n")
	testutil.Git(t, proj, "add", "-f", localSettings)
	commit(t, proj, "chore: oops", "--no-verify")
	code, out := run(t, proj, "doctor", "--json")
	if code != 0 || !strings.Contains(out, "git rm --cached -- '"+localSettings+"'") || !strings.Contains(out, "rotate") {
		t.Fatalf("want the untrack command and rotate advice: %d %s", code, out)
	}
	b, _ := os.ReadFile(filepath.Join(proj, localSettings))
	if string(b) != "{\"a\":1}\n" || testutil.Git(t, proj, "ls-files", localSettings) == "" {
		t.Fatal("doctor must not change or untrack the file")
	}

	testutil.Git(t, proj, "rm", "-q", "--cached", localSettings)
	commit(t, proj, "chore: untrack", "--no-verify")
	if _, out = run(t, proj, "doctor", "--json"); !strings.Contains(out, "in history") {
		t.Fatalf("history must still warn: %s", out)
	}
}
