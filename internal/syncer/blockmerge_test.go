package syncer

import (
	"strings"
	"testing"
)

func TestTokenizeRoundTrips(t *testing.T) {
	for _, in := range []string{"", "a", "a\n", "# h\ntext\n\n\nmore\n", "```\na\n\nb\n```\n\nx\n", "no newline\n\nend"} {
		if got := strings.Join(tokenize(in), ""); got != in {
			t.Fatalf("round trip %q -> %q", in, got)
		}
	}
}

func TestMergeBlocks(t *testing.T) {
	base := "# T\n\none\n\ntwo\n\nthree\n"
	cases := []struct {
		name, ours, theirs, want string
		conflicts                int
	}{
		{"adjacent paragraphs", "# T\n\nONE\n\ntwo\n\nthree\n", "# T\n\none\n\nTWO\n\nthree\n", "# T\n\nONE\n\nTWO\n\nthree\n", 0},
		{"same change both sides", "# T\n\nONE\n\ntwo\n\nthree\n", "# T\n\nONE\n\ntwo\n\nthree\n", "# T\n\nONE\n\ntwo\n\nthree\n", 0},
		{"one side deletes a block", "# T\n\none\n\nthree\n", "# T\n\none\n\ntwo\n\nTHREE\n", "# T\n\none\n\nTHREE\n", 0},
		{"same block differs", "# T\n\nA\n\ntwo\n\nthree\n", "# T\n\nB\n\ntwo\n\nthree\n", "# T\n\n<<<<<<< local\nA\n=======\nB\n>>>>>>> remote\n\ntwo\n\nthree\n", 1},
	}
	for _, c := range cases {
		got, n := mergeBlocks(base, c.ours, c.theirs)
		if got != c.want || n != c.conflicts {
			t.Errorf("%s: got %d conflicts\n%s\nwant\n%s", c.name, n, got, c.want)
		}
	}
}

func TestMergeBlocksTwoLinesSameBlockConflict(t *testing.T) {
	base := "l1\nl2\nl3\n"
	_, n := mergeBlocks(base, "L1\nl2\nl3\n", "l1\nl2\nL3\n")
	if n != 1 {
		t.Fatalf("edits inside one block must conflict, got %d", n)
	}
}

func TestHasMarkers(t *testing.T) {
	if !hasMarkers("a\n<<<<<<< local\nx\n=======\ny\n>>>>>>> remote\n") || hasMarkers("plain\n") {
		t.Fatal("marker detection")
	}
}
