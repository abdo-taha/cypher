package github

import "testing"

func TestAcceptanceCriteria(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"plain prose", "Acceptance criteria might include tests.", ""},
		{"nested headings", "## Acceptance Criteria:\r\n- works\r\n### Edge case\r\n- retry\r\n## Notes\r\nignore", "- works\r\n### Edge case\r\n- retry"},
		{"code example", "```md\n## Acceptance criteria\nignore\n```\n# acceptance criteria\nkeep", "keep"},
		{"code in criteria", "## Acceptance criteria\n~~~\n# sample\n~~~\ntext\n# end", "~~~\n# sample\n~~~\ntext"},
		{"empty", "## Acceptance Criteria\n## Next", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := acceptanceCriteria(tc.body); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
