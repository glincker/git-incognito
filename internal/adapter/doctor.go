package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Ids of the adapter health checks, also the check names in doctor output.
const (
	CheckLinks     = "adapter-links"
	CheckGenerated = "adapter-generated"
	CheckCollision = "adapter-collision"
)

// Repair kinds for a Finding.
const (
	RepairRelink = "relink"
	RepairForget = "forget"
)

// ReasonTracked starts the plan conflict reason for a target the project tracks.
const ReasonTracked = "tracked by git"

// Finding is one adapter problem seen by doctor. Repair is set only when
// doctor --fix may fix it safely.
type Finding struct {
	Check   string
	Level   string
	Path    string
	Detail  string
	Repair  string
	Adapter string
}

// Diagnose inspects managed links, generated files and tracked collisions.
// It reads only, and returns nothing for a check that has no problem.
func Diagnose(p Project, m *Manifest, enabled []Adapter) []Finding {
	var out []Finding
	for _, e := range m.Entries {
		switch e.Kind {
		case "link":
			if f, ok := diagnoseLink(p, e); ok {
				out = append(out, f)
			}
		case "file":
			if f, ok := diagnoseFile(p, e); ok {
				out = append(out, f)
			}
		}
	}
	items, err := Plan(p, enabled, m)
	if err != nil {
		return out
	}
	for _, it := range items {
		if it.Action == Conflict && strings.HasPrefix(it.Reason, ReasonTracked) {
			out = append(out, Finding{Check: CheckCollision, Level: "warn", Path: it.Path, Adapter: it.Adapter,
				Detail: it.Path + " is tracked by the project and the " + it.Adapter + " adapter also targets it, apply will skip it. Untrack the file or run: git incognito adapters remove --tool " + it.Adapter})
		}
	}
	return out
}

func diagnoseLink(p Project, e Entry) (Finding, bool) {
	f := Finding{Check: CheckLinks, Level: "warn", Path: e.Path, Adapter: e.Adapter}
	abs := filepath.Join(p.Root, filepath.FromSlash(e.Path))
	target := e.Link
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(abs), target)
	}
	if !lexInside(p.Root, target) {
		f.Level, f.Detail = "fail", e.Path+" is a managed link that points outside the project, remove it yourself and run: git incognito adapters apply"
		return f, true
	}
	fi, err := os.Lstat(abs)
	if errors.Is(err, os.ErrNotExist) {
		if exists(target) {
			f.Repair, f.Detail = RepairRelink, e.Path+" managed link is missing"
		} else {
			f.Repair, f.Detail = RepairForget, e.Path+" managed link is missing and its notes source is gone"
		}
		return f, true
	}
	if err != nil {
		f.Detail = e.Path + ": " + err.Error()
		return f, true
	}
	if cur, rerr := os.Readlink(abs); fi.Mode()&os.ModeSymlink == 0 || rerr != nil || cur != e.Link {
		f.Detail = e.Path + " was replaced since apply, doctor will not touch it"
		return f, true
	}
	if _, err := os.Stat(abs); err != nil {
		f.Repair, f.Detail = RepairForget, e.Path+" is a broken link, its notes source disappeared"
		return f, true
	}
	if !inside(p.Root, abs) {
		f.Level, f.Detail = "fail", e.Path+" is a managed link that resolves outside the project, remove it yourself and run: git incognito adapters apply"
		return f, true
	}
	return f, false
}

func diagnoseFile(p Project, e Entry) (Finding, bool) {
	abs := filepath.Join(p.Root, filepath.FromSlash(e.Path))
	fi, err := os.Lstat(abs)
	if err != nil || !fi.Mode().IsRegular() {
		return Finding{}, false
	}
	b, err := os.ReadFile(abs)
	if err != nil || sum(b) == e.SHA256 {
		return Finding{}, false
	}
	return Finding{Check: CheckGenerated, Level: "warn", Path: e.Path, Adapter: e.Adapter,
		Detail: e.Path + " was edited by hand since apply, apply will refuse to overwrite it. Move your edits into the notes, then delete the file and run: git incognito adapters apply"}, true
}

// Repair fixes one link finding and updates the manifest in memory. Callers save it.
func Repair(p Project, m *Manifest, f Finding) error {
	e := m.find(f.Path)
	if e == nil || e.Kind != "link" {
		return nil
	}
	if err := safeTarget(p.Root, f.Path); err != nil {
		return err
	}
	abs := filepath.Join(p.Root, filepath.FromSlash(f.Path))
	switch f.Repair {
	case RepairRelink:
		if _, err := os.Lstat(abs); err == nil {
			return nil
		}
		if err := os.Symlink(e.Link, abs); err != nil {
			return &LinkError{Path: f.Path, Err: err}
		}
	case RepairForget:
		if cur, err := os.Readlink(abs); err == nil && cur == e.Link {
			if err := os.Remove(abs); err != nil {
				return err
			}
		}
		m.drop(f.Path)
	}
	return nil
}

func lexInside(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}
