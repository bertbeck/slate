package imports

import (
	"regexp"
	"strings"
)

var (
	reHeading   = regexp.MustCompile(`^h([1-6])\.\s+(.*)$`)
	reBold      = regexp.MustCompile(`(^|[\s(])\*([^\s*][^*\n]*?[^\s*]|[^\s*])\*($|[\s).,;:!?])`)
	reItalic    = regexp.MustCompile(`(^|[\s(])_([^\s_][^_\n]*?[^\s_]|[^\s_])_($|[\s).,;:!?])`)
	reMono      = regexp.MustCompile(`\{\{(.+?)\}\}`)
	reLink      = regexp.MustCompile(`\[([^\]|]+)\|(https?://[^\]|]+)(?:\|[^\]]*)?\]`)
	reBareLink  = regexp.MustCompile(`\[(https?://[^\]\s|]+)\]`)
	reImage     = regexp.MustCompile(`!([^!\s|]+\.(?:png|jpe?g|gif|webp))(?:\|[^!]*)?!`)
	reColor     = regexp.MustCompile(`\{color(?::[^}]*)?\}`)
	reCodeBlock = regexp.MustCompile(`(?s)\{code(?::([A-Za-z0-9]+))?\}(.*?)\{code\}`)
	reNoFormat  = regexp.MustCompile(`(?s)\{noformat\}(.*?)\{noformat\}`)
	reQuote     = regexp.MustCompile(`(?s)\{quote\}(.*?)\{quote\}`)
	reBullet    = regexp.MustCompile(`^(\*+)\s+(.*)$`)
	reNumbered  = regexp.MustCompile(`^(#+)\s+(.*)$`)
	reStrike    = regexp.MustCompile(`(^|\s)-([^\s-][^-\n]*?[^\s-])-($|\s)`)
)

// WikiToMarkdown converts the common subset of Jira wiki markup to Markdown.
// Anything it does not understand is left as plain text.
func WikiToMarkdown(in string) string {
	if strings.TrimSpace(in) == "" {
		return ""
	}
	s := strings.ReplaceAll(in, "\r\n", "\n")

	// Protect code blocks first so their content is never rewritten.
	var blocks []string
	stash := func(text string) string {
		blocks = append(blocks, text)
		return "\x00BLOCK" + string(rune('A'+len(blocks)-1)) + "\x00"
	}
	s = reCodeBlock.ReplaceAllStringFunc(s, func(m string) string {
		g := reCodeBlock.FindStringSubmatch(m)
		return stash("```" + g[1] + "\n" + strings.Trim(g[2], "\n") + "\n```")
	})
	s = reNoFormat.ReplaceAllStringFunc(s, func(m string) string {
		g := reNoFormat.FindStringSubmatch(m)
		return stash("```\n" + strings.Trim(g[1], "\n") + "\n```")
	})
	s = reQuote.ReplaceAllStringFunc(s, func(m string) string {
		g := reQuote.FindStringSubmatch(m)
		lines := strings.Split(strings.Trim(g[1], "\n"), "\n")
		for i := range lines {
			lines[i] = "> " + lines[i]
		}
		return strings.Join(lines, "\n")
	})
	s = reColor.ReplaceAllString(s, "")
	s = reMono.ReplaceAllStringFunc(s, func(m string) string {
		return stash("`" + reMono.FindStringSubmatch(m)[1] + "`")
	})

	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		switch {
		case reHeading.MatchString(ln):
			g := reHeading.FindStringSubmatch(ln)
			ln = strings.Repeat("#", int(g[1][0]-'0')) + " " + g[2]
		case reBullet.MatchString(ln):
			g := reBullet.FindStringSubmatch(ln)
			ln = strings.Repeat("  ", len(g[1])-1) + "- " + g[2]
		case reNumbered.MatchString(ln):
			g := reNumbered.FindStringSubmatch(ln)
			ln = strings.Repeat("  ", len(g[1])-1) + "1. " + g[2]
		case strings.HasPrefix(ln, "||"):
			cells := strings.Split(strings.Trim(ln, "|"), "||")
			ln = "| " + strings.Join(trimAll(cells), " | ") + " |\n|" + strings.Repeat(" --- |", len(cells))
		case strings.HasPrefix(ln, "|"):
			cells := strings.Split(strings.Trim(ln, "|"), "|")
			ln = "| " + strings.Join(trimAll(cells), " | ") + " |"
		}
		lines[i] = ln
	}
	s = strings.Join(lines, "\n")

	s = reLink.ReplaceAllString(s, "[$1]($2)")
	s = reBareLink.ReplaceAllString(s, "<$1>")
	s = reImage.ReplaceAllString(s, "*(image: $1)*")
	s = reBold.ReplaceAllString(s, "$1**$2**$3")
	s = reItalic.ReplaceAllString(s, "$1*$2*$3")
	s = reStrike.ReplaceAllString(s, "$1~~$2~~$3")

	for i, b := range blocks {
		s = strings.ReplaceAll(s, "\x00BLOCK"+string(rune('A'+i))+"\x00", b)
	}
	return strings.TrimSpace(s)
}

func trimAll(in []string) []string {
	out := make([]string, len(in))
	for i, c := range in {
		out[i] = strings.TrimSpace(c)
	}
	return out
}
