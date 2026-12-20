package adapter

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func propsOf(t *testing.T, m obj) map[string]obj {
	t.Helper()
	out := map[string]obj{}
	for k, v := range m["properties"].(obj) {
		out[k] = v.(obj)
	}
	return out
}

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func enumOf(p obj) []string {
	var out []string
	for _, v := range p["enum"].([]any) {
		out = append(out, v.(string))
	}
	sort.Strings(out)
	return out
}

func sorted(l []string) []string {
	c := append([]string(nil), l...)
	sort.Strings(c)
	return c
}

const validHead = "id = \"x\"\nname = \"X\"\nstatus = \"stable\"\n"

func parses(body string) error {
	_, err := Parse("x.toml", []byte(body), "user")
	return err
}

func TestSchemaKeysMatchValidator(t *testing.T) {
	s := Schema()
	top := propsOf(t, s)
	delete(top, "target")
	if got, want := keysOf(top), keysOf(topKeys); !reflect.DeepEqual(got, want) {
		t.Fatalf("top keys: schema %v, validator %v", got, want)
	}
	tgSchema := propsOf(t, propsOf(t, s)["target"]["items"].(obj))
	if got, want := keysOf(tgSchema), keysOf(targetKeys); !reflect.DeepEqual(got, want) {
		t.Fatalf("target keys: schema %v, validator %v", got, want)
	}
	for k, d := range topDocs {
		if !topKeys[k] || d == "" {
			t.Errorf("topDocs has stray or empty key %q", k)
		}
	}
	for k := range targetKeys {
		if targetDocs[k] == "" {
			t.Errorf("target key %q has no description", k)
		}
	}
	for k := range topKeys {
		if topDocs[k] == "" {
			t.Errorf("top key %q has no description", k)
		}
	}
	if _, err := SchemaJSON(); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaEnumsMatchValidator(t *testing.T) {
	s := Schema()
	tg := propsOf(t, propsOf(t, s)["target"]["items"].(obj))
	if got := enumOf(propsOf(t, s)["status"]); !reflect.DeepEqual(got, sorted(statuses)) {
		t.Fatalf("status enum %v, want %v", got, statuses)
	}
	for _, k := range []string{"source", "entry", "mode", "layout"} {
		if _, ok := tg[k]["enum"]; !ok {
			t.Fatalf("%s has no enum", k)
		}
	}

	// Each schema value must be accepted by the validator in some valid
	// combination, and a made-up value must be rejected.
	for _, st := range enumOf(propsOf(t, s)["status"]) {
		if err := parses(strings.Replace(validHead, "stable", st, 1) + "[[target]]\nsource = \"rules\"\npath = \"a/{file}\"\n"); err != nil {
			t.Errorf("status %q rejected: %v", st, err)
		}
	}
	if parses(strings.Replace(validHead, "stable", "nope", 1)+"[[target]]\nsource = \"rules\"\npath = \"a/{file}\"\n") == nil {
		t.Error("bogus status accepted")
	}
	for _, src := range enumOf(tg["source"]) {
		if err := parses(validHead + fmt.Sprintf("[[target]]\nsource = %q\npath = \"a/{file}\"\n", src)); err != nil {
			t.Errorf("source %q rejected: %v", src, err)
		}
	}
	if parses(validHead+"[[target]]\nsource = \"nope\"\npath = \"a/{file}\"\n") == nil {
		t.Error("bogus source accepted")
	}
	for _, e := range enumOf(tg["entry"]) {
		body := validHead + fmt.Sprintf("[[target]]\nsource = \"rules\"\nentry = %q\npath = \"a/{file}\"\n", e)
		if err := parses(body); err != nil {
			t.Errorf("entry %q rejected: %v", e, err)
		}
	}
	if parses(validHead+"[[target]]\nsource = \"rules\"\nentry = \"nope\"\npath = \"a/{file}\"\n") == nil {
		t.Error("bogus entry accepted")
	}

	combos := map[string]string{
		"symlink": "path = \"a/{file}\"\n",
		"file":    "path = \"a/{file}\"\n",
		"block":   "layout = \"single\"\nbody = \"b\"\npath = \"a.md\"\n",
	}
	for _, m := range enumOf(tg["mode"]) {
		extra, ok := combos[m]
		if !ok {
			t.Fatalf("test has no combo for mode %q", m)
		}
		if err := parses(validHead + fmt.Sprintf("[[target]]\nsource = \"rules\"\nmode = %q\n", m) + extra); err != nil {
			t.Errorf("mode %q rejected: %v", m, err)
		}
	}
	if parses(validHead+"[[target]]\nsource = \"rules\"\nmode = \"nope\"\npath = \"a/{file}\"\n") == nil {
		t.Error("bogus mode accepted")
	}
	layoutBody := map[string]string{
		"each":   "mode = \"file\"\nlayout = \"each\"\npath = \"a/{file}\"\n",
		"merged": "mode = \"file\"\nlayout = \"merged\"\npath = \"a.md\"\n",
		"single": "mode = \"block\"\nlayout = \"single\"\nbody = \"b\"\npath = \"a.md\"\n",
	}
	for _, l := range enumOf(tg["layout"]) {
		body, ok := layoutBody[l]
		if !ok {
			t.Fatalf("test has no combo for layout %q", l)
		}
		if err := parses(validHead + "[[target]]\nsource = \"rules\"\n" + body); err != nil {
			t.Errorf("layout %q rejected: %v", l, err)
		}
	}
	if parses(validHead+"[[target]]\nsource = \"rules\"\nmode = \"file\"\nlayout = \"nope\"\npath = \"a/{file}\"\n") == nil {
		t.Error("bogus layout accepted")
	}
}

func TestSchemaIsValidJSONWithDraft(t *testing.T) {
	b, err := SchemaJSON()
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("schema draft %v", m["$schema"])
	}
}

func TestParseErrorsCarryLines(t *testing.T) {
	body := validHead + "\n[[target]]\nsource = \"rules\"\npath = \"a.md\"\n"
	err := parses(body)
	if err == nil || !strings.HasPrefix(err.Error(), "x.toml:5:") {
		t.Fatalf("got %v, want x.toml:5:", err)
	}
	err = parses("id = \"X Y\"\nname = \"X\"\nstatus = \"stable\"\n")
	if err == nil || !strings.HasPrefix(err.Error(), "x.toml:1:") {
		t.Fatalf("got %v, want x.toml:1:", err)
	}
}
