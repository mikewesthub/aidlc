package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"aidlc-cli/internal/scaffold"
)

const usage = `Usage:
  aidlc new agent <name> [--description TEXT] [options]
  aidlc new skill <name> [--description TEXT] [options]
  aidlc new instructions [--format copilot|agents] [options]
  aidlc new workflow <name> [options]

Use lowercase ASCII letters, digits and single hyphens for names (1-64 characters).
Instructions default to .github/copilot-instructions.md. Use --format agents for AGENTS.md.

Options:
  --dir PATH   Existing project directory (default: current directory)
  --dry-run    Preview Markdown on stdout without writing anything
  --help       Show this help

Examples:
  aidlc new agent reviewer --description "Review changes for correctness"
  aidlc new skill check-build --dry-run
  aidlc new workflow repo-summary --dir ./project
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func wantsHelp(args []string) bool {
	return len(args) == 1 && (args[0] == "--help" || args[0] == "-h")
}

func run(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) || (len(args) > 0 && args[0] == "new" && wantsHelp(args[1:])) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if len(args) < 2 || args[0] != "new" {
		fmt.Fprint(stderr, usage)
		return 2
	}

	req := scaffold.Request{Kind: args[1]}
	args = args[2:]
	flags := flag.NewFlagSet(req.Kind, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "")
	dryRun := flags.Bool("dry-run", false, "")
	switch req.Kind {
	case "agent", "skill", "workflow":
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			req.Name, args = args[0], args[1:]
		}
		if req.Kind != "workflow" {
			description := "Use for project requests related to " + strings.ReplaceAll(req.Name, "-", " ") + "."
			flags.StringVar(&req.Description, "description", description, "")
		}
	case "instructions":
		flags.StringVar(&req.Format, "format", "copilot", "")
	default:
		fmt.Fprintf(stderr, "Unknown type %q. See aidlc --help.\n", req.Kind)
		return 2
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usage)
		return 0
	} else if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "Unexpected argument %q. Place names before flags.\n", flags.Arg(0))
		return 2
	}

	path, err := req.Path()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	content, err := req.Render()
	if err == nil {
		err = scaffold.Create(*dir, path, content, *dryRun)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if *dryRun {
		fmt.Fprintln(stderr, filepath.Join(*dir, path))
		_, err = stdout.Write(content)
	} else {
		_, err = fmt.Fprintln(stdout, "Created", filepath.Join(*dir, path))
		if err == nil && req.Kind == "workflow" {
			_, err = fmt.Fprintf(stdout, "From the project root, run gh aw compile %s, then review and commit the .md and .lock.yml files.\n", req.Name)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
