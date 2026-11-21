// File created by Claude Opus 5.5 (claude-opus-5-5) on behalf of Tor Langballe

package zuiparts

import (
	"regexp"
	"strings"
	"testing"

	"github.com/torlangballe/zed/zutil/ztesting"
)

const testText = `Stream Settings
Set the Stream Bitrate for each input. The stream bitrate is measured every second and compared to the threshold value.
If the bitrate goes below the minimum threshold an alarm is raised and the stream is marked as degraded on the wall.
Latency is shown in the analytics view, together with jitter and packet loss for the selected streams
Thresholds can be set per channel or globally for all channels in the system settings page
Very long words follow here: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa monitoring bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb end
Stream
Bitrate`

const testContextChars = 80 // max characters in Pre+Match+Post passed to MatchText

// checkInvariants checks what must hold for every match: Index points at Match in text,
// Pre and Post are the text right before/after it, within one line and the context limits.
func checkInvariants(t *testing.T, matches []MatchedWord) {
	for _, m := range matches {
		pre := strings.TrimPrefix(m.Pre, matchEllipsis)
		post := strings.TrimSuffix(m.Post, matchEllipsis)
		ztesting.Equal(t, testText[m.Index.Min:m.Index.Max], m.Match, "Index points at Match")
		ztesting.Equal(t, strings.HasSuffix(testText[:m.Index.Min], pre), true, "Pre precedes match:", m.Pre)
		ztesting.Equal(t, strings.HasPrefix(testText[m.Index.Max:], post), true, "Post follows match:", m.Post)
		ztesting.Equal(t, pre != m.Pre, strings.TrimSpace(testText[:m.Index.Min-len(pre)]) != "", "Pre ellipsis if more before:", m.Pre)
		ztesting.Equal(t, post != m.Post, strings.TrimSpace(testText[m.Index.Max+len(post):]) != "", "Post ellipsis if more after:", m.Post)
		ztesting.Equal(t, strings.Contains(pre+post, "\n"), false, "context within one line:", m.Match)
		ztesting.LessThan(t, len([]rune(pre+post)), max(0, testContextChars-len([]rune(m.Match)))+1, "Pre+Match+Post chars:", m.Match)
		ztesting.GreaterThan(t, m.Score, 0.0, "positive score:", m.Match)
		ztesting.LessThan(t, m.Score, 1.0+1e-9, "score <= 1:", m.Match)
	}
}

func matchStrings(matches []MatchedWord) []string {
	var strs []string
	for _, m := range matches {
		strs = append(strs, m.Match)
	}
	return strs
}

func findMatch(matches []MatchedWord, match string) *MatchedWord {
	for i, m := range matches {
		if m.Match == match {
			return &matches[i]
		}
	}
	return nil
}

func TestMatchTextPhrase(t *testing.T) {
	matches := MatchText("stream bitrate", testText, testContextChars)
	checkInvariants(t, matches)

	m := findMatch(matches, "Stream Bitrate")
	if m == nil {
		t.Fatal("no phrase match for 'Stream Bitrate':", matchStrings(matches))
	}
	ztesting.Equal(t, m.Score, 1.0, "phrase score")
	ztesting.Equal(t, m.Pre, "…Set the ", "Pre")
	ztesting.Equal(t, m.Post, " for each input. The stream bitrate is measured every seco…", "Post")
	ztesting.Equal(t, m.Index.Min, strings.Index(testText, "Stream Bitrate"), "Index.Min")

	if findMatch(matches, "stream bitrate") == nil {
		t.Fatal("no case-insensitive phrase match:", matchStrings(matches))
	}
	ztesting.Equal(t, len(matches), 3, "two on one line, one across lines:", matchStrings(matches))
}

func TestMatchTextAcrossWhitespace(t *testing.T) {
	matches := MatchText("stream bitrate", testText, testContextChars)
	m := findMatch(matches, "Stream\nBitrate")
	if m == nil {
		t.Fatal("no phrase match across newline:", matchStrings(matches))
	}
	ztesting.Equal(t, m.Index.Min, strings.LastIndex(testText, "Stream\nBitrate"), "Index.Min")
	ztesting.Equal(t, m.Pre, matchEllipsis, "Pre stops at the newline before the match")
	ztesting.Equal(t, m.Post, "", "nothing after the match")

	text := "set the stream  \t bitrate here"
	matches = MatchText("  Stream   Bitrate ", text, testContextChars)
	ztesting.Equal(t, strings.Join(matchStrings(matches), "|"), strings.Join([]string{"stream  \t bitrate"}, "|"), "any whitespace run in text and searchText")
}

func TestMatchTextSingleWord(t *testing.T) {
	matches := MatchText("bitrate", testText, testContextChars)
	checkInvariants(t, matches)
	ztesting.Equal(t, len(matches), 4, "bitrate count:", matchStrings(matches))
	for _, m := range matches {
		ztesting.Equal(t, strings.ToLower(m.Match), "bitrate", "match text")
		ztesting.Equal(t, m.Score, 1.0, "score")
	}
}

func TestMatchTextPrefix(t *testing.T) {
	matches := MatchText("thresh", testText, testContextChars)
	checkInvariants(t, matches)
	ztesting.Equal(t, len(matches), 3, "thresh matches:", matchStrings(matches))
	if m := findMatch(matches, "threshold"); m != nil {
		ztesting.NearEqualF(t, m.Score, 6.0/9.0, "prefix score")
	} else {
		t.Error("no prefix match for 'threshold':", matchStrings(matches))
	}
	if m := findMatch(matches, "Thresholds"); m != nil {
		ztesting.NearEqualF(t, m.Score, 6.0/10.0, "prefix score")
	} else {
		t.Error("no prefix match for 'Thresholds':", matchStrings(matches))
	}
	// A phrase whose last word is a prefix:
	m := findMatch(MatchText("stream bit", testText, testContextChars), "Stream Bitrate")
	if m == nil {
		t.Fatal("no phrase prefix match")
	}
	ztesting.NearEqualF(t, m.Score, 10.0/14.0, "phrase prefix score")
}

func TestMatchTextShortStubWeighted(t *testing.T) {
	// Prefixes under 4 letters are weighted by length/4. Exact short words still score 1.
	text := "jitter jitt jit j"
	for _, c := range []struct {
		match, word string
		score       float64
	}{
		{"jit", "jitter", 3.0 / 6.0 * 3.0 / 4.0},
		{"jit", "jitt", 3.0 / 4.0 * 3.0 / 4.0},
		{"jit", "jit", 1},
		{"j", "jitter", 1.0 / 6.0 * 1.0 / 4.0},
		{"j", "j", 1},
	} {
		m := findMatch(MatchText(c.match, text, testContextChars), c.word)
		if m == nil {
			t.Error("no match:", c.match, c.word)
			continue
		}
		ztesting.NearEqualF(t, m.Score, c.score, "score:", c.match, c.word)
	}
}

func TestMatchTextMisspelled(t *testing.T) {
	matches := MatchText("thresold", testText, testContextChars)
	checkInvariants(t, matches)
	m := findMatch(matches, "threshold")
	if m == nil {
		t.Fatal("no fuzzy match for 'threshold':", matchStrings(matches))
	}
	ztesting.NearEqualF(t, m.Score, 0.3-1.0/8.0, "fuzzy score")
	ztesting.LessThan(t, m.Score, 0.3, "fuzzy below prefix scores")

	// The whole phrase is compared, so a misspelling in one word of a phrase matches:
	m = findMatch(MatchText("strem bitrate", testText, testContextChars), "Stream Bitrate")
	if m == nil {
		t.Fatal("no fuzzy phrase match")
	}
	ztesting.NearEqualF(t, m.Score, 0.3-1.0/13.0, "fuzzy phrase score")

	ztesting.Equal(t, len(MatchText("latncy", testText, testContextChars)), 0, "short misspelling")
}

func TestMatchTextNotMatching(t *testing.T) {
	ztesting.Equal(t, len(MatchText("hold", testText, testContextChars)), 0, "no suffix matches")
	ztesting.Equal(t, len(MatchText("bitrate stream", "the stream bitrate", testContextChars)), 0, "wrong order")
	ztesting.Equal(t, len(MatchText("packet jitter", testText, testContextChars)), 0, "words present, but not as a phrase")
	ztesting.Equal(t, strings.Join(matchStrings(MatchText("stream", "upstream streams stream", testContextChars)), "|"), "streams|stream", "only prefixes")
	ztesting.Equal(t, strings.Join(matchStrings(MatchText("udp:1234", "use udp:1234, or udp:12345", testContextChars)), "|"), "udp:1234|udp:12345", "inner punctuation is part of the word")
}

func TestMatchTextContextCharLimit(t *testing.T) {
	matches := MatchText("monitoring", testText, testContextChars)
	checkInvariants(t, matches)
	ztesting.Equal(t, len(matches), 1, "monitoring count")
	if len(matches) == 1 {
		ztesting.Equal(t, matches[0].Pre, matchEllipsis+strings.Repeat("a", (testContextChars-len("monitoring"))/2-1)+" ", "Pre cut to half of what's left after Match, with ellipsis")
		ztesting.Equal(t, matches[0].Post, " "+strings.Repeat("b", (testContextChars-len("monitoring"))/2-1)+matchEllipsis, "Post cut to half of what's left after Match, with ellipsis")
	}
}

func TestMatchTextNoMatch(t *testing.T) {
	ztesting.Equal(t, len(MatchText("zebra", testText, testContextChars)), 0, "zebra")
	ztesting.Equal(t, len(MatchText("", testText, testContextChars)), 0, "no search text")
	ztesting.Equal(t, len(MatchText(" \t\n", testText, testContextChars)), 0, "only whitespace")
	ztesting.Equal(t, len(MatchText("stream", "", testContextChars)), 0, "empty text")
}

func checkAscendingNonOverlapping(t *testing.T, matches []MatchedWord) {
	for i := 1; i < len(matches); i++ {
		ztesting.LessThan(t, matches[i-1].Index.Max, matches[i].Index.Min+1, "ascending, non-overlapping:", matches[i-1].Match, matches[i].Match)
	}
}

func TestMatchTextMultipleOccurrences(t *testing.T) {
	matches := MatchText("stream", testText, testContextChars)
	checkInvariants(t, matches)
	checkAscendingNonOverlapping(t, matches)
	var full []MatchedWord
	for _, m := range matches {
		if m.Score == 1 {
			full = append(full, m)
		}
	}
	var want []int
	for _, m := range regexp.MustCompile(`(?i)\bstream\b`).FindAllStringIndex(testText, -1) {
		want = append(want, m[0])
	}
	ztesting.Equal(t, len(full), 5, "full stream matches:", matchStrings(matches))
	ztesting.Equal(t, len(full), len(want), "one full match per occurrence")
	for i := range min(len(full), len(want)) {
		ztesting.Equal(t, full[i].Index.Min, want[i], "occurrence index:", i)
	}
	m := findMatch(matches, "streams")
	if m == nil {
		t.Fatal("no prefix match for 'streams':", matchStrings(matches))
	}
	ztesting.NearEqualF(t, m.Score, 6.0/7.0, "prefix score")
	ztesting.Equal(t, len(matches), 6, "5 full + 1 prefix")
}

func TestMatchTextAdjacentRepeats(t *testing.T) {
	text := "an alarm alarm alarm here"
	matches := MatchText("alarm", text, testContextChars)
	ztesting.Equal(t, len(matches), 3, "each repeat is its own match:", matchStrings(matches))
	checkAscendingNonOverlapping(t, matches)
	want := []struct {
		pre, post string
		index     int
	}{
		{"an ", " alarm alarm here", 3},
		{"an alarm ", " alarm here", 9},
		{"an alarm alarm ", " here", 15},
	}
	for i, m := range matches {
		if i >= len(want) {
			break
		}
		ztesting.Equal(t, m.Match, "alarm", "match", i)
		ztesting.Equal(t, m.Pre, want[i].pre, "Pre", i)
		ztesting.Equal(t, m.Post, want[i].post, "Post", i)
		ztesting.Equal(t, m.Index.Min, want[i].index, "Index.Min", i)
	}
}

func TestMatchTextRepeatedPhrase(t *testing.T) {
	text := "stream bitrate stream bitrate\nthe stream bitrate again"
	matches := MatchText("stream bitrate", text, testContextChars)
	ztesting.Equal(t, strings.Join(matchStrings(matches), "|"), strings.Join([]string{"stream bitrate", "stream bitrate", "stream bitrate"}, "|"), "phrase repeats")
	checkAscendingNonOverlapping(t, matches)
	if len(matches) == 3 {
		ztesting.Equal(t, matches[1].Pre, "stream bitrate ", "second phrase Pre")
		ztesting.Equal(t, matches[1].Post, matchEllipsis, "second phrase Post stops at newline, with ellipsis for next line")
		ztesting.Equal(t, matches[2].Pre, matchEllipsis+"the ", "third phrase Pre stops at newline, with ellipsis for previous line")
	}
}

func TestMatchTextPunctuation(t *testing.T) {
	text := "See (Stream Bitrate). Then: bitrate, \"alarm\"! -- done"
	matches := MatchText("stream bitrate", text, testContextChars)
	ztesting.Equal(t, len(matches), 1, "matches:", matchStrings(matches))
	if len(matches) == 1 {
		m := matches[0]
		ztesting.Equal(t, m.Match, "Stream Bitrate", "phrase inside brackets")
		ztesting.Equal(t, m.Pre, "See (", "Pre keeps punctuation")
		ztesting.Equal(t, m.Post, `). Then: bitrate, "alarm"! -- done`, "Post keeps punctuation")
		ztesting.Equal(t, text[m.Index.Min:m.Index.Max], m.Match, "Index")
	}
	ztesting.Equal(t, strings.Join(matchStrings(MatchText("alarm", text, testContextChars)), "|"), "alarm", "quotes trimmed from text")
	ztesting.Equal(t, strings.Join(matchStrings(MatchText(`"alarm"`, text, testContextChars)), "|"), "alarm", "quotes trimmed from searchText")
	ztesting.Equal(t, strings.Join(matchStrings(MatchText("bitrate).", text, testContextChars)), "|"), "Bitrate|bitrate", "punctuation trimmed from searchText")
}

func TestMatchTextNonASCII(t *testing.T) {
	text := "Støyen på kanalen er høy. Strøm og STØY. Strømmåling"
	matches := MatchText("støy", text, testContextChars)
	ztesting.Equal(t, strings.Join(matchStrings(matches), "|"), "Støyen|STØY", "case-insensitive non-ASCII")
	if len(matches) == 2 {
		ztesting.NearEqualF(t, matches[0].Score, 4.0/6.0, "prefix score in letters (bytes would give 5/7)")
		ztesting.Equal(t, matches[1].Score, 1.0, "full score")
	}
	ztesting.Equal(t, strings.Join(matchStrings(MatchText("på kanalen", text, testContextChars)), "|"), "på kanalen", "phrase with non-ASCII")

	// Misspelling: "strømmålimg" is 1 edit from "strømmåling", 11 letters (bytes would give 1/13).
	m := findMatch(MatchText("strømmålimg", text, testContextChars), "Strømmåling")
	if m == nil {
		t.Fatal("no fuzzy match for 'Strømmåling'")
	}
	ztesting.NearEqualF(t, m.Score, 0.3-1.0/11.0, "fuzzy score in letters")
}

func TestFragmentsScore(t *testing.T) {
	item := func(scores ...float64) *SearchItem {
		s := &SearchItem{}
		for _, sc := range scores {
			s.Fragments = append(s.Fragments, MatchedWord{Score: sc})
		}
		return s
	}
	ztesting.Equal(t, item().FragmentsScore(), 0.0, "no fragments")
	ztesting.NearEqualF(t, item(0.4).FragmentsScore(), 0.4, "single fragment")
	ztesting.NearEqualF(t, item(0.5, 0.5).FragmentsScore(), 0.75, "two halves")
	ztesting.NearEqualF(t, item(1.0/3, 1.0/3, 1.0/3).FragmentsScore(), 1-8.0/27, "three thirds")
	ztesting.NearEqualF(t, item(1, 0.2).FragmentsScore(), 1.0, "phrase match stays 1")
	ztesting.LessThan(t, item(0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3).FragmentsScore(), 1.0, "never above 1")
	ztesting.GreaterThan(t, item(0.5, 0.1).FragmentsScore(), item(0.5).FragmentsScore(), "extra fragment raises score")

	// From real MatchText results: found scores 1, not found 0.
	ztesting.Equal(t, (&SearchItem{Fragments: MatchText("stream bitrate", testText, testContextChars)}).FragmentsScore(), 1.0, "found")
	ztesting.Equal(t, (&SearchItem{Fragments: MatchText("stream bitrate", "audio levels", testContextChars)}).FragmentsScore(), 0.0, "not found")
}

func TestFragmentsScoreRanking(t *testing.T) {
	// Items for search "stream bitrate", listed in the order they should rank, best first.
	texts := []string{
		"Set the stream bitrate here", // whole phrase
		"Stream bitrates",             // prefix
		"Strem bitrate",               // misspelled
	}
	var prev float64 = 2
	for _, text := range texts {
		score := (&SearchItem{Fragments: MatchText("stream bitrate", text, testContextChars)}).FragmentsScore()
		ztesting.GreaterThan(t, score, 0.0, "has a score:", text)
		ztesting.LessThan(t, score, prev, "ranks below previous:", text, score)
		prev = score
	}
	ztesting.Equal(t, (&SearchItem{Fragments: MatchText("stream bitrate", "The bitrate of each stream", testContextChars)}).FragmentsScore(), 0.0, "words not as a phrase")
}

func TestCalculateScore(t *testing.T) {
	// leaf and node build items bottom-up, calling CalculateScore as each is finished, like a recursive builder would.
	leaf := func(scores ...float64) *SearchItem {
		s := &SearchItem{}
		for _, sc := range scores {
			s.Fragments = append(s.Fragments, MatchedWord{Score: sc})
		}
		s.CalculateScore()
		return s
	}
	node := func(own *SearchItem, children ...*SearchItem) *SearchItem {
		own.Children = children
		own.CalculateScore()
		return own
	}
	ztesting.Equal(t, leaf().Score, 0.0, "empty item")
	ztesting.NearEqualF(t, leaf(0.4).Score, 0.4, "no children is FragmentsScore")
	ztesting.NearEqualF(t, node(leaf(0.5), leaf(0.5)).Score, 0.75, "own and one child")
	ztesting.NearEqualF(t, node(leaf(), leaf(0.5), leaf(0.5)).Score, 0.75, "parent without own fragments")
	ztesting.NearEqualF(t, node(leaf(), node(leaf(), leaf(0.5))).Score, 0.5, "grandchild")

	// Same scores spread over own fragments and children give the same total.
	tree := node(leaf(0.3), leaf(0.2), node(leaf(), leaf(0.6)))
	ztesting.NearEqualF(t, tree.Score, leaf(0.3, 0.2, 0.6).Score, "tree equals flat")

	ztesting.NearEqualF(t, node(leaf(), leaf(1), leaf(0.1)).Score, 1.0, "phrase in child gives 1")
	var many []*SearchItem
	for range 20 {
		many = append(many, leaf(0.5))
	}
	ztesting.LessThan(t, node(leaf(), many...).Score, 1.0+1e-9, "never above 1")

	// Not recursive: uses the child's Score as set, without recalculating it.
	child := &SearchItem{Fragments: []MatchedWord{{Score: 0.9}}, Score: 0.5}
	ztesting.NearEqualF(t, node(leaf(), child).Score, 0.5, "uses child's Score, not its fragments")
	unscored := &SearchItem{Fragments: []MatchedWord{{Score: 0.9}}}
	ztesting.Equal(t, node(leaf(), unscored).Score, 0.0, "unscored child counts as 0")
}
