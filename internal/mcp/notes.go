package mcp

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// userError is safe to show to the agent: it never carries absolute paths.
type userError string

func (e userError) Error() string { return string(e) }

func uerr(format string, a ...any) error { return userError(fmt.Sprintf(format, a...)) }

// Notes is a confined view of one notes folder.
type Notes struct {
	root string
	lim  Limits
}

// OpenNotes resolves dir once so later checks compare against a real path.
func OpenNotes(dir string, lim Limits) (*Notes, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("notes folder not found, run: git incognito link")
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("notes folder is not a directory")
	}
	return &Notes{root: real, lim: lim}, nil
}

// cleanRel validates a slash separated relative path.
func (n *Notes) cleanRel(rel string, allowEmpty bool) ([]string, error) {
	if rel == "" || rel == "." {
		if allowEmpty {
			return nil, nil
		}
		return nil, uerr("path is required")
	}
	if len(rel) > n.lim.MaxPathBytes {
		return nil, uerr("path is too long")
	}
	if strings.ContainsRune(rel, 0) || strings.Contains(rel, "\\") || !utf8.ValidString(rel) {
		return nil, uerr("invalid path")
	}
	if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return nil, uerr("absolute paths are not allowed")
	}
	var out []string
	for _, p := range strings.Split(rel, "/") {
		switch {
		case p == "" || p == ".":
			continue
		case p == "..":
			return nil, uerr("path may not contain ..")
		case strings.HasPrefix(strings.ToLower(p), ".git"):
			return nil, uerr("git internals are not accessible")
		}
		out = append(out, p)
	}
	if len(out) == 0 && !allowEmpty {
		return nil, uerr("path is required")
	}
	return out, nil
}

// locate walks the components with Lstat so any symlink on the path is refused.
// It returns the absolute path, whether it exists, and its info when it does.
func (n *Notes) locate(parts []string) (string, bool, fs.FileInfo, error) {
	cur := n.root
	var fi fs.FileInfo
	for i, p := range parts {
		cur = filepath.Join(cur, p)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(append([]string{n.root}, parts...)...), false, nil, nil
		}
		if err != nil {
			return "", false, nil, uerr("cannot access path")
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", false, nil, uerr("symlinks are not followed")
		}
		if i < len(parts)-1 && !info.IsDir() {
			return "", false, nil, uerr("a parent of this path is a file")
		}
		fi = info
	}
	return cur, true, fi, nil
}

func isBinary(b []byte) bool { return bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) }

type FileEntry struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

type ListResult struct {
	Files     []FileEntry `json:"files"`
	Truncated bool        `json:"truncated"`
}

// walk visits regular files under dir in lexical order, skipping symlinks and git internals.
func (n *Notes) walk(dir string, visit func(rel string, fi fs.FileInfo) bool) error {
	parts, err := n.cleanRel(dir, true)
	if err != nil {
		return err
	}
	abs, ok, fi, err := n.locate(parts)
	if err != nil {
		return err
	}
	if !ok || (len(parts) > 0 && !fi.IsDir()) {
		return uerr("directory not found")
	}
	stop := errors.New("stop")
	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if p != abs && strings.HasPrefix(strings.ToLower(name), ".git") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(n.root, p)
		if err != nil {
			return nil
		}
		if !visit(filepath.ToSlash(rel), info) {
			return stop
		}
		return nil
	})
	if err != nil && !errors.Is(err, stop) {
		return uerr("listing failed")
	}
	return nil
}

func (n *Notes) List(dir string, max int) (ListResult, error) {
	if max <= 0 || max > n.lim.MaxListEntries {
		max = n.lim.MaxListEntries
	}
	res := ListResult{Files: []FileEntry{}}
	err := n.walk(dir, func(rel string, fi fs.FileInfo) bool {
		if len(res.Files) >= max {
			res.Truncated = true
			return false
		}
		res.Files = append(res.Files, FileEntry{Path: rel, Size: fi.Size(), Modified: fi.ModTime().UTC().Format(time.RFC3339)})
		return true
	})
	return res, err
}

// readText reads one regular text file within the read cap.
func (n *Notes) readText(rel string) (string, fs.FileInfo, error) {
	parts, err := n.cleanRel(rel, false)
	if err != nil {
		return "", nil, err
	}
	abs, ok, fi, err := n.locate(parts)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", nil, uerr("file not found")
	}
	if !fi.Mode().IsRegular() {
		return "", nil, uerr("not a regular file")
	}
	if fi.Size() > int64(n.lim.MaxReadBytes) {
		return "", nil, uerr("file is too large (%d bytes, limit %d)", fi.Size(), n.lim.MaxReadBytes)
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", nil, uerr("cannot open file")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(n.lim.MaxReadBytes)+1))
	if err != nil {
		return "", nil, uerr("cannot read file")
	}
	if len(b) > n.lim.MaxReadBytes {
		return "", nil, uerr("file is too large (limit %d bytes)", n.lim.MaxReadBytes)
	}
	if isBinary(b) {
		return "", nil, uerr("file is binary, only text notes can be read")
	}
	return string(b), fi, nil
}

type ReadResult struct {
	Path    string `json:"path"`
	Size    int    `json:"size"`
	Content string `json:"content"`
}

func (n *Notes) Read(rel string) (ReadResult, error) {
	s, _, err := n.readText(rel)
	if err != nil {
		return ReadResult{}, err
	}
	parts, _ := n.cleanRel(rel, false)
	return ReadResult{Path: strings.Join(parts, "/"), Size: len(s), Content: s}, nil
}

type Match struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

type SearchHit struct {
	Path    string  `json:"path"`
	Score   int     `json:"score"`
	Matches []Match `json:"matches"`
}

type SearchResult struct {
	Query     string      `json:"query"`
	Results   []SearchHit `json:"results"`
	Scanned   int         `json:"scanned"`
	Truncated bool        `json:"truncated"`
}

// snippet keeps a long line readable around the first match.
func (n *Notes) snippet(line, lower string, idx int) string {
	line = strings.TrimSpace(line)
	if len(line) <= n.lim.SnippetBytes {
		return line
	}
	start := 0
	if len(lower) == len(line) && idx > n.lim.SnippetBytes/4 {
		start = idx - n.lim.SnippetBytes/4
	}
	end := start + n.lim.SnippetBytes
	if end > len(line) {
		end = len(line)
	}
	for start > 0 && !utf8.RuneStart(line[start]) {
		start++
	}
	for end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}
	return line[start:end]
}

// Search is a case-insensitive substring search. Score favors a path hit
// then the number of matching lines.
func (n *Notes) Search(query, dir string, max int) (SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return SearchResult{}, uerr("query is required")
	}
	if len(q) > n.lim.MaxQueryBytes {
		return SearchResult{}, uerr("query is too long")
	}
	if max <= 0 || max > n.lim.MaxResults {
		max = n.lim.MaxResults
	}
	lq := strings.ToLower(q)
	res := SearchResult{Query: q, Results: []SearchHit{}}
	err := n.walk(dir, func(rel string, fi fs.FileInfo) bool {
		if res.Scanned >= n.lim.MaxScanFiles {
			res.Truncated = true
			return false
		}
		res.Scanned++
		hit := SearchHit{Path: rel, Matches: []Match{}}
		if strings.Contains(strings.ToLower(rel), lq) {
			hit.Score += 10
		}
		if fi.Size() <= int64(n.lim.MaxReadBytes) {
			if text, _, err := n.readText(rel); err == nil {
				count := 0
				for i, line := range strings.Split(text, "\n") {
					ll := strings.ToLower(line)
					idx := strings.Index(ll, lq)
					if idx < 0 {
						continue
					}
					count++
					if len(hit.Matches) < n.lim.MaxMatchesPer {
						hit.Matches = append(hit.Matches, Match{Line: i + 1, Text: n.snippet(line, ll, idx)})
					}
				}
				hit.Score += count
			}
		}
		if hit.Score > 0 {
			res.Results = append(res.Results, hit)
		}
		return true
	})
	if err != nil {
		return SearchResult{}, err
	}
	sort.SliceStable(res.Results, func(i, j int) bool { return res.Results[i].Score > res.Results[j].Score })
	if len(res.Results) > max {
		res.Results = res.Results[:max]
		res.Truncated = true
	}
	return res, nil
}

type WriteResult struct {
	Path    string `json:"path"`
	Bytes   int    `json:"bytes"`
	Created bool   `json:"created"`
}

// Write creates or replaces one text file through a temp file and rename.
func (n *Notes) Write(rel, content string, overwrite bool) (WriteResult, error) {
	parts, err := n.cleanRel(rel, false)
	if err != nil {
		return WriteResult{}, err
	}
	if len(content) > n.lim.MaxWriteBytes {
		return WriteResult{}, uerr("content is too large (%d bytes, limit %d)", len(content), n.lim.MaxWriteBytes)
	}
	if isBinary([]byte(content)) {
		return WriteResult{}, uerr("binary content is not allowed")
	}
	abs, exists, fi, err := n.locate(parts)
	if err != nil {
		return WriteResult{}, err
	}
	if exists && !fi.Mode().IsRegular() {
		return WriteResult{}, uerr("target is not a regular file")
	}
	if exists && !overwrite {
		return WriteResult{}, uerr("file already exists")
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return WriteResult{}, uerr("cannot create directory")
	}
	// Re-check after MkdirAll so a swapped parent cannot redirect the write.
	if _, _, _, err := n.locate(parts[:len(parts)-1]); err != nil {
		return WriteResult{}, err
	}
	tmp, err := os.CreateTemp(dir, ".mcp-tmp-*")
	if err != nil {
		return WriteResult{}, uerr("cannot write file")
	}
	tmpName := tmp.Name()
	_, werr := tmp.WriteString(content)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Chmod(tmpName, 0o644) != nil || os.Rename(tmpName, abs) != nil {
		_ = os.Remove(tmpName)
		return WriteResult{}, uerr("cannot write file")
	}
	return WriteResult{Path: strings.Join(parts, "/"), Bytes: len(content), Created: !exists}, nil
}
