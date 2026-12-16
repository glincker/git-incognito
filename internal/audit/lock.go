package audit

import (
	"context"

	"github.com/glincker/git-incognito/internal/fsx"
)

// lock takes the cross-process lock on path and returns the release func.
func lock(path string) (func(), error) {
	l, err := fsx.Acquire(context.Background(), path)
	if err != nil {
		return nil, err
	}
	return func() { _ = l.Unlock() }, nil
}
