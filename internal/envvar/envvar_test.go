package envvar

import "testing"

func TestGetPrecedence(t *testing.T) {
	cases := []struct {
		name, canon, legacy, want string
	}{
		{"neither", "", "", ""},
		{"canonical only", "new", "", "new"},
		{"legacy only", "", "old", "old"},
		{"both, canonical wins", "new", "old", "new"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("GITINCOGNITO_X_TEST", c.canon)
			t.Setenv("GITINCOGNITOR_X_TEST", c.legacy)
			if got := Get("GITINCOGNITO_X_TEST"); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestLegacy(t *testing.T) {
	if got := Legacy("GITINCOGNITO_MCP_MAX_RESULTS"); got != "GITINCOGNITOR_MCP_MAX_RESULTS" {
		t.Fatal(got)
	}
	if got := Legacy("OTHER"); got != "OTHER" {
		t.Fatal(got)
	}
}
