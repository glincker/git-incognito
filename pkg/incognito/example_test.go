package incognito_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/glincker/git-incognito/pkg/incognito"
)

// Scan a repository for secrets in agent files. A plain folder works for the
// file scan, so the example needs no linked project.
func ExampleProject_Scan() {
	dir, _ := os.MkdirTemp("", "incognito-example")
	defer os.RemoveAll(dir)
	_ = os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("Use the staging database.\n"), 0o600)

	p, err := incognito.Open(dir, incognito.WithHome(filepath.Join(dir, ".home")))
	if err != nil {
		fmt.Println(err)
		return
	}
	rep, err := p.Scan(context.Background(), incognito.ScanOptions{})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("ok:", rep.OK, "findings:", len(rep.Findings))
	// Output: ok: true findings: 0
}

// Errors are sentinels, so callers can branch on them.
func ExampleProject_Status() {
	dir, _ := os.MkdirTemp("", "incognito-example")
	defer os.RemoveAll(dir)
	p, _ := incognito.Open(dir, incognito.WithHome(filepath.Join(dir, ".home")))
	_, err := p.Status(context.Background())
	fmt.Println(err != nil)
	// Output: true
}
