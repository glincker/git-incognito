package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func benchEnv(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"GITINCOGNITO_BENCH_NOTES": "10", "GITINCOGNITO_BENCH_CASES": "15",
		"GITINCOGNITO_BENCH_CLEAN": "30", "GITINCOGNITO_BENCH_HARD": "10",
		"GITINCOGNITO_GUARD_CHUNK_AVG": "", "GITINCOGNITO_GUARD_MIN_MATCHES": "", "GITINCOGNITO_GUARD_MIN_PERCENT": "",
		"GITINCOGNITO_BENCH_TOL_RECALL": "", "GITINCOGNITO_BENCH_TOL_FP": "",
	} {
		t.Setenv(k, v)
	}
}

func TestBenchGuardBaselineGate(t *testing.T) {
	benchEnv(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "base.json")
	if code, out := run(t, dir, "bench", "guard", "--seed", "4", "--write-baseline", base); code != 0 {
		t.Fatalf("write baseline: %d %s", code, out)
	}
	if code, out := run(t, dir, "bench", "guard", "--check-baseline", base); code != 0 || !strings.Contains(out, "within tolerance") {
		t.Fatalf("gate should pass on its own baseline: %d %s", code, out)
	}
	b, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	// Claiming perfect recall on every transform makes today's numbers a regression.
	doctored := strings.NewReplacer(`"hits": 0,`, `"hits": 15,`).Replace(string(b))
	doctored = strings.ReplaceAll(doctored, `"hits": 1,`, `"hits": 15,`)
	if err := os.WriteFile(base, []byte(doctored), 0o600); err != nil {
		t.Fatal(err)
	}
	// With normalisation off the guard misses reshaped copies again.
	t.Setenv("GITINCOGNITO_GUARD_NORMALIZE", "0")
	t.Setenv("GITINCOGNITO_GUARD_CHUNK_AVG2", "0")
	if code, out := run(t, dir, "bench", "guard", "--check-baseline", base); code != 2 || !strings.Contains(out, "regression") {
		t.Fatalf("gate should fail with exit 2: %d %s", code, out)
	}
}

func TestBenchGuardJSONAndOut(t *testing.T) {
	benchEnv(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "r.json")
	code, text := run(t, dir, "bench", "guard", "--json", "--out", out)
	if code != 0 || !strings.Contains(text, `"transforms"`) {
		t.Fatalf("json run: %d %s", code, text)
	}
	if b, err := os.ReadFile(out); err != nil || !strings.Contains(string(b), `"latency"`) {
		t.Fatalf("report file: %v", err)
	}
	if code, _ := run(t, dir, "bench"); code != 1 {
		t.Errorf("bench without a subcommand should fail, got %d", code)
	}
}
