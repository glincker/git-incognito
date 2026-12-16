package incognito_test

import (
	"context"
	"errors"
	"testing"

	"github.com/glincker/git-incognito/pkg/incognito"
)

func TestCancelledContextReturnsContextError(t *testing.T) {
	dir := t.TempDir()
	p, err := incognito.Open(dir, incognito.WithHome(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Scan(ctx, incognito.ScanOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Scan: %v", err)
	}
	if _, err := p.Index(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Index: %v", err)
	}
}

func TestErrorCarriesKindAndMessage(t *testing.T) {
	_, err := incognito.Open("")
	var ie *incognito.Error
	if !errors.As(err, &ie) || !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("got %v", err)
	}
	if ie.Message == "" || ie.ExitCode != 0 {
		t.Fatalf("bad error %+v", ie)
	}
	if ie.Error() != "incognito: invalid input: empty path" {
		t.Fatalf("text %q", ie.Error())
	}
}
