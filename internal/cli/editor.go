package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/fsx"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["editor"] = cmdEditor }

const (
	vscodeKey        = "git.repositoryScanIgnoredFolders"
	vscodeValue      = ".incognito"
	vscodeBackupExt  = ".incognito-backup"
	vscodeEnvSetting = "GITINCOGNITO_VSCODE_USER_SETTINGS"
)

// vscodeUserSettings resolves the VS Code user settings path for an OS. It takes
// the home and appdata folders so tests can pass a temp dir.
func vscodeUserSettings(goos, home, appdata string) string {
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Code", "User", "settings.json")
	case "windows":
		if appdata == "" {
			appdata = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appdata, "Code", "User", "settings.json")
	}
	return filepath.Join(home, ".config", "Code", "User", "settings.json")
}

func cmdEditor(c *Ctx, args []string) error {
	if len(args) == 0 || args[0] != "vscode" {
		return errors.New("usage: git incognito editor vscode [--workspace|--user] [--apply]")
	}
	fs := c.flags("editor vscode")
	ws := fs.Bool("workspace", false, "target <project>/.vscode/settings.json (default)")
	user := fs.Bool("user", false, "target the VS Code user settings.json")
	apply := fs.Bool("apply", false, "write the change (default: print the plan)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *ws && *user {
		return errors.New("pass only one of --workspace and --user")
	}
	return editorVSCode(c, *user, *apply)
}

type vscodeReport struct {
	OK      bool     `json:"ok"`
	Schema  int      `json:"schema"`
	Target  string   `json:"target"`
	Path    string   `json:"path"`
	Action  string   `json:"action"`
	Applied bool     `json:"applied"`
	Already bool     `json:"already"`
	Snippet string   `json:"snippet"`
	Exclude []string `json:"exclude,omitempty"`
	Backup  string   `json:"backup,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	Code    int      `json:"code,omitempty"`
}

const vscodeSnippet = `"git.repositoryScanIgnoredFolders": [".incognito"]`

func editorVSCode(c *Ctx, user, apply bool) error {
	rep := vscodeReport{OK: true, Schema: 1, Target: "workspace", Snippet: vscodeSnippet}
	var info project.Info
	var path string
	if user {
		rep.Target = "user"
		path = envvar.Get(vscodeEnvSetting)
		if path == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			path = vscodeUserSettings(runtime.GOOS, home, os.Getenv("APPDATA"))
		}
	} else {
		info = project.Detect(c.Cwd)
		path = filepath.Join(info.Root, ".vscode", "settings.json")
		if info.IsGit {
			if out, err := git.Run(info.Root, "ls-files", "--", ".vscode/settings.json"); err == nil && strings.TrimSpace(out) != "" {
				rep.Path = path
				return vscodeRefuse(c, rep, ".vscode/settings.json is tracked by git, so it is not touched. Add the line to it yourself, or run: git incognito editor vscode --user")
			}
		}
		if fi, err := os.Lstat(filepath.Dir(path)); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			rep.Path = path
			return vscodeRefuse(c, rep, ".vscode is a symlink, refusing to write through it")
		}
	}
	rep.Path = path
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return vscodeRefuse(c, rep, path+" is a symlink, refusing to write through it. Pass a real path in "+vscodeEnvSetting)
	}
	old, err := os.ReadFile(path)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next, changed, err := mergeVSCodeSettings(old)
	if err != nil {
		return vscodeRefuse(c, rep, path+" is not plain JSON ("+err.Error()+"), so it is not rewritten. Add this line to it by hand: "+vscodeSnippet)
	}
	if !changed {
		rep.Action, rep.Already = "none", true
		c.Emit(rep, "already set in "+path)
		return nil
	}
	rep.Action = "add"
	if !exists {
		rep.Action = "create"
	}
	if !user && info.IsGit {
		if _, err := git.Run(info.Root, "check-ignore", "-q", "--", ".vscode/settings.json"); err != nil {
			rep.Exclude = []string{"/.vscode/settings.json", "/.vscode/settings.json" + vscodeBackupExt}
		}
	}
	if !apply {
		c.Emit(rep, vscodePlanText(rep, exists))
		return nil
	}
	if len(rep.Exclude) > 0 {
		if err := project.AddExclude(info.Root, rep.Exclude...); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if exists {
		rep.Backup = path + vscodeBackupExt
		if err := fsx.WriteFileAtomic(rep.Backup, old, 0o644); err != nil {
			return err
		}
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := fsx.WriteFileAtomic(path, next, mode); err != nil {
		return err
	}
	rep.Applied = true
	c.Emit(rep, "wrote "+path+" (set "+vscodeSnippet+")"+vscodeBackupNote(rep.Backup))
	return nil
}

func vscodeBackupNote(b string) string {
	if b == "" {
		return ""
	}
	return "\nbackup: " + b
}

func vscodePlanText(r vscodeReport, exists bool) string {
	var b strings.Builder
	verb := "create"
	if exists {
		verb = "add to"
	}
	fmt.Fprintf(&b, "would %s %s:\n  %s\n", verb, r.Path, r.Snippet)
	if len(r.Exclude) > 0 {
		b.WriteString("this makes an untracked file, so it would also go in .git/info/exclude:\n")
		for _, l := range r.Exclude {
			b.WriteString("  " + l + "\n")
		}
	}
	b.WriteString("run again with --apply to write it")
	return b.String()
}

func vscodeRefuse(c *Ctx, rep vscodeReport, why string) error {
	rep.OK, rep.Action, rep.Reason, rep.Code = false, "refused", why, ExitUnsafe
	if c.JSON {
		_ = json.NewEncoder(c.Out).Encode(rep)
	} else {
		fmt.Fprintln(c.Err, "error:", why)
		fmt.Fprintf(c.Out, "add this to %s:\n  %s\n", rep.Path, rep.Snippet)
	}
	return quietExit{ExitUnsafe}
}

// mergeVSCodeSettings adds ".incognito" to the ignored-folders array. It only
// accepts strict JSON, so comments or trailing commas are never rewritten.
func mergeVSCodeSettings(old []byte) (out []byte, changed bool, err error) {
	var keys []string
	vals := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(old)) > 0 {
		if !json.Valid(old) {
			return nil, false, errors.New("comments or trailing commas")
		}
		dec := json.NewDecoder(bytes.NewReader(old))
		if t, err := dec.Token(); err != nil || t != json.Delim('{') {
			return nil, false, errors.New("top level is not an object")
		}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, false, err
			}
			k, _ := kt.(string)
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return nil, false, err
			}
			if _, dup := vals[k]; !dup {
				keys = append(keys, k)
			}
			vals[k] = raw
		}
	}
	var arr []json.RawMessage
	if raw, ok := vals[vscodeKey]; ok && string(bytes.TrimSpace(raw)) != "null" {
		if err := json.Unmarshal(raw, &arr); err != nil {
			return nil, false, errors.New(vscodeKey + " is not an array")
		}
	}
	for _, e := range arr {
		var s string
		if json.Unmarshal(e, &s) == nil && s == vscodeValue {
			return old, false, nil
		}
	}
	add, _ := json.Marshal(vscodeValue)
	arr = append(arr, add)
	rawArr, _ := json.Marshal(arr)
	if _, ok := vals[vscodeKey]; !ok {
		keys = append(keys, vscodeKey)
	}
	vals[vscodeKey] = rawArr
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, k := range keys {
		kb, _ := json.Marshal(k)
		var v bytes.Buffer
		if err := json.Indent(&v, vals[k], "  ", "  "); err != nil {
			return nil, false, err
		}
		b.WriteString("  ")
		b.Write(kb)
		b.WriteString(": ")
		_, _ = io.Copy(&b, &v)
		if i < len(keys)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.Bytes(), true, nil
}
