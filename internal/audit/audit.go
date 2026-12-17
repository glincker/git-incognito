// Package audit keeps an append-only, hash-chained log of what agents read
// and wrote in the private tree. It stores paths and byte counts, never
// file contents.
//
// The chain detects edits, deletions and reordering of lines in the middle.
// It cannot stop someone with write access from rebuilding the whole file,
// and a cut at the end is only caught against an anchored head hash.
package audit

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SchemaVersion is the version field of every JSON report.
const SchemaVersion = 1

// Genesis is the prev value of the first record.
const Genesis = "0000000000000000000000000000000000000000000000000000000000000000"

// Actions the log accepts.
const (
	ActionRead          = "read"
	ActionWrite         = "write"
	ActionGuardBlock    = "guard-block"
	ActionAirlockRedact = "airlock-redact"
	ActionGuardAllow    = "guard-allow"
)

var validActions = map[string]bool{ActionRead: true, ActionWrite: true, ActionGuardBlock: true, ActionAirlockRedact: true, ActionGuardAllow: true}

// Record is one log line.
type Record struct {
	Time   string `json:"time"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	Prev   string `json:"prev"`
}

// Path returns the log file for a project.
func Path(home, project string) string {
	return filepath.Join(home, "state", safeName(project)+".audit.jsonl")
}

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 {
			return '_'
		}
		return r
	}, s)
	if s == "" || s == "." || s == ".." {
		return "project"
	}
	return s
}

func lineHash(line []byte) string {
	sum := sha256.Sum256(line)
	return hex.EncodeToString(sum[:])
}

// Validate checks a record before it is written.
func Validate(r Record) error {
	if !validActions[r.Action] {
		return fmt.Errorf("unknown action %q, use read, write, guard-block, guard-allow or airlock-redact", r.Action)
	}
	if strings.TrimSpace(r.Actor) == "" {
		return errors.New("actor is required")
	}
	if r.Path == "" || filepath.IsAbs(r.Path) || strings.HasPrefix(r.Path, "/") || strings.HasPrefix(r.Path, `\`) || filepath.VolumeName(r.Path) != "" || r.Path == ".." || strings.HasPrefix(r.Path, "../") {
		return errors.New("path must be relative to the project and stay inside it")
	}
	if r.Bytes < 0 {
		return errors.New("bytes must not be negative")
	}
	return nil
}

// lastLine returns the final non-empty line of f without reading all of it
// for the common case.
func lastLine(f *os.File) ([]byte, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := st.Size()
	if size == 0 {
		return nil, nil
	}
	const chunk = 8192
	var buf []byte
	for off := size; off > 0; {
		n := int64(chunk)
		if off < n {
			n = off
		}
		off -= n
		part := make([]byte, n)
		if _, err := f.ReadAt(part, off); err != nil {
			return nil, err
		}
		buf = append(part, buf...)
		trimmed := bytes.TrimRight(buf, "\n")
		if i := bytes.LastIndexByte(trimmed, '\n'); i >= 0 {
			return trimmed[i+1:], nil
		}
	}
	return bytes.TrimRight(buf, "\n"), nil
}

// Append adds one record under a file lock. Time is set when empty.
func Append(path string, r Record) (Record, error) {
	if err := Validate(r); err != nil {
		return r, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return r, err
	}
	unlock, err := lock(path + ".lock")
	if err != nil {
		return r, err
	}
	defer unlock()
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return r, errors.New("audit log is not a regular file")
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return r, err
	}
	defer f.Close()
	last, err := lastLine(f)
	if err != nil {
		return r, err
	}
	r.Prev = Genesis
	if len(last) > 0 {
		r.Prev = lineHash(last)
	}
	if r.Time == "" {
		r.Time = time.Now().UTC().Format(time.RFC3339)
	}
	b, err := json.Marshal(r)
	if err != nil {
		return r, err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return r, err
	}
	return r, f.Sync()
}

// Problem describes the first broken line found by Verify.
type Problem struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// Result is the outcome of Verify.
type Result struct {
	Schema  int      `json:"schema"`
	OK      bool     `json:"ok"`
	Records int      `json:"records"`
	Head    string   `json:"head"`
	Problem *Problem `json:"problem,omitempty"`
}

// Verify walks the chain. A missing log is an empty, valid chain.
// When anchor is not empty the head hash must equal it.
func Verify(path, anchor string) (Result, error) {
	res := Result{Schema: SchemaVersion, Head: Genesis}
	recs, lines, err := readAll(path)
	if err != nil {
		return res, err
	}
	prev := Genesis
	for i, r := range recs {
		if r.err != nil {
			res.Problem = &Problem{Line: i + 1, Reason: "line is not a valid record"}
			return res, nil
		}
		if r.rec.Prev != prev {
			res.Problem = &Problem{Line: i + 1, Reason: "prev does not match the hash of the line before it (edited, removed or reordered)"}
			return res, nil
		}
		prev = lineHash(lines[i])
		res.Records++
	}
	res.Head = prev
	if anchor != "" && !strings.EqualFold(strings.TrimSpace(anchor), prev) {
		res.Problem = &Problem{Line: res.Records, Reason: "head hash does not match the anchor (lines were cut from the end, or the log was rebuilt)"}
		return res, nil
	}
	res.OK = true
	return res, nil
}

type parsed struct {
	rec Record
	err error
}

func readAll(path string) ([]parsed, [][]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	var recs []parsed
	var lines [][]byte
	br := bufio.NewReaderSize(f, 1<<16)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimRight(line, "\r\n")
			var r Record
			perr := json.Unmarshal(line, &r)
			if perr == nil && (r.Prev == "" || r.Time == "") {
				perr = errors.New("missing fields")
			}
			recs = append(recs, parsed{r, perr})
			lines = append(lines, line)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return recs, lines, nil
}

// Filter selects records for log and export.
type Filter struct {
	Since time.Time
	Actor string
}

// Read returns records that match the filter. Unreadable lines are skipped,
// run Verify to find them.
func Read(path string, f Filter) ([]Record, error) {
	recs, _, err := readAll(path)
	if err != nil {
		return nil, err
	}
	out := []Record{}
	for _, p := range recs {
		if p.err != nil {
			continue
		}
		if f.Actor != "" && p.rec.Actor != f.Actor {
			continue
		}
		if !f.Since.IsZero() {
			t, err := time.Parse(time.RFC3339, p.rec.Time)
			if err != nil || t.Before(f.Since) {
				continue
			}
		}
		out = append(out, p.rec)
	}
	return out, nil
}
