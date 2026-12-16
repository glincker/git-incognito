package git

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
)

const defaultMaxRecord = 16 << 20

// maxRecord bounds one record. GITINCOGNITO_GIT_MAX_RECORD_BYTES overrides it.
func maxRecord() int {
	if v := os.Getenv("GITINCOGNITO_GIT_MAX_RECORD_BYTES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return defaultMaxRecord
}

// Stream is a running git process whose stdout is read incrementally.
type Stream struct {
	cmdWait func() error
	cancel  context.CancelFunc
	r       io.Reader
	errb    *capBuffer
	args    []string
	once    sync.Once
	err     error
}

// Start launches git and returns a Stream. The caller must call Close.
// The default timeout does not apply: bound the stream with ctx.
func Start(ctx context.Context, dir string, args ...string) (*Stream, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := command(ctx, dir, args)
	errb := &capBuffer{}
	cmd.Stderr = errb
	pr, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, &Error{Args: args, Err: err}
	}
	return &Stream{cmdWait: cmd.Wait, cancel: cancel, r: pr, errb: errb, args: args}, nil
}

// Records calls fn for each delim terminated record (use '\n' or 0). The slice
// is only valid during the call. Memory stays bounded by the largest record.
func (s *Stream) Records(delim byte, fn func(rec []byte) error) error {
	sc := bufio.NewScanner(s.r)
	sc.Buffer(make([]byte, 0, 64<<10), maxRecord())
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexByte(data, delim); i >= 0 {
			return i + 1, data[:i], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for sc.Scan() {
		if err := fn(sc.Bytes()); err != nil {
			return err
		}
	}
	return sc.Err()
}

// Lines is Records with a newline delimiter.
func (s *Stream) Lines(fn func(line []byte) error) error { return s.Records('\n', fn) }

// Close kills the process if it is still running and releases its resources.
// It is safe to call after Wait. The exit status of a killed process is dropped.
func (s *Stream) Close() error {
	s.cancel()
	s.finish()
	return nil
}

// Wait drains the remaining output, then returns the exit status.
func (s *Stream) Wait() error {
	_, _ = io.Copy(io.Discard, s.r)
	err := s.finish()
	s.cancel()
	if err != nil {
		return &Error{Args: s.args, Out: strings.TrimSpace(s.errb.b.String()), Err: err}
	}
	return nil
}

func (s *Stream) finish() error {
	s.once.Do(func() { s.err = s.cmdWait() })
	return s.err
}
