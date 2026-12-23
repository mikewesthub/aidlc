package scaffold

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Request struct {
	Kind        string
	Name        string
	Description string
	Format      string
}

var slug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (r Request) Path() (string, error) {
	if r.Kind == "instructions" {
		switch r.Format {
		case "copilot":
			return filepath.Join(".github", "copilot-instructions.md"), nil
		case "agents":
			return "AGENTS.md", nil
		default:
			return "", fmt.Errorf("expected --format copilot or agents, got %q", r.Format)
		}
	}
	if len(r.Name) > 64 || !slug.MatchString(r.Name) {
		return "", fmt.Errorf("%s name required: use 1-64 lowercase ASCII letters or digits separated by single hyphens", r.Kind)
	}
	if r.Kind == "agent" || r.Kind == "skill" {
		if !utf8.ValidString(r.Description) || strings.TrimSpace(r.Description) == "" || strings.ContainsAny(r.Description, "\r\n\u0085\u2028\u2029") {
			return "", fmt.Errorf("description must be a nonempty, single line of UTF-8 text")
		}
	}
	switch r.Kind {
	case "agent":
		return filepath.Join(".github", "agents", r.Name+".agent.md"), nil
	case "skill":
		if utf8.RuneCountInString(r.Description) > 1024 {
			return "", fmt.Errorf("skill description cannot exceed 1024 characters")
		}
		return filepath.Join(".github", "skills", r.Name, "SKILL.md"), nil
	case "workflow":
		return filepath.Join(".github", "workflows", r.Name+".md"), nil
	default:
		return "", fmt.Errorf("unknown type %q", r.Kind)
	}
}
