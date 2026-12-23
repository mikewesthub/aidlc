package scaffold

import (
	"strings"
	"testing"
)

func TestSkillFrontmatter(t *testing.T) {
	for _, tc := range []struct {
		name, description, quoted string
	}{
		{"true", "null", `"null"`},
		{"123", `Use for C:\src #1: "tests"`, `"Use for C:\\src #1: \"tests\""`},
		{strings.Repeat("a", 64), strings.Repeat("é", 1024), `"` + strings.Repeat("é", 1024) + `"`},
	} {
		r := Request{Kind: "skill", Name: tc.name, Description: tc.description}
		if _, err := r.Path(); err != nil {
			t.Fatal(err)
		}
		content, err := r.Render()
		if err != nil {
			t.Fatal(err)
		}
		want := "---\nname: \"" + tc.name + "\"\ndescription: " + tc.quoted + "\n---\n\n# " + tc.name + "\n"
		if !strings.HasPrefix(string(content), want) {
			t.Errorf("unexpected skill frontmatter:\n%s", content)
		}
	}
}
