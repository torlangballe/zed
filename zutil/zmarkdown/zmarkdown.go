package zmarkdown

import (
	"regexp"
	"strings"

	"github.com/torlangballe/zed/zutil/zstr"
)

const FirstHighlightAnchorID = "zhighlight" // id of the first <mark> when converting with a highlight, to scroll to it

func HeaderToAnchorID(header string) string {
	header = strings.ToLower(header)
	return zstr.ReplaceRuneFunc(header, func(r rune) string {
		if r == ' ' {
			return "-"
		}
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '_' || r == '-' {
			return string(r)
		}
		return ""
	})
}

var (
	mdFenceRegex      = regexp.MustCompile("(?m)^[ \t]*(```|~~~).*$\n?")
	mdRefDefRegex     = regexp.MustCompile(`(?m)^[ \t]*\[[^\]]+\]:[ \t]+\S+.*$\n?`)
	mdRuleRegex       = regexp.MustCompile(`(?m)^[ \t]*([-*_][ \t]*){3,}$\n?`)
	mdTableSepRegex   = regexp.MustCompile(`(?m)^[ \t]*\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$\n?`)
	mdLinePrefixRegex = regexp.MustCompile(`(?m)^[ \t]*(#{1,6}[ \t]+|>[ \t]?|[-*+][ \t]+|\d+[.)][ \t]+)`)
	mdImageRegex      = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLinkRegex       = regexp.MustCompile(`\[([^\]]*)\](\([^)]*\)|\[[^\]]*\])`)
	mdCodeRegex       = regexp.MustCompile("`+([^`]*)`+")
	mdStrongRegex     = regexp.MustCompile(`(\*\*|__)(.+?)(\*\*|__)`)
	mdStrikeRegex     = regexp.MustCompile(`~~(.+?)~~`)
	mdEmStarRegex     = regexp.MustCompile(`(^|[^\w*])\*([^*\s][^*]*)\*([^\w*]|$)`)
	mdEmUnderRegex    = regexp.MustCompile(`(^|[^\w])_([^_\s][^_]*)_([^\w]|$)`)
	mdHTMLTagRegex    = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	mdEscapeRegex     = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!|>~])")
	mdTableRowRegex   = regexp.MustCompile(`(?m)^[ \t]*\|[ \t]*(.*?)[ \t]*\|[ \t]*$`)
	mdTablePipeRegex  = regexp.MustCompile(`[ \t]*\|[ \t]*`)
)

const mdEscapeBase = 0xE000 // escaped characters are hidden as private-use runes mdEscapeBase+char while converting

// ToPlainText converts markdown to plain text for searching and showing snippets: it removes heading, quote and
// list markers, emphasis, code ticks and fences, HTML tags, rules and link targets, keeping link and image text.
// Table cells are separated by two spaces. Backslash-escaped characters are kept as is. Line breaks are kept. It is a light conversion, not a full markdown parser.
func ToPlainText(markdown string) string {
	s := mdEscapeRegex.ReplaceAllStringFunc(markdown, func(e string) string {
		return string(rune(mdEscapeBase + int(e[1])))
	})
	s = mdFenceRegex.ReplaceAllString(s, "")
	s = mdRefDefRegex.ReplaceAllString(s, "")
	s = mdTableSepRegex.ReplaceAllString(s, "")
	s = mdRuleRegex.ReplaceAllString(s, "")
	s = mdLinePrefixRegex.ReplaceAllString(s, "")
	s = mdImageRegex.ReplaceAllString(s, "$1")
	s = mdLinkRegex.ReplaceAllString(s, "$1")
	s = mdCodeRegex.ReplaceAllString(s, "$1")
	s = mdStrongRegex.ReplaceAllString(s, "$2")
	s = mdStrikeRegex.ReplaceAllString(s, "$1")
	s = mdEmStarRegex.ReplaceAllString(s, "$1$2$3")
	s = mdEmUnderRegex.ReplaceAllString(s, "$1$2$3")
	s = mdHTMLTagRegex.ReplaceAllString(s, "")
	s = mdTableRowRegex.ReplaceAllString(s, "$1")
	s = mdTablePipeRegex.ReplaceAllString(s, "  ")
	s = strings.Map(func(r rune) rune {
		if r >= mdEscapeBase && r < mdEscapeBase+128 {
			return r - mdEscapeBase
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
