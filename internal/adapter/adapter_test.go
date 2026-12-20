package adapter

import (
	"strings"
	"testing"
)

func TestBuiltinsValid(t *testing.T) {
	ads, err := LoadAll(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]string{}
	for _, a := range ads {
		have[a.ID] = a.Status
		if a.Doc == "" {
			t.Errorf("%s has no doc url", a.ID)
		}
	}
	want := map[string]string{"claude": Stable, "codex": Stable, "cursor": Experimental, "copilot": Stable, "windsurf": Experimental, "devcontainer": Experimental, "continue": Experimental, "cline": Experimental, "roo": Experimental, "zed": Experimental, "junie": Experimental, "kilo": Experimental, "augment": Experimental, "amazonq": Experimental, "kiro": Experimental}
	for id, st := range want {
		if have[id] != st {
			t.Errorf("%s status %q, want %q", id, have[id], st)
		}
	}
}

func TestParseErrors(t *testing.T) {
	ok := "id = \"x\"\nname = \"X\"\nstatus = \"stable\"\n[[target]]\nsource = \"rules\"\n"
	cases := []struct{ name, body, want string }{
		{"missing value", "id =\n", "x.toml:1"},
		{"unterminated string", "id = \"abc\n", "unterminated"},
		{"unsupported table", "[meta]\n", "unsupported table"},
		{"duplicate key", "id = \"a\"\nid = \"b\"\n", "duplicate key"},
		{"bad id", strings.Replace(ok, `"x"`, `"X Y"`, 1) + "path = \"a/{file}\"\n", "id"},
		{"block needs body", ok + "mode = \"block\"\nlayout = \"single\"\npath = \"a.md\"\n", "body"},
		{"max_bytes on each", ok + "path = \"a/{file}\"\nmax_bytes = 5\n", "max_bytes"},
		{"wrong type", ok + "path = 4\n", "must be a string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse("x.toml", []byte(tc.body), "user")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want containing %q", err, tc.want)
			}
		})
	}
}
