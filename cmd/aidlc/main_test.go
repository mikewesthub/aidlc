package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func invoke(args ...string) (int, string, string) {
	var out, diagnostics bytes.Buffer
	code := run(args, &out, &diagnostics)
	return code, out.String(), diagnostics.String()
}

func TestNew(t *testing.T) {
	for _, tc := range []struct {
		args []string
		path string
		want []string
	}{
		{[]string{"agent", "reviewer", "--description", `Review: "Go" #1`},
			".github/agents/reviewer.agent.md",
			[]string{`description: "Review: \"Go\" #1"`, "tools: [read, search]", "## Boundaries"}},
		{[]string{"skill", "check-build"}, ".github/skills/check-build/SKILL.md",
			[]string{`name: "check-build"`, "description:", "## Steps"}},
		{[]string{"instructions"}, ".github/copilot-instructions.md",
			[]string{"# Project instructions", "## Build and validation"}},
		{[]string{"instructions", "--format", "agents"}, "AGENTS.md",
			[]string{"# Project instructions", "## Conventions"}},
		{[]string{"workflow", "repo-summary"}, ".github/workflows/repo-summary.md",
			[]string{"on:\n  workflow_dispatch:", "contents: read", "create-issue: false", "report-issues: false", "`noop`"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.path)
			args := append([]string{"new"}, tc.args...)
			args = append(args, "--dir", dir)
			code, preview, diag := invoke(append(args, "--dry-run")...)
			if code != 0 || strings.TrimSpace(diag) != path {
				t.Fatalf("preview: exit %d, stderr %q", code, diag)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Fatalf("expected untouched project, found %v, err %v", entries, err)
			}
			for _, want := range tc.want {
				if !strings.Contains(preview, want) {
					t.Errorf("missing %q in preview:\n%s", want, preview)
				}
			}
			code, out, diag := invoke(args...)
			if code != 0 || diag != "" || !strings.Contains(out, path) {
				t.Fatalf("create: exit %d, stdout %q, stderr %q", code, out, diag)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != preview {
				t.Fatalf("file differs from preview: %v\n%s", err, data)
			}
			if tc.args[0] == "workflow" {
				if !strings.Contains(out, "gh aw compile repo-summary") {
					t.Errorf("missing compilation instructions: %s", out)
				}
				if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
					t.Errorf("expected only workflow source, found %v, err %v", entries, err)
				}
			}
		})
	}
}

func TestExistingInstructions(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("AGENTS.md", []byte("custom instructions"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"new", "instructions", "--format", "agents"}
	for _, cmd := range [][]string{args, append(args, "--dry-run")} {
		code, out, diag := invoke(cmd...)
		if code != 1 || out != "" || !strings.Contains(diag, "already exists") {
			t.Fatalf("conflict: exit %d, stdout %q, stderr %q", code, out, diag)
		}
	}
	if data, err := os.ReadFile("AGENTS.md"); err != nil || string(data) != "custom instructions" {
		t.Fatalf("original changed: %q, err %v", data, err)
	}
}

func TestUsageErrorsDoNotWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"agent"}, {"skill", "../escape"}, {"workflow", "bad--name"},
		{"agent", "Bad"}, {"skill", strings.Repeat("x", 65)},
		{"agent", "review", "--description", " \t "},
		{"skill", "review", "--description", "line\nbreak"},
		{"skill", "review", "--description", strings.Repeat("x", 1025)},
		{"instructions", "extra"}, {"instructions", "--format", "both"},
		{"workflow", "summary", "--description", "invalid"}, {"instructions", "--force"},
	} {
		code, out, diag := invoke(append([]string{"new"}, args...)...)
		if code != 2 || out != "" || diag == "" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, diag)
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("expected untouched project, found %v, err %v", entries, err)
	}
}

func TestProjectBoundary(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "project")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(dir, ".github")); err != nil {
		t.Skipf("cannot create symlinks: %v", err)
	}
	code, _, diag := invoke("new", "agent", "reviewer", "--dir", dir)
	if code != 1 || diag == "" {
		t.Fatalf("expected an error for escaping symlink, got %d: %s", code, diag)
	}
	if _, err := os.Stat(filepath.Join(parent, "agents")); !os.IsNotExist(err) {
		t.Fatalf("unexpected directory outside the project: %v", err)
	}
}
