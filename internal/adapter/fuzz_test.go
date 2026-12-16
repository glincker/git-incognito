package adapter

import "testing"

// FuzzParse feeds arbitrary adapter definitions to Parse. It may return an
// error, never panic.
func FuzzParse(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("name = \"x\"\n[[file]]\nsource = \"a.md\"\ntarget = \".x/a.md\"\n"))
	f.Add([]byte("name = \n[[[\n"))
	f.Add([]byte("name = \"a\"\nname = \"b\"\n"))
	f.Add([]byte("\x00\xff = '''\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse("fuzz.toml", data, "fuzz")
	})
}
