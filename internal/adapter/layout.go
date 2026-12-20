// Package adapter exposes the private notes folder to AI coding tools as
// untracked, git-excluded links or generated files.
//
// Standard private layout inside the notes folder:
//
//	prompts/            reusable prompts, one markdown file each
//	skills/<name>/      one folder per skill, with SKILL.md inside
//	rules/              standing rules, one markdown file each
//	agents/             agent definitions, reserved for adapters that need them
//	devcontainer/<name>/ one dev container configuration per folder
package adapter

// LayoutEntry describes one folder of the standard private layout.
type LayoutEntry struct {
	Path    string `json:"path"`
	Purpose string `json:"purpose"`
}

// Layout is the standard private layout, in display order.
var Layout = []LayoutEntry{
	{"prompts/", "reusable prompts, one markdown file each"},
	{"skills/<name>/SKILL.md", "one folder per skill, SKILL.md is the entry point"},
	{"rules/", "standing rules, one markdown file each"},
	{"agents/", "agent definitions, reserved for adapters that need them"},
	{"devcontainer/<name>/devcontainer.json", "one dev container configuration per folder"},
}
