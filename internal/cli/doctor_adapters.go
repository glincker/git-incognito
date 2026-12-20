package cli

import (
	"path/filepath"

	"github.com/glincker/git-incognito/internal/adapter"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/registry"
)

var adapterChecks = []string{adapter.CheckLinks, adapter.CheckGenerated, adapter.CheckCollision}

// adapterState loads what the adapter checks and repairs need.
func adapterState(home string, p registry.Project) (adapter.Project, *adapter.Manifest, string, []adapter.Adapter, error) {
	info := project.Detect(p.Path)
	ap := adapter.Project{Root: p.Path, Notes: filepath.Join(p.Path, ".incognito"), IsGit: info.IsGit, NoAgentsImport: true}
	mpath := filepath.Join(home, "state", p.Name+".adapters.json")
	m, err := adapter.LoadManifest(mpath)
	if err != nil {
		return ap, nil, mpath, nil, err
	}
	all, err := adapter.LoadAll(home)
	if err != nil {
		return ap, m, mpath, nil, err
	}
	managed := map[string]bool{}
	for _, e := range m.Entries {
		managed[e.Adapter] = true
	}
	var on []adapter.Adapter
	for _, a := range all {
		if a.Status == adapter.Stable || managed[a.ID] {
			on = append(on, a)
		}
	}
	return ap, m, mpath, on, nil
}

func adapterHealth(home string, p registry.Project) []check {
	ap, m, _, on, err := adapterState(home, p)
	if err != nil {
		return []check{{p.Name, adapter.CheckLinks, "warn", "adapter state unreadable: " + err.Error()}}
	}
	bad := map[string]bool{}
	var out []check
	for _, f := range adapter.Diagnose(ap, m, on) {
		bad[f.Check] = true
		out = append(out, check{p.Name, f.Check, f.Level, f.Detail})
	}
	for _, id := range adapterChecks {
		if !bad[id] {
			out = append(out, check{p.Name, id, "ok", ""})
		}
	}
	return out
}
