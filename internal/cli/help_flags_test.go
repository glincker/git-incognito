package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/cli"
)

func runSplit(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli.RunIn(t.TempDir(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionFlagsMatchVersionCommand(t *testing.T) {
	_, want, _ := runSplit(t, "version")
	if !strings.HasPrefix(want, "git-incognito ") {
		t.Fatalf("unexpected version output %q", want)
	}
	for _, f := range []string{"--version", "-v"} {
		code, got, _ := runSplit(t, f)
		if code != 0 || got != want {
			t.Errorf("%s: code %d out %q, want %q", f, code, got, want)
		}
	}
	_, wj, _ := runSplit(t, "version", "--json")
	code, gj, _ := runSplit(t, "--version", "--json")
	if code != 0 || gj != wj || !strings.Contains(wj, `"version"`) {
		t.Errorf("json mismatch: %q vs %q", gj, wj)
	}
}

func TestHelpFlagsMatchHelpCommand(t *testing.T) {
	code, want, _ := runSplit(t, "help")
	if code != 0 || !strings.Contains(want, "usage: git incognito") {
		t.Fatalf("help: code %d out %q", code, want)
	}
	for _, f := range []string{"--help", "-h"} {
		c, got, _ := runSplit(t, f)
		if c != 0 || got != want {
			t.Errorf("%s: code %d out %q", f, c, got)
		}
	}
}

func TestUnknownFlagStillExitsOneWithUsage(t *testing.T) {
	for _, f := range []string{"--bogus", "-x", "nope"} {
		code, out, errs := runSplit(t, f)
		if code != 1 || out != "" || !strings.Contains(errs, "usage: git incognito") {
			t.Errorf("%s: code %d out %q err %q", f, code, out, errs)
		}
	}
}
