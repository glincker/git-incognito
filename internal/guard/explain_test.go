package guard_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
)

func TestParseDiffRecordsSourceLines(t *testing.T) {
	const header = "diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n"
	for _, tt := range []struct {
		name  string
		hunks string
		added string
		lines []int
	}{
		{
			"multiple additions",
			"@@ -3,0 +4,2 @@\n+one\n+two\n@@ -9 +12 @@\n-old\n+three\n",
			"one\ntwo\nthree\n", []int{4, 5, 12},
		},
		{
			"missing final newline",
			"@@ -1 +1 @@\n-old\n\\ No newline at end of file\n+new\n\\ No newline at end of file\n",
			"new\n", []int{1},
		},
		{
			"deletion between hunks",
			"@@ -1 +1,2 @@\n-old\n+one\n+two\n@@ -4 +4,0 @@\n-removed\n@@ -7 +7 @@\n-old\n+three\n",
			"one\ntwo\nthree\n", []int{1, 2, 7},
		},
		{
			"omitted hunk lengths",
			"@@ -3 +4 @@\n-old\n+new\n",
			"new\n", []int{4},
		},
		{
			"leading plus signs in added text",
			"@@ -0,0 +1,2 @@\n+++ b/other.md\n++++ literal\n",
			"++ b/other.md\n+++ literal\n", []int{1, 2},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			diff := header + tt.hunks
			want := []guard.File{{Path: "x.md", Added: tt.added, Lines: tt.lines}}
			if got := guard.ParseDiff(diff); !reflect.DeepEqual(got, want) {
				t.Errorf("ParseDiff got %+v, want %+v", got, want)
			}
			got, err := guard.ParseDiffStream(strings.NewReader(diff), int64(len(diff)))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ParseDiffStream got %+v, want %+v", got, want)
			}
		})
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
