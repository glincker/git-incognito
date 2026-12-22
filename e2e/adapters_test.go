package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type targetInfo struct {
	Source string `json:"source"`
	Mode   string `json:"mode"`
	Layout string `json:"layout"`
	Path   string `json:"path"`
}

type adapterInfo struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Status  string       `json:"status"`
	Targets []targetInfo `json:"targets"`
}

type listResponse struct {
	Schema   string        `json:"schema"`
	OK       bool          `json:"ok"`
	Adapters []adapterInfo `json:"adapters"`
}

type applyItem struct {
	Adapter string `json:"adapter"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Action  string `json:"action"`
	Reason  string `json:"reason"`
}

type applyResponse struct {
	Schema string      `json:"schema"`
	OK     bool        `json:"ok"`
	Items  []applyItem `json:"items"`
}

func loadAdapters(t *testing.T, env *testEnv) []adapterInfo {
	t.Helper()
	out := mustCLI(t, env.env, env.home, "adapters", "list", "--json")
	rep := parseJSON[listResponse](t, out)
	if !rep.OK || rep.Schema == "" || len(rep.Adapters) == 0 {
		t.Fatalf("unexpected adapters list response: %s", out)
	}
	return rep.Adapters
}

func usesSymlink(a adapterInfo) bool {
	for _, tg := range a.Targets {
		if tg.Mode == "" || tg.Mode == "symlink" {
			return true
		}
	}
	return false
}

func preparedProject(t *testing.T) (*testEnv, string) {
	t.Helper()
	env := newEnv(t)
	proj := newProject(t, env.env)
	initLinked(t, env.env, proj, false)
	writePrivateNotes(t, proj)
	return env, proj
}

func readableTarget(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		b, err := os.ReadFile(path)
		return string(b), err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	err = filepath.WalkDir(resolved, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		b.Write(body)
		return nil
	})
	return b.String(), err
}

func firstNonBlock(items []applyItem) (applyItem, bool) {
	for _, it := range items {
		if it.Kind != "block" {
			return it, true
		}
	}
	return applyItem{}, false
}

func assertGeneratedTargets(t *testing.T, proj string, a adapterInfo, items []applyItem) {
	t.Helper()
	var combined strings.Builder
	for _, it := range items {
		abs := filepath.Join(proj, filepath.FromSlash(it.Path))
		fi, err := os.Lstat(abs)
		if err != nil {
			t.Fatalf("planned %s target %s is missing: %v\nitems: %+v", it.Kind, it.Path, err, items)
		}
		switch it.Kind {
		case "link":
			if fi.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("%s should be a symlink", it.Path)
			}
			body, err := readableTarget(abs)
			if err != nil || body == "" {
				t.Fatalf("link %s does not resolve to readable content: %v", it.Path, err)
			}
			combined.WriteString(body)
		case "file":
			if !fi.Mode().IsRegular() {
				t.Fatalf("%s should be a regular file", it.Path)
			}
			body := readFile(t, abs)
			if body == "" {
				t.Fatalf("file %s is empty", it.Path)
			}
			combined.WriteString(body)
		case "block":
			body := readFile(t, abs)
			start := "<!-- git-incognito:adapter:" + a.ID + ":start -->"
			end := "<!-- git-incognito:adapter:" + a.ID + ":end -->"
			if !strings.Contains(body, start) || !strings.Contains(body, end) {
				t.Fatalf("block in %s is missing adapter markers:\n%s", it.Path, body)
			}
			if a.ID == "claude" && !strings.Contains(body, "@AGENTS.md") {
				t.Fatalf("claude block must import the tracked AGENTS.md:\n%s", body)
			}
			combined.WriteString(body)
		default:
			t.Fatalf("unknown item kind %q for %s", it.Kind, it.Path)
		}
	}
	all := combined.String()
	for _, marker := range []string{"PRIVATE_RULE_MARKER", "PRIVATE_PROMPT_MARKER", "PRIVATE_SKILL_BODY", "private-mine", ".incognito/rules"} {
		if strings.Contains(all, marker) {
			return
		}
	}
	t.Fatalf("adapter %s generated targets without any private note content:\n%s", a.ID, all)
}

func assertExcludedAndClean(t *testing.T, env []string, proj string, items []applyItem) {
	t.Helper()
	for _, it := range items {
		if it.Kind == "block" {
			continue
		}
		code, out := runGit(t, env, proj, "check-ignore", "-q", "--", it.Path)
		if code != 0 {
			t.Fatalf("[%s] %s is not git-excluded (exit %d): %s", it.Adapter, it.Path, code, out)
		}
	}
	if out := mustGit(t, env, proj, "status", "--porcelain"); out != "" {
		t.Fatalf("project is not clean after apply:\n%s", out)
	}
}

func TestDefaultApplyUsesOnlyStableAdapters(t *testing.T) {
	env, proj := preparedProject(t)
	ads := loadAdapters(t, env)
	stable := map[string]bool{}
	for _, a := range ads {
		if a.Status == "stable" {
			stable[a.ID] = true
		}
	}
	rep := parseJSON[applyResponse](t, mustCLI(t, env.env, proj, "adapters", "apply", "--json"))
	if !rep.OK {
		t.Fatalf("default apply failed: %+v", rep)
	}
	used := map[string]bool{}
	for _, it := range rep.Items {
		if it.Action == "conflict" {
			t.Fatalf("unexpected conflict: %+v", it)
		}
		if !stable[it.Adapter] {
			t.Fatalf("default apply used non-stable adapter %q: %+v", it.Adapter, it)
		}
		used[it.Adapter] = true
	}
	for id := range stable {
		if !used[id] {
			t.Errorf("default apply did not use stable adapter %q", id)
		}
	}
	assertExcludedAndClean(t, env.env, proj, rep.Items)

	removed := parseJSON[struct {
		OK      bool `json:"ok"`
		Removed []struct {
			Adapter string `json:"adapter"`
			Path    string `json:"path"`
		} `json:"removed"`
	}](t, mustCLI(t, env.env, proj, "adapters", "remove", "--json"))
	if !removed.OK {
		t.Fatal("remove failed")
	}
	for _, r := range removed.Removed {
		if !stable[r.Adapter] {
			t.Fatalf("remove touched non-stable adapter %q", r.Adapter)
		}
	}
}

func TestAdapterContractMatrix(t *testing.T) {
	ads := loadAdapters(t, newEnv(t))
	for _, a := range ads {
		a := a
		t.Run(a.ID, func(t *testing.T) {
			if usesSymlink(a) {
				requireSymlinks(t)
			}
			env, proj := preparedProject(t)
			teamBefore := snapshotTeamFiles(t, proj)

			out := mustCLI(t, env.env, proj, "adapters", "apply", "--tool", a.ID, "--json")
			rep := parseJSON[applyResponse](t, out)
			if !rep.OK || len(rep.Items) == 0 {
				t.Fatalf("apply %s failed or produced nothing: %s", a.ID, out)
			}
			for _, it := range rep.Items {
				if it.Adapter != a.ID {
					t.Fatalf("item belongs to %q, want %q: %+v", it.Adapter, a.ID, it)
				}
				if it.Action == "conflict" {
					t.Fatalf("unexpected conflict: %+v", it)
				}
			}
			assertGeneratedTargets(t, proj, a, rep.Items)
			assertExcludedAndClean(t, env.env, proj, rep.Items)
			assertTeamFiles(t, proj, teamBefore)

			// A second apply must be a no-op.
			again := parseJSON[applyResponse](t, mustCLI(t, env.env, proj, "adapters", "apply", "--tool", a.ID, "--json"))
			if !again.OK || len(again.Items) != len(rep.Items) {
				t.Fatalf("second apply changed the plan: %+v", again)
			}
			for _, it := range again.Items {
				if it.Action != "unchanged" {
					t.Fatalf("second apply item action = %q, want unchanged: %+v", it.Action, it)
				}
			}

			// Prepare drift and an unmanaged sibling, then remove. Edited files
			// and user text around blocks must survive; everything managed goes.
			first, ok := firstNonBlock(rep.Items)
			if !ok {
				t.Fatal("adapter produced no non-block target")
			}
			sentinel := filepath.Join(proj, filepath.Dir(filepath.FromSlash(first.Path)), "unmanaged-keep.txt")
			writeFile(t, sentinel, "keep me\n")
			editedFile := ""
			for _, it := range rep.Items {
				abs := filepath.Join(proj, filepath.FromSlash(it.Path))
				switch it.Kind {
				case "file":
					if editedFile == "" {
						editedFile = it.Path
						writeFile(t, abs, "hand edited\n")
					}
				case "block":
					writeFile(t, abs, readFile(t, abs)+"\nUser paragraph kept across remove.\n")
				}
			}
			rm := parseJSON[struct {
				OK      bool `json:"ok"`
				Removed []struct {
					Action string `json:"action"`
					Path   string `json:"path"`
				} `json:"removed"`
			}](t, mustCLI(t, env.env, proj, "adapters", "remove", "--tool", a.ID, "--json"))
			if !rm.OK {
				t.Fatal("remove failed")
			}
			for _, it := range rep.Items {
				abs := filepath.Join(proj, filepath.FromSlash(it.Path))
				switch it.Kind {
				case "link":
					if exists(abs) {
						t.Errorf("managed link %s survived remove", it.Path)
					}
				case "file":
					if it.Path == editedFile {
						if got := readFile(t, abs); got != "hand edited\n" {
							t.Errorf("hand-edited file %s was changed or removed: %q", it.Path, got)
						}
					} else if exists(abs) {
						t.Errorf("managed file %s survived remove", it.Path)
					}
				case "block":
					body := readFile(t, abs)
					if strings.Contains(body, "git-incognito:adapter:"+a.ID+":") {
						t.Errorf("adapter block survived remove in %s:\n%s", it.Path, body)
					}
					if !strings.Contains(body, "User paragraph kept across remove.") {
						t.Errorf("remove dropped user text in %s:\n%s", it.Path, body)
					}
				}
			}
			if !exists(sentinel) {
				t.Error("remove deleted an unmanaged sibling file")
			}

			// Tracked and unmanaged targets must stop apply with exit code 2
			// and remain byte-for-byte untouched.
			for _, tracked := range []bool{true, false} {
				name := "unmanaged collision"
				body := "mine\n"
				if tracked {
					name = "tracked collision"
					body = "team tracked target\n"
				}
				t.Run(name, func(t *testing.T) {
					env2, proj2 := preparedProject(t)
					team2 := snapshotTeamFiles(t, proj2)
					abs := filepath.Join(proj2, filepath.FromSlash(first.Path))
					writeFile(t, abs, body)
					if tracked {
						mustGit(t, env2.env, proj2, "add", "-f", first.Path)
						mustGit(t, env2.env, proj2, "-c", "user.name=e2e", "-c", "user.email=e2e@invalid", "commit", "-q", "-m", "team owns target")
					}
					existedBefore := map[string]bool{}
					for _, it := range rep.Items {
						existedBefore[it.Path] = exists(filepath.Join(proj2, filepath.FromSlash(it.Path)))
					}
					code, out := cli(t, env2.env, proj2, "", "adapters", "apply", "--tool", a.ID)
					if code != 2 {
						t.Fatalf("apply exit = %d, want 2:\n%s", code, out)
					}
					if got := readFile(t, abs); got != body {
						t.Fatalf("collision file changed: %q", got)
					}
					if !strings.Contains(strings.ToLower(out), "refused") {
						t.Fatalf("refusal text missing:\n%s", out)
					}
					if tracked && !strings.Contains(strings.ToLower(out), "tracked") {
						t.Fatalf("tracked refusal reason missing:\n%s", out)
					}
					if !tracked && !strings.Contains(strings.ToLower(out), "unmanaged") {
						t.Fatalf("unmanaged refusal reason missing:\n%s", out)
					}
					assertTeamFiles(t, proj2, team2)
					if tracked {
						if status := mustGit(t, env2.env, proj2, "status", "--porcelain"); status != "" {
							t.Fatalf("tracked collision left changes:\n%s", status)
						}
					} else {
						for _, other := range rep.Items {
							if other.Path == first.Path || existedBefore[other.Path] {
								continue
							}
							if exists(filepath.Join(proj2, filepath.FromSlash(other.Path))) {
								t.Fatalf("refusal wrote extra target %s", other.Path)
							}
						}
					}
				})
			}
		})
	}
}

func TestAllAdaptersCoexist(t *testing.T) {
	ads := loadAdapters(t, newEnv(t))
	for _, a := range ads {
		if usesSymlink(a) {
			requireSymlinks(t)
			break
		}
	}
	env, proj := preparedProject(t)
	teamBefore := snapshotTeamFiles(t, proj)

	args := []string{"adapters", "apply"}
	for _, a := range ads {
		args = append(args, "--tool", a.ID)
	}
	args = append(args, "--json")
	out := mustCLI(t, env.env, proj, args...)
	rep := parseJSON[applyResponse](t, out)
	if !rep.OK {
		t.Fatalf("combined apply failed: %s", out)
	}
	seen := map[string]bool{}
	for _, it := range rep.Items {
		if it.Action == "conflict" {
			t.Fatalf("combined apply conflict: %+v", it)
		}
		seen[it.Adapter] = true
	}
	for _, a := range ads {
		if !seen[a.ID] {
			t.Errorf("combined apply produced no target for %q", a.ID)
		}
	}
	assertExcludedAndClean(t, env.env, proj, rep.Items)
	assertTeamFiles(t, proj, teamBefore)

	st := parseJSON[struct {
		OK    bool   `json:"ok"`
		Rows  []any  `json:"entries"`
		Valid string `json:"schema"`
	}](t, mustCLI(t, env.env, proj, "adapters", "status", "--json"))
	if !st.OK || st.Valid == "" {
		t.Fatalf("status after combined apply is not ok")
	}

	mustCLI(t, env.env, proj, "adapters", "remove", "--json")
	for _, it := range rep.Items {
		abs := filepath.Join(proj, filepath.FromSlash(it.Path))
		switch it.Kind {
		case "link", "file":
			if exists(abs) {
				t.Errorf("managed %s %s survived remove all", it.Kind, it.Path)
			}
		case "block":
			if body := readFile(t, abs); strings.Contains(body, "git-incognito:adapter:"+it.Adapter+":") {
				t.Errorf("adapter block %s survived remove all in %s", it.Adapter, it.Path)
			}
		}
	}
}
