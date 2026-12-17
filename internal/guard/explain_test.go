package guard_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
)

func TestParseDiffRecordsSourceLines(t *testing.T) {
	diff := "diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n@@ -3,0 +4,2 @@\n+one\n+two\n@@ -9 +12 @@\n-old\n+three\n"
	files := guard.ParseDiff(diff)
	if len(files) != 1 {
		t.Fatalf("want one file, got %d", len(files))
	}
	got := files[0].Lines
	if len(got) != 3 || got[0] != 4 || got[1] != 5 || got[2] != 12 {
		t.Fatalf("lines %v", got)
	}
}

func TestFingerprintFindingNamesTheCopiedLines(t *testing.T) {
	dir := t.TempDir()
	secret := prose("private", 30)
	if err := os.WriteFile(filepath.Join(dir, "plan.md"), []byte(secret), 0o644); err != nil {
		t.Fatal(err)
	}
	ix := guard.Build(dir, guard.ParamsFromEnv())
	sc := &guard.Scanner{Idx: ix, Th: guard.Thresholds{MinMatches: 1, MinPercent: 1}, Locate: true}

	var added strings.Builder
	var nums []int
	for i := 1; i <= 10; i++ {
		added.WriteString("harmless public line number " + strings.Repeat("x", i) + "\n")
		nums = append(nums, i)
	}
	for i, l := range strings.Split(strings.TrimSuffix(secret, "\n"), "\n") {
		added.WriteString(l + "\n")
		nums = append(nums, 11+i)
	}
	got := sc.Added([]guard.File{{Path: "docs/a.md", Added: added.String(), Lines: nums}}, "")
	if len(got) != 1 || len(got[0].Lines) == 0 {
		t.Fatalf("want one finding with ranges, got %+v", got)
	}
	r := got[0].Lines[0]
	if r.Start < 8 || r.Start > 20 || r.End < 30 || r.End > 40 {
		t.Fatalf("range %+v should sit inside the copied block 11-40", r)
	}
	for _, f := range got {
		if strings.Contains(f.Detail, "private step") {
			t.Fatal("a finding must not repeat note text")
		}
	}
}

func TestExplainSkipsFilesOverTheCap(t *testing.T) {
	t.Setenv(guard.EnvExplainMaxLines, "5")
	dir := t.TempDir()
	secret := prose("private", 30)
	_ = os.WriteFile(filepath.Join(dir, "plan.md"), []byte(secret), 0o644)
	ix := guard.Build(dir, guard.ParamsFromEnv())
	sc := &guard.Scanner{Idx: ix, Th: guard.Thresholds{MinMatches: 1, MinPercent: 1}, Locate: true}
	n := strings.Count(secret, "\n")
	nums := make([]int, n)
	for i := range nums {
		nums[i] = i + 1
	}
	got := sc.Added([]guard.File{{Path: "a.md", Added: secret, Lines: nums}}, "")
	if len(got) != 1 || len(got[0].Lines) != 0 {
		t.Fatalf("over the cap the finding stays, without ranges: %+v", got)
	}
}
