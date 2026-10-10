package imports

import "testing"

func TestWikiToMarkdown(t *testing.T) {
	cases := []struct{ in, want string }{
		{"h2. Steps", "## Steps"},
		{"This is *bold* and _italic_ text", "This is **bold** and *italic* text"},
		{"Use {{git status}} here", "Use `git status` here"},
		{"* one\n** two\n* three", "- one\n  - two\n- three"},
		{"# first\n# second", "1. first\n1. second"},
		{"See [the docs|https://example.com/docs] now", "See [the docs](https://example.com/docs) now"},
		{"{code:java}\nint x = *2*;\n{code}", "```java\nint x = *2*;\n```"},
		{"{quote}\nwise words\n{quote}", "> wise words"},
		{"||Name||Role||\n|Ann|Dev|", "| Name | Role |\n| --- | --- |\n| Ann | Dev |"},
		{"plain text, 2*3 stays", "plain text, 2*3 stays"},
		{"", ""},
	}
	for _, c := range cases {
		if got := WikiToMarkdown(c.in); got != c.want {
			t.Errorf("WikiToMarkdown(%q)\n got: %q\nwant: %q", c.in, got, c.want)
		}
	}
}
