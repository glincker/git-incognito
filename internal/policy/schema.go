package policy

import (
	"strings"

	"github.com/glincker/git-incognito/internal/guard"
)

// SchemaVersion is the only policy schema this build reads. A file that
// declares another one is refused instead of being reinterpreted.
const SchemaVersion = 1

// FormatVersion names the policy file format for the migrate command.
const FormatVersion = SchemaVersion

// Spec describes one allowed key.
type Spec struct {
	Kind Kind
	// Enum, when set, lists the only allowed string values.
	Enum []string
	// Env names the guard environment variable this key maps to. The variable,
	// when set, still overrides the policy.
	Env string
	Def *Value
}

func def(v Value) *Value { return &v }

var specs = map[string]Spec{
	"schema":            {Kind: KInt, Def: def(Value{Kind: KInt, Int: SchemaVersion})},
	"version":           {Kind: KString},
	"store.mode":        {Kind: KString, Enum: []string{"central", "dedicated"}, Def: def(Value{Kind: KString, Str: "central"})},
	"store.remote":      {Kind: KString},
	"private.adopt":     {Kind: KList},
	"private.globs":     {Kind: KList},
	"guard.block":       {Kind: KList},
	"guard.words":       {Kind: KList},
	"guard.min_matches": {Kind: KInt, Env: guard.EnvMinMatches, Def: def(Value{Kind: KInt, Int: guard.DefMinMatches})},
	"guard.min_percent": {Kind: KInt, Env: guard.EnvMinPercent, Def: def(Value{Kind: KInt, Int: guard.DefMinPercent})},
	"guard.chunk_avg":   {Kind: KInt, Env: guard.EnvChunkAvg, Def: def(Value{Kind: KInt, Int: guard.DefChunkAvg})},
	"guard.chunk_min":   {Kind: KInt, Env: guard.EnvChunkMin, Def: def(Value{Kind: KInt, Int: guard.DefChunkMin})},
	"guard.chunk_max":   {Kind: KInt, Env: guard.EnvChunkMax, Def: def(Value{Kind: KInt, Int: guard.DefChunkMax})},
	"guard.skip_below":  {Kind: KInt, Env: guard.EnvSkipBelow, Def: def(Value{Kind: KInt, Int: guard.DefSkipBelow})},
	"guard.max_file_kb": {Kind: KInt, Env: guard.EnvMaxFileKB, Def: def(Value{Kind: KInt, Int: guard.DefMaxFileKB})},
	"adapters.enable":   {Kind: KList},
	"sync.cadence":      {Kind: KString, Def: def(Value{Kind: KString, Str: "10m"})},
	"canary.enabled":    {Kind: KBool, Def: def(Value{Kind: KBool})},
	"canary.style":      {Kind: KString, Enum: []string{"uuid", "hex", "words"}, Def: def(Value{Kind: KString, Str: "uuid"})},
}

// toolOptions are the per-tool keys under [adapters.<tool>].
var toolOptions = map[string]Spec{
	"max_bytes": {Kind: KInt},
}

// lookup finds the spec for a dotted key, including adapters.<tool>.<option>.
func lookup(key string) (Spec, bool) {
	if s, ok := specs[key]; ok {
		return s, true
	}
	if rest, ok := strings.CutPrefix(key, "adapters."); ok {
		if tool, opt, ok := strings.Cut(rest, "."); ok && tool != "" && !strings.Contains(opt, ".") {
			s, ok := toolOptions[opt]
			return s, ok
		}
	}
	return Spec{}, false
}

// Keys lists the fixed schema keys, for docs and tests.
func Keys() []string {
	out := make([]string, 0, len(specs))
	for k := range specs {
		out = append(out, k)
	}
	return out
}
