package guard

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The child process creates the key and prints it, so the parent can compare
// what several first runs each believe the key is.
func TestMain(m *testing.M) {
	if p := os.Getenv("GUARD_KEY_CHILD"); p != "" {
		k, err := LoadKey(p, false)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Printf("%x\n", k)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestLoadKeyConcurrentFirstRunsAgree(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idx.key")
	var cmds []*exec.Cmd
	var outs []*bytes.Buffer
	for i := 0; i < 6; i++ {
		c := exec.Command(os.Args[0], "-test.run=NONE")
		c.Env = append(os.Environ(), "GUARD_KEY_CHILD="+path)
		var b bytes.Buffer
		c.Stdout = &b
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		cmds, outs = append(cmds, c), append(outs, &b)
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatalf("child %d: %v", i, err)
		}
	}
	disk, err := LoadKey(path, false)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", disk)
	for i, b := range outs {
		if got := strings.TrimSpace(b.String()); got != want {
			t.Fatalf("child %d saw a different key than the one on disk", i)
		}
	}
}

func TestLoadKeyReplacesDamagedKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idx.key")
	os.WriteFile(path, []byte("abc"), 0o600)
	k, err := LoadKey(path, false)
	if err != nil || len(k) != 32 {
		t.Fatalf("%v %d", err, len(k))
	}
	again, _ := LoadKey(path, false)
	if !bytes.Equal(k, again) {
		t.Fatal("key changed on second load")
	}
}
