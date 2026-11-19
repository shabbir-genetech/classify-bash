package engine

// Flag inventory for exec-path audits (FUTURE-WORK §9, item 2).
//
// An audit must walk the spec data per subcommand, never sample invocations:
// `git --textconv` was missed because it was tested on `git log`, where it is not
// whitelisted, while it was whitelisted on `cat-file` and `grep`. This prints
// every (command path, flag) pair with what the matcher will do with it, so the
// question "what IS this value?" can be asked of each row in turn.
//
// Usage (from `nix develop`):
//
//	FLAG_INVENTORY=- go test -run TestFlagInventory ./internal/engine/   # stdout
//	FLAG_INVENTORY=/tmp/flags.tsv go test -run TestFlagInventory ./internal/engine/
//
// Columns (tab-separated): path, kind, flag, arity, guard, look.
//   - kind "flag" rows: arity is takes-arg / optional-arg / bool (+dash-value);
//     guard names a Value or Program check on the value, if any.
//   - kind "positional" rows (one per leaf spec): arity says whether any
//     positional is accepted; guard names a Positional or Program check and
//     ArgvDataSafe.
//   - look marks a name §9 says to read closely (program, host or file shaped).
//     It is a reading aid, not a verdict: `--filter` on `docker ps` is data.
//
// Skips when FLAG_INVENTORY is unset, so `go test ./...` is unaffected.

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"testing"
)

var lookNames = []string{
	"tool", "exec", "pager", "editor", "program", "expr", "eval", "filter", "command",
	"textconv", "config", "host", "url", "remote", "server", "socket", "context",
	"output", "file", "apply", "script", "shell", "cmd", "hook", "plugin",
}

func lookFor(name string) string {
	var hits []string
	for _, n := range lookNames {
		if name != "" && strings.Contains(name, n) {
			hits = append(hits, n)
		}
	}
	return strings.Join(hits, ",")
}

func styleName(s flagStyle) string {
	switch s {
	case styleGNU:
		return "gnu"
	case styleFind:
		return "find"
	case styleWrapper:
		return "wrapper"
	case styleAwk:
		return "awk"
	case styleXargs:
		return "xargs"
	}
	return fmt.Sprintf("style(%d)", s)
}

// inventoryRows walks spec under path and appends one row per flag, plus one
// positional row per leaf.
func inventoryRows(path string, spec *commandSpec, rows [][]string) [][]string {
	where := path + " [" + styleName(spec.Style) + "]"
	for _, f := range spec.Flags {
		name := strings.TrimSpace(strings.Join([]string{dashed("-", f.Short), dashed("--", f.Long)}, " "))
		arity := "bool"
		switch {
		case f.TakesArg:
			arity = "takes-arg"
		case f.OptionalArg:
			arity = "optional-arg"
		}
		if f.DashValueOK {
			arity += "+dash-value"
		}
		var guard []string
		if f.Value != nil {
			guard = append(guard, "Value")
		}
		if f.Program {
			guard = append(guard, "Program")
		}
		rows = append(rows, []string{where, "flag", name, arity, strings.Join(guard, ","), lookFor(f.Short + " " + f.Long)})
	}
	if len(spec.Subcommands) == 0 {
		arity := "none"
		if spec.AllowAnyPositional {
			arity = "any"
		}
		var guard []string
		if spec.Positional != nil {
			guard = append(guard, "Positional")
		}
		if spec.Program != nil {
			guard = append(guard, "Program")
		}
		if spec.ArgvDataSafe {
			guard = append(guard, "ArgvDataSafe")
		}
		rows = append(rows, []string{where, "positional", "", arity, strings.Join(guard, ","), ""})
	}
	subs := make([]string, 0, len(spec.Subcommands))
	for s := range spec.Subcommands {
		subs = append(subs, s)
	}
	sort.Strings(subs)
	for _, s := range subs {
		rows = inventoryRows(path+" "+s, spec.Subcommands[s], rows)
	}
	return rows
}

func dashed(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

func TestFlagInventory(t *testing.T) {
	dest := os.Getenv("FLAG_INVENTORY")
	if dest == "" {
		t.Skip("set FLAG_INVENTORY=<file> (or -) to print the flag inventory")
	}
	names := make([]string, 0, len(safeCommands))
	for n := range safeCommands {
		names = append(names, n)
	}
	sort.Strings(names)
	var rows [][]string
	for _, n := range names {
		rows = inventoryRows(n, safeCommands[n], rows)
	}

	var w io.Writer = os.Stdout
	if dest != "-" {
		f, err := os.Create(dest)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		w = f
	}
	fmt.Fprintln(w, "path\tkind\tflag\tarity\tguard\tlook")
	var flags, takes, looks int
	for _, r := range rows {
		fmt.Fprintln(w, strings.Join(r, "\t"))
		if r[1] == "flag" {
			flags++
			if strings.HasPrefix(r[3], "takes-arg") || strings.HasPrefix(r[3], "optional-arg") {
				takes++
			}
			if r[5] != "" {
				looks++
			}
		}
	}
	t.Logf("%d commands, %d flag rows (%d take a value), %d marked look", len(names), flags, takes, looks)
}
