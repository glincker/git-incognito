package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/mcp"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["mcp"] = cmdMCP }

// mcpIn is stdin, replaceable in tests.
var mcpIn io.Reader = os.Stdin

const mcpUsage = "usage: git incognito mcp serve [--mode read-only|standard] [--project <dir>]\n" +
	"       git incognito mcp config [--client claude|cursor|generic] [--mode ...] [--project <dir>]"

func cmdMCP(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(mcpUsage)
	}
	switch args[0] {
	case "serve":
		return mcpServe(c, args[1:])
	case "config":
		return mcpConfig(c, args[1:])
	}
	return errors.New(mcpUsage)
}

func mcpServe(c *Ctx, args []string) error {
	fs := c.flags("mcp serve")
	modeFlag := fs.String("mode", string(mcp.ModeReadOnly), "read-only or standard")
	proj := fs.String("project", "", "project directory, default the current directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	mode, err := mcp.ParseMode(*modeFlag)
	if err != nil {
		return err
	}
	cwd := c.Cwd
	if *proj != "" {
		if cwd, err = filepath.Abs(*proj); err != nil {
			return err
		}
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	info := project.Detect(cwd)
	for _, p := range reg.Projects {
		if !slices.Contains(info.Candidates(), p.Path) {
			continue
		}
		if err := checkEntry(p); err != nil {
			return err
		}
		lim := mcp.LimitsFromEnv(nil)
		notes, err := mcp.OpenNotes(filepath.Join(p.Path, ".incognito"), lim)
		if err != nil {
			return err
		}
		srv := mcp.NewServer(mcp.Config{Notes: notes, Mode: mode, Backend: mcp.GitBackend(c.Home, p), Version: version, Limits: lim, Log: c.Err,
			Guard: func(rng string) (guard.Report, error) { return buildGuardReport(c, info, rng) }})
		fmt.Fprintf(c.Err, "git-incognito mcp: serving project %s in %s mode\n", p.Name, mode)
		// Stdout carries only protocol messages, so c.Out is the transport.
		return srv.Serve(mcpIn, c.Out)
	}
	return fmt.Errorf("%s is not linked, run: git incognito link", info.Root)
}

func mcpConfig(c *Ctx, args []string) error {
	fs := c.flags("mcp config")
	client := fs.String("client", "generic", "claude, cursor or generic")
	modeFlag := fs.String("mode", string(mcp.ModeReadOnly), "read-only or standard")
	proj := fs.String("project", "", "project directory to pin, default none")
	if err := fs.Parse(args); err != nil {
		return err
	}
	mode, err := mcp.ParseMode(*modeFlag)
	if err != nil {
		return err
	}
	srvArgs := []string{"mcp", "serve"}
	if mode != mcp.ModeReadOnly {
		srvArgs = append(srvArgs, "--mode", string(mode))
	}
	if *proj != "" {
		abs, err := filepath.Abs(*proj)
		if err != nil {
			return err
		}
		srvArgs = append(srvArgs, "--project", abs)
	}
	cfg, err := mcp.ClientConfig(*client, srvArgs)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	if c.JSON {
		c.Emit(cfg, "")
		return nil
	}
	fmt.Fprintln(c.Out, string(b))
	return nil
}
