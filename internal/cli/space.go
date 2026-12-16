package cli

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/space"
)

func init() { commands["space"] = cmdSpace }

const spaceUsage = "usage: git incognito space <create|add|rm|seal|open|list|doctor|keygen> ..."

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

// parseInterleaved lets flags follow positional arguments, so
// `space create team --recipient age1...` works.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func cmdSpace(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(spaceUsage)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "keygen":
		return spaceKeygen(c, rest)
	case "create", "add", "rm", "seal", "open", "list", "doctor":
	default:
		return errors.New(spaceUsage)
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	ts, err := targets(c, reg, false)
	if err != nil {
		return err
	}
	p := ts[0]
	if err := checkEntry(p); err != nil {
		return err
	}
	notes := filepath.Join(p.Path, ".incognito")
	switch sub {
	case "create":
		return spaceCreate(c, notes, rest)
	case "add", "rm":
		return spaceRecipient(c, notes, sub, rest)
	case "seal":
		return spaceSeal(c, notes, rest)
	case "open":
		return spaceOpen(c, notes, rest)
	case "list":
		return spaceList(c, notes)
	}
	return spaceDoctor(c, notes)
}

func spaceKeygen(c *Ctx, args []string) error {
	fs := c.flags("space keygen")
	path := fs.String("out", space.DefaultKeyPath(), "where to write the age identity")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pub, err := space.GenerateKey(*path)
	if err != nil {
		return err
	}
	c.Emit(map[string]string{"identity": *path, "recipient": pub},
		fmt.Sprintf("wrote %s (keep it private, back it up)\nrecipient: %s", *path, pub))
	return nil
}

func oneName(fs *flag.FlagSet, args []string, want int) ([]string, error) {
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != want {
		return nil, fmt.Errorf("expected %d argument(s), got %d", want, len(pos))
	}
	return pos, nil
}

func spaceCreate(c *Ctx, notes string, args []string) error {
	fs := c.flags("space create")
	var rec listFlag
	fs.Var(&rec, "recipient", "age1... or ssh public key (repeatable)")
	key := fs.String("identity", space.DefaultKeyPath(), "your age identity, its public key becomes the owner")
	pos, err := oneName(fs, args, 1)
	if err != nil {
		return err
	}
	s, err := space.New(notes, pos[0])
	if err != nil {
		return err
	}
	owner, _ := space.OwnerFromKey(*key)
	m, err := space.Create(s, space.CreateOptions{Recipients: rec, Owner: owner})
	if err != nil {
		return err
	}
	c.Emit(map[string]any{"name": m.Name, "recipients": len(m.Recipients), "folder": s.ClearDir()},
		fmt.Sprintf("created space %s with %d recipient(s)\nwrite notes in %s, then: git incognito space seal %s", m.Name, len(m.Recipients), s.ClearDir(), m.Name))
	return nil
}

func spaceRecipient(c *Ctx, notes, sub string, args []string) error {
	pos, err := oneName(c.flags("space "+sub), args, 2)
	if err != nil {
		return err
	}
	s, err := space.New(notes, pos[0])
	if err != nil {
		return err
	}
	if sub == "add" {
		m, changed, err := space.AddRecipient(s, pos[1])
		if err != nil {
			return err
		}
		c.Emit(map[string]any{"name": m.Name, "recipients": len(m.Recipients), "changed": changed},
			fmt.Sprintf("space %s has %d recipient(s); run: git incognito space seal %s", m.Name, len(m.Recipients), m.Name))
		return nil
	}
	m, res, err := space.RemoveRecipient(s, pos[1])
	if err != nil {
		return err
	}
	c.Emit(map[string]any{"name": m.Name, "recipients": len(m.Recipients), "sealed": res.Sealed},
		fmt.Sprintf("removed; re-sealed %d file(s). Ciphertext already pulled by that key stays readable to it, rotate any secrets it saw.", res.Sealed))
	return nil
}

func spaceSeal(c *Ctx, notes string, args []string) error {
	pos, err := oneName(c.flags("space seal"), args, 1)
	if err != nil {
		return err
	}
	s, err := space.New(notes, pos[0])
	if err != nil {
		return err
	}
	res, err := space.Seal(s)
	if err != nil {
		return err
	}
	c.Emit(res, fmt.Sprintf("sealed %d, unchanged %d, removed %d, skipped %d (symlinks or odd files)", res.Sealed, res.Unchanged, res.Removed, res.Skipped))
	return nil
}

func spaceOpen(c *Ctx, notes string, args []string) error {
	fs := c.flags("space open")
	id := fs.String("identity", space.DefaultKeyPath(), "age identity or unencrypted ssh private key")
	pos, err := oneName(fs, args, 1)
	if err != nil {
		return err
	}
	s, err := space.New(notes, pos[0])
	if err != nil {
		return err
	}
	res, err := space.Open(s, *id)
	if err != nil {
		return err
	}
	c.Emit(res, fmt.Sprintf("opened %d file(s) into %s, skipped %d", res.Opened, s.ClearDir(), res.Skipped))
	return nil
}

func spaceList(c *Ctx, notes string) error {
	infos, err := space.List(notes)
	if err != nil {
		return err
	}
	if c.JSON {
		c.Emit(infos, "")
		return nil
	}
	if len(infos) == 0 {
		fmt.Fprintln(c.Out, "no spaces")
		return nil
	}
	for _, i := range infos {
		state := "sealed only"
		switch {
		case i.Open && i.Sealed:
			state = "open and sealed"
		case i.Open:
			state = "open, not sealed yet"
		}
		fmt.Fprintf(c.Out, "%s  %d recipient(s)  %d sealed file(s)  %s\n", i.Name, i.Recipients, i.Files, state)
	}
	return nil
}

func spaceDoctor(c *Ctx, notes string) error {
	cs := space.Doctor(notes)
	bad := 0
	var sb strings.Builder
	for _, ck := range cs {
		mark := "ok  "
		if !ck.OK {
			mark = "FAIL"
			bad++
		}
		sb.WriteString(mark + " " + ck.Name)
		if !ck.OK && ck.Detail != "" {
			sb.WriteString(": " + ck.Detail)
		}
		sb.WriteString("\n")
	}
	c.Emit(map[string]any{"ok": bad == 0, "checks": cs}, strings.TrimRight(sb.String(), "\n"))
	if bad > 0 {
		return quietExit{ExitUnsafe}
	}
	return nil
}
