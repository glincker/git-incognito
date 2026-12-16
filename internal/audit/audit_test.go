package audit

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func seed(t *testing.T, n int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "state", "p.audit.jsonl")
	for i := 0; i < n; i++ {
		_, err := Append(p, Record{Actor: "a", Action: ActionRead, Path: "notes/x" + string(rune('a'+i)) + ".md", Bytes: int64(i)})
		if err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func lines(t *testing.T, p string) []string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

func write(t *testing.T, p string, ls []string) {
	if err := os.WriteFile(p, []byte(strings.Join(ls, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestChainVerifies(t *testing.T) {
	p := seed(t, 5)
	r, err := Verify(p, "")
	if err != nil || !r.OK || r.Records != 5 {
		t.Fatalf("got %+v %v", r, err)
	}
	if r2, _ := Verify(p, r.Head); !r2.OK {
		t.Fatal("matching anchor should pass")
	}
	if r3, _ := Verify(p, strings.Repeat("a", 64)); r3.OK {
		t.Fatal("wrong anchor should fail")
	}
	if r4, _ := Verify(filepath.Join(t.TempDir(), "none"), ""); !r4.OK || r4.Records != 0 {
		t.Fatal("missing log is an empty valid chain")
	}
}

func TestTamperDetected(t *testing.T) {
	cases := map[string]struct {
		mut  func([]string) []string
		line int
	}{
		"edit":    {func(l []string) []string { l[1] = strings.Replace(l[1], `"bytes":1`, `"bytes":9`, 1); return l }, 3},
		"delete":  {func(l []string) []string { return append(l[:1], l[2:]...) }, 2},
		"reorder": {func(l []string) []string { l[1], l[2] = l[2], l[1]; return l }, 2},
		"garbage": {func(l []string) []string { l[3] = "not json"; return l }, 4},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := seed(t, 5)
			write(t, p, c.mut(lines(t, p)))
			r, err := Verify(p, "")
			if err != nil || r.OK || r.Problem == nil {
				t.Fatalf("tamper not detected: %+v %v", r, err)
			}
			if r.Problem.Line != c.line {
				t.Fatalf("first broken line = %d, want %d", r.Problem.Line, c.line)
			}
		})
	}
}

func TestTruncationNeedsAnchor(t *testing.T) {
	p := seed(t, 4)
	r, _ := Verify(p, "")
	write(t, p, lines(t, p)[:3])
	if r2, _ := Verify(p, ""); !r2.OK {
		t.Fatal("a cut at the end is valid without an anchor")
	}
	if r3, _ := Verify(p, r.Head); r3.OK {
		t.Fatal("a cut at the end must fail against the anchor")
	}
}

func TestConcurrentAppends(t *testing.T) {
	p := filepath.Join(t.TempDir(), "p.audit.jsonl")
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Append(p, Record{Actor: "a", Action: ActionWrite, Path: "n.md", Bytes: 1}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	r, err := Verify(p, "")
	if err != nil || !r.OK || r.Records != 40 {
		t.Fatalf("got %+v %v", r, err)
	}
}

func TestNoContentsAndValidation(t *testing.T) {
	p := seed(t, 1)
	b, _ := os.ReadFile(p)
	for _, k := range []string{`"time"`, `"actor"`, `"action"`, `"path"`, `"bytes"`, `"prev"`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("missing %s", k)
		}
	}
	if strings.Count(string(b), `":`) != 6 {
		t.Fatalf("record has extra fields: %s", b)
	}
	bad := []Record{
		{Actor: "a", Action: "peek", Path: "x"},
		{Actor: "", Action: "read", Path: "x"},
		{Actor: "a", Action: "read", Path: "/etc/passwd"},
		{Actor: "a", Action: "read", Path: "../x"},
		{Actor: "a", Action: "read", Path: ""},
	}
	for _, r := range bad {
		if _, err := Append(p, r); err == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestReadFilter(t *testing.T) {
	p := filepath.Join(t.TempDir(), "p.audit.jsonl")
	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	_, _ = Append(p, Record{Time: old, Actor: "a", Action: ActionRead, Path: "x"})
	_, _ = Append(p, Record{Actor: "b", Action: ActionRead, Path: "y"})
	got, _ := Read(p, Filter{Since: time.Now().Add(-24 * time.Hour)})
	if len(got) != 1 || got[0].Actor != "b" {
		t.Fatalf("since: %+v", got)
	}
	got, _ = Read(p, Filter{Actor: "a"})
	if len(got) != 1 || got[0].Path != "x" {
		t.Fatalf("actor: %+v", got)
	}
}
