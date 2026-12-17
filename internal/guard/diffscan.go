package guard

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/git"
)

// EnvDiffMaxBytes caps how much diff text one scan reads.
const EnvDiffMaxBytes = "GITINCOGNITO_GUARD_DIFF_MAX_BYTES"

const defaultDiffMaxBytes = 256 << 20

// ErrDiffTooLarge means the scan stopped before it saw the whole diff. The
// guard treats that as a failure, never as a clean result.
var ErrDiffTooLarge = errors.New("diff is larger than the scan limit (" + EnvDiffMaxBytes + ")")

// DiffMaxBytes reads the scan limit from the environment.
func DiffMaxBytes() int64 {
	if v := envvar.Get(EnvDiffMaxBytes); v != "" {
		var n int64
		if _, err := fmt.Sscan(v, &n); err == nil && n > 0 {
			return n
		}
	}
	return defaultDiffMaxBytes
}

// DiffFiles runs `git <sub> --text --no-textconv <args>` in dir and parses the
// added lines as the output streams in. --text makes git read files it thinks
// are binary, and --no-textconv stops a configured filter from rewriting the
// text, so neither can hide a pasted note. Every failure (git error, killed
// run, cancelled context, diff over the limit) is returned as an error so the
// caller can fail closed.
func DiffFiles(ctx context.Context, dir, sub string, args ...string) ([]File, error) {
	full := append([]string{"-c", "core.quotepath=off", sub, "--text", "--no-textconv"}, args...)
	st, err := git.Start(ctx, dir, full...)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	dp := &diffParser{max: DiffMaxBytes()}
	if perr := st.Lines(func(line []byte) error { return dp.feed(string(line)) }); perr != nil {
		return nil, perr
	}
	if werr := st.Wait(); werr != nil {
		return nil, werr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return dp.done(), nil
}

// ParseDiffStream is ParseDiff for a reader. It returns ErrDiffTooLarge when
// the input is longer than max bytes.
func ParseDiffStream(r io.Reader, max int64) ([]File, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	dp := &diffParser{max: max}
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			if ferr := dp.feed(strings.TrimSuffix(line, "\n")); ferr != nil {
				return nil, ferr
			}
		}
		if err == io.EOF {
			return dp.done(), nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// diffParser collects the added text per file, one line at a time.
type diffParser struct {
	max    int64
	read   int64
	files  []File
	cur    *File
	b      strings.Builder
	inHunk bool
	next   int
}

func (d *diffParser) flush() {
	if d.cur != nil && d.cur.Path != "" && d.b.Len() > 0 {
		d.cur.Added = d.b.String()
		d.files = append(d.files, *d.cur)
	}
	d.cur = nil
	d.b.Reset()
}

func (d *diffParser) feed(line string) error {
	d.read += int64(len(line)) + 1
	if d.read > d.max {
		return ErrDiffTooLarge
	}
	switch {
	case strings.HasPrefix(line, "diff --git "):
		d.flush()
		d.cur, d.inHunk = &File{}, false
	case d.cur == nil:
	case !d.inHunk && strings.HasPrefix(line, "+++ "):
		p := strings.TrimRight(strings.TrimPrefix(line, "+++ "), "\t")
		d.cur.Path = strings.TrimPrefix(p, "b/")
		if p == "/dev/null" {
			d.cur.Path = ""
		}
	case strings.HasPrefix(line, "@@"):
		d.inHunk = true
		d.next = hunkStart(line)
	case d.inHunk && strings.HasPrefix(line, "+"):
		d.b.WriteString(line[1:])
		d.b.WriteByte('\n')
		d.cur.Lines = append(d.cur.Lines, d.next)
		d.next++
	case d.inHunk && strings.HasPrefix(line, " "):
		d.next++
	}
	return nil
}

func (d *diffParser) done() []File {
	d.flush()
	return d.files
}
