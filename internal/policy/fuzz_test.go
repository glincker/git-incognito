package policy

import "testing"

// FuzzParseTOML feeds arbitrary bytes to the policy parser. It must return
// values or issues, never panic.
func FuzzParseTOML(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("[guard]\nmin_matches = 3\nblock = [\"plans/**\", \"*.secret\"]\n"))
	f.Add([]byte("a = \"unterminated\n"))
	f.Add([]byte("[[x]]\nk = 1.5\nk = true\n"))
	f.Add([]byte("\xff\xfe\x00 = [ [ [ \"\\u12\" ]\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		parseTOML(data)
	})
}
