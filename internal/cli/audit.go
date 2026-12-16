package cli

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/audit"
	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["audit"] = cmdAudit }

const auditUsage = "usage: git incognito audit log|verify|export|record ..."

func cmdAudit(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(auditUsage)
	}
	switch args[0] {
	case "log":
		return auditLog(c, args[1:])
	case "verify":
		return auditVerify(c, args[1:])
	case "export":
		return auditExport(c, args[1:])
	case "record":
		return auditRecord(c, args[1:])
	}
	return errors.New(auditUsage)
}

func auditPaths(c *Ctx) (info project.Info, log string) {
	info = project.Detect(c.Cwd)
	return info, audit.Path(c.Home, info.Name)
}

func parseSince(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		if n, ok := strings.CutSuffix(s, "d"); ok {
			if days, e := strconv.Atoi(n); e == nil {
				return time.Now().Add(-time.Duration(days) * 24 * time.Hour), nil
			}
		}
		return time.Time{}, fmt.Errorf("--since %q: use a duration such as 24h or 7d, or an RFC 3339 time", s)
	}
	return time.Now().Add(-d), nil
}

func auditLog(c *Ctx, args []string) error {
	fs := c.flags("audit log")
	since := fs.String("since", "", "only records newer than this (24h, 7d or RFC 3339)")
	actor := fs.String("actor", "", "only this actor")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := parseSince(*since)
	if err != nil {
		return err
	}
	_, log := auditPaths(c)
	recs, err := audit.Read(log, audit.Filter{Since: st, Actor: *actor})
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, r := range recs {
		fmt.Fprintf(&b, "%s  %-10s %-14s %s (%d bytes)\n", r.Time, r.Actor, r.Action, r.Path, r.Bytes)
	}
	text := strings.TrimRight(b.String(), "\n")
	if text == "" {
		text = "no records"
	}
	c.Emit(map[string]any{"schema": audit.SchemaVersion, "ok": true, "records": recs}, text)
	return nil
}

func auditVerify(c *Ctx, args []string) error {
	fs := c.flags("audit verify")
	anchor := fs.String("anchor", "", "head hash you saved earlier, the log must end at it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_, log := auditPaths(c)
	res, err := audit.Verify(log, *anchor)
	if err != nil {
		return err
	}
	if res.OK {
		c.Emit(res, fmt.Sprintf("ok: %d records, head %s", res.Records, res.Head))
		return nil
	}
	rep := map[string]any{"schema": res.Schema, "ok": false, "records": res.Records, "head": res.Head, "problem": res.Problem, "code": ExitError}
	c.Emit(rep, fmt.Sprintf("tampered: line %d: %s", res.Problem.Line, res.Problem.Reason))
	return quietExit{ExitError}
}

func auditExport(c *Ctx, args []string) error {
	fs := c.flags("audit export")
	format := fs.String("format", "json", "csv or json")
	since := fs.String("since", "", "only records newer than this")
	actor := fs.String("actor", "", "only this actor")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := parseSince(*since)
	if err != nil {
		return err
	}
	_, log := auditPaths(c)
	recs, err := audit.Read(log, audit.Filter{Since: st, Actor: *actor})
	if err != nil {
		return err
	}
	switch *format {
	case "json":
		enc := json.NewEncoder(c.Out)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"schema": audit.SchemaVersion, "records": recs})
	case "csv":
		w := csv.NewWriter(c.Out)
		_ = w.Write([]string{"time", "actor", "action", "path", "bytes", "prev"})
		for _, r := range recs {
			_ = w.Write([]string{r.Time, r.Actor, r.Action, csvSafe(r.Path), strconv.FormatInt(r.Bytes, 10), r.Prev})
		}
		w.Flush()
		return w.Error()
	}
	return errors.New("--format must be csv or json")
}

// csvSafe stops a path from being read as a formula when opened in a spreadsheet.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// auditRecord is the fast path used by hooks: no output on success.
func auditRecord(c *Ctx, args []string) error {
	fs := c.flags("audit record")
	actor := fs.String("actor", "cli", "agent name or cli")
	action := fs.String("action", "", "read, write, guard-block or airlock-redact")
	path := fs.String("path", "", "file path, relative to the project or inside it")
	size := fs.Int64("bytes", -1, "byte count (default: the file size when it exists)")
	hook := fs.Bool("hook", false, "read a Claude Code tool payload on stdin, log Read and Write calls on private notes, never fail")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *hook {
		return auditRecordHook(c, *actor)
	}
	info, log := auditPaths(c)
	rel, n, err := auditRel(info.Root, c.Cwd, *path, *size)
	if err != nil {
		return err
	}
	_, err = audit.Append(log, audit.Record{Actor: *actor, Action: *action, Path: rel, Bytes: n})
	return err
}

// auditRel turns p into a project-relative path and a byte count. It never reads contents.
func auditRel(root, cwd, p string, size int64) (string, int64, error) {
	if p == "" {
		return "", 0, errors.New("--path is required")
	}
	// A rooted path like /etc/x is not absolute on Windows, but it still names a place outside the project.
	if (strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`)) && !filepath.IsAbs(p) {
		return "", 0, errors.New("path is outside the project")
	}
	abs := p
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, p)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", 0, errors.New("path is outside the project")
	}
	rel = filepath.ToSlash(rel)
	if size < 0 {
		size = 0
		if st, err := os.Stat(abs); err == nil && st.Mode().IsRegular() {
			size = st.Size()
		}
	}
	return rel, size, nil
}

const auditHookMax = 1 << 20

func auditRecordHook(c *Ctx, actor string) error {
	raw, err := readCapped(c.In, auditHookMax)
	if err != nil {
		return nil
	}
	var pl hookPayload
	if json.Unmarshal([]byte(raw), &pl) != nil {
		return nil
	}
	action := map[string]string{"Read": audit.ActionRead, "Write": audit.ActionWrite, "Edit": audit.ActionWrite}[pl.ToolName]
	fp, _ := pl.ToolInput["file_path"].(string)
	if action == "" || fp == "" {
		return nil
	}
	cwd := c.Cwd
	if st, err := os.Stat(pl.Cwd); pl.Cwd != "" && err == nil && st.IsDir() {
		cwd = pl.Cwd
	}
	if !filepath.IsAbs(fp) {
		fp = filepath.Join(cwd, fp)
	}
	info := project.Detect(cwd)
	// Only the private tree is logged, links into it count.
	notes, err1 := filepath.EvalSymlinks(filepath.Join(info.Root, ".incognito"))
	real, err2 := filepath.EvalSymlinks(fp)
	if err1 != nil || err2 != nil {
		return nil
	}
	if r, err := filepath.Rel(notes, real); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return nil
	}
	n := int64(0)
	if st, err := os.Stat(real); err == nil {
		n = st.Size()
	}
	if action == audit.ActionWrite {
		if s, ok := pl.ToolInput["content"].(string); ok {
			n = int64(len(s))
		}
	}
	rel, _, err := auditRel(info.Root, cwd, fp, n)
	if err != nil {
		return nil
	}
	_, _ = audit.Append(audit.Path(c.Home, info.Name), audit.Record{Actor: actor, Action: action, Path: rel, Bytes: n})
	return nil
}

const auditHookMatcher = "Read|Write|Edit"

func auditHookCommand(bin, home string) string {
	prefix := ""
	if home != "" {
		prefix = "GITINCOGNITO_HOME=" + shQuote(home) + " "
	}
	return prefix + shQuote(bin) + " audit record --hook --actor claude"
}

func isAuditHookCommand(cmd string) bool {
	return strings.HasSuffix(cmd, " audit record --hook --actor claude")
}

// installAuditHook adds one PostToolUse entry to the project-local Claude
// settings. It is opt-in, idempotent and never touches global settings.
func installAuditHook(c *Ctx, root, settings string, dry bool) error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	if settings == "" {
		settings = filepath.Join(root, ".claude", "settings.local.json")
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(settings) == filepath.Join(home, ".claude", "settings.json") {
		return errors.New("refusing to edit global Claude settings, use a project-local file")
	}
	entry := map[string]any{
		"matcher": auditHookMatcher,
		"hooks":   []any{map[string]any{"type": "command", "command": auditHookCommand(bin, envvar.Get("GITINCOGNITO_HOME"))}},
	}
	m := map[string]any{}
	raw, err := os.ReadFile(settings)
	if err == nil {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return fmt.Errorf("%s is not valid JSON: %w", settings, err)
		}
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s is not a JSON object, not touching it", settings)
		}
		m = obj
	}
	hooks := map[string]any{}
	if h, ok := m["hooks"]; ok {
		if hooks, ok = h.(map[string]any); !ok {
			return fmt.Errorf("%s: \"hooks\" is not an object, fix it by hand", settings)
		}
	}
	var post []any
	if p, ok := hooks["PostToolUse"]; ok {
		if post, ok = p.([]any); !ok {
			return fmt.Errorf("%s: \"hooks.PostToolUse\" is not a list, fix it by hand", settings)
		}
	}
	for _, e := range post {
		em, _ := e.(map[string]any)
		hs, _ := em["hooks"].([]any)
		for _, h := range hs {
			hm, _ := h.(map[string]any)
			if cmd, _ := hm["command"].(string); isAuditHookCommand(cmd) {
				c.Emit(map[string]any{"ok": true, "changed": false, "settings": settings}, "audit hook already present in "+settings)
				return nil
			}
		}
	}
	if dry {
		c.Emit(map[string]any{"ok": true, "changed": false, "settings": settings}, "would add the audit hook to "+settings)
		return nil
	}
	hooks["PostToolUse"] = append(post, entry)
	m["hooks"] = hooks
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		return err
	}
	if raw != nil {
		if err := os.WriteFile(settings+".bak", raw, 0o600); err != nil {
			return err
		}
	}
	if err := writeAtomic(settings, append(out, '\n'), 0o644); err != nil {
		return err
	}
	c.Emit(map[string]any{"ok": true, "changed": true, "settings": settings}, "added audit hook to "+settings)
	return nil
}
