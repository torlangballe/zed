package zuiparts

import (
	"context"
	"hash/fnv"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/torlangballe/zed/zutil/zmath"
	"github.com/torlangballe/zed/zutil/zslices"
	"github.com/torlangballe/zed/zutil/zstr"
)

var Print bool

// ExtractCrumb removes the first crumb from *crumbPath and returns it unescaped.
func ExtractCrumb(crumbPath *string) string {
	part := zstr.ExtractStringTilSeparator(crumbPath, "/")
	crumb, err := url.PathUnescape(part)
	if err != nil {
		return part // badly escaped: use it as is
	}
	return crumb
}

const (
	CrumbURLPrefix = "zui://"
	TipCrumb       = "tip" // crumb of the child MakeChild adds for a match in desc
)

type UIPartType string

// SearchItemsAdder adds SearchItems for a view to parent. Implementations should pass ctx on to children,
// and can stop early if ctx.Err() != nil, as the search has then been cancelled.
type SearchItemsAdder interface {
	AddSearchItems(ctx context.Context, parent *SearchItem, searchText string, recursive bool)
}

type SearchItem struct {
	Type           UIPartType
	Crumb          string // crumb is name of item to make a unique path to it
	Title          string // If just a parent to actual match, this is set to name of item
	TitleMatches   []MatchedWord
	Fragments      []MatchedWord
	DebugType      reflect.Type
	Children       []*SearchItem
	FragmentsHash  uint64
	DuplicateCount int
	SkippedCount   int
	Score          float64 // set by CalculateScore, from own Fragments and Children's Score
	ContextChars   int     // max characters in Pre+Match+Post of matches, passed on to children by MakeChild
}

const (
	FillerField   UIPartType = "filler"
	NormalField   UIPartType = "normal"
	EditableField UIPartType = "editable"
	PressField    UIPartType = "press"
	ExternalWeb   UIPartType = "web"
	Documentation UIPartType = "doc"
	Description   UIPartType = "desc"
)

type MatchedWord struct {
	Pre   string
	Match string
	Post  string
	Index zmath.Range[int]
	Score float64
}

func AddSearchItemsIfAny(ctx context.Context, a any, parent *SearchItem, searchText string, recursive bool) {
	adder, _ := a.(SearchItemsAdder)
	if adder != nil {
		adder.AddSearchItems(ctx, parent, searchText, recursive)
	}
}

// FragmentsScore combines the scores of all Fragments as 1 - Π(1 - score): one fragment gives its own score,
// each extra fragment raises it with diminishing returns, and it never exceeds 1.
func (s *SearchItem) FragmentsScore() float64 {
	miss := 1.0
	for _, f := range s.Fragments {
		miss *= 1 - min(1, max(0, f.Score))
	}
	return 1 - miss
}

// CalculateScore sets Score by combining FragmentsScore of s with the already calculated Score of its
// Children the same way: 1 - (1 - own) * Π(1 - child.Score), so it never exceeds 1.
// It doesn't recurse: call it on each item after its children have been added and scored.
func (s *SearchItem) CalculateScore() {
	miss := 1 - s.FragmentsScore()

	for _, c := range s.Children {
		miss *= 1 - min(1, max(0, c.Score))
	}
	s.Score = 1 - miss
}

func (s *SearchItem) MakeChild(searchText string, ptype UIPartType, title, crumb, text string, rtype reflect.Type, desc string, forceAdd bool) *SearchItem {
	noTitleMatch := zstr.HasPrefix(title, "!", &title)
	ci := &SearchItem{
		Type:         ptype,
		Crumb:        crumb,
		Title:        title,
		DebugType:    rtype,
		ContextChars: s.ContextChars,
	}
	if searchText != "" {
		if title != "" && !noTitleMatch {
			ci.TitleMatches = MatchText(searchText, title, s.ContextChars)
		}
		if text != "" && searchText != "" {
			ci.Fragments = MatchText(searchText, text, s.ContextChars)
			ci.FragmentsHash = hashFragments(ci.Fragments)
		}
	}
	if forceAdd {
		s.Children = append(s.Children, ci)
	} else if desc != "" && searchText != "" {
		di := ci.MakeChild(searchText, NormalField, "tip", TipCrumb, desc, reflect.TypeOf(desc), "", false)
		ci.AddIfMatch(di)
	}
	return ci
}

func (s *SearchItem) AddChild(searchText string, ptype UIPartType, title, crumb, text string, rtype reflect.Type, desc string) {
	ci := s.MakeChild(searchText, ptype, title, crumb, text, rtype, desc, false)
	s.AddIfMatch(ci)
}

func (s *SearchItem) AddIfMatch(ci *SearchItem) {
	if ci != nil && (len(ci.Fragments) != 0 || len(ci.TitleMatches) != 0 || len(ci.Children) != 0) {
		var str string
		for _, c := range ci.Children {
			str += "/" + c.Title
		}
		s.Children = append(s.Children, ci)
		s.FragmentsHash = combineHashes(s.FragmentsHash, ci.FragmentsHash)
		s.CalculateScore()
	}
}

// MatchText finds full or partial matches of searchText in text, with Index, Pre and Post for each.
// searchText is compared as one phrase with each run of len(search words) words in text, across any whitespace
// including newlines. Both are lowercased, with punctuation trimmed from each word, and words joined by single spaces.
// Score is from matchWordScore for the whole phrase: 1 for exact, less for prefix or misspelled.
// Overlapping runs only match where they score best. Pre+Match+Post is at most contextChars runes, see makeMatchedWord.
//
//	searchText       text              matches (score)
//	stream bitrate   Stream Bitrate    "Stream Bitrate" (1.00)  whole phrase
//	stream bitrate   Stream\n Bitrate  "Stream\n Bitrate" (1.00)  any whitespace
//	stream bitrate   bitrate stream    none  wrong order
//	stream bit       Stream Bitrate    "Stream Bitrate" (0.71)  prefix 10/14
//	strem bitrate    Stream Bitrate    "Stream Bitrate" (0.22)  misspelling 0.3 - 1/13
//	stream           streams           "streams" (0.86)  prefix 6/7
//	bitrate          (bitrate).        "bitrate" (1.00)  punctuation trimmed
//	jit              jitter            "jitter" (0.38)  prefix 3/6, short stub * 3/4
//	latncy           latency           none  misspellings need minFuzzyRunes
//	stream           upstream          none  only prefixes match
func MatchText(searchText, text string, contextChars int) []MatchedWord {
	notAlphaNumeric := func(r rune) bool { return !zstr.IsAlphaNumeric(r) }
	var search []string
	for w := range strings.FieldsSeq(searchText) {
		w = strings.TrimFunc(w, notAlphaNumeric)
		if w != "" {
			search = append(search, strings.ToLower(w))
		}
	}
	if len(search) == 0 {
		return nil
	}
	phrase := strings.Join(search, " ")
	// spans is each whitespace-separated word with leading/trailing punctuation trimmed, used for matching.
	// Words that are all punctuation are skipped.
	var spans [][]int
	var words []string
	for _, o := range wordRegex.FindAllStringIndex(text, -1) {
		w := text[o[0]:o[1]]
		left := strings.TrimLeftFunc(w, notAlphaNumeric)
		trimmed := strings.TrimRightFunc(left, notAlphaNumeric)
		if trimmed == "" {
			continue
		}
		start := o[0] + len(w) - len(left)
		spans = append(spans, []int{start, start + len(trimmed)})
		words = append(words, strings.ToLower(trimmed))
	}
	n := len(search)
	score := func(i int) float64 {
		if i+n > len(words) {
			return 0
		}
		return matchWordScore(strings.Join(words[i:i+n], " "), phrase)
	}
	var matched []MatchedWord
	for i := 0; i+n <= len(words); i++ {
		s := score(i)
		if s <= 0 {
			continue
		}
		best := true
		for j := i + 1; j < i+n; j++ { // a later run overlapping this one scores higher
			if score(j) > s {
				best = false
				break
			}
		}
		if best {
			matched = append(matched, makeMatchedWord(text, spans[i][0], spans[i+n-1][1], s, contextChars))
			i += n - 1
		}
	}
	return matched
}

// matchWordScore is the score used by MatchText for a phrase (or word): 1 for full match, len(match)/len(word)
// for prefix match (times len(match)/4 if match is under 4 letters), otherwise 0.3 minus the Levenshtein ratio,
// so close misspellings get a small positive score below prefix matches. Misspellings only count if both are at
// least minFuzzyRunes long, as short words are too often a few edits from unrelated words. <= 0 means no match.
// Lengths are in runes, so non-ASCII letters like ø count as one.
func matchWordScore(word, match string) float64 {
	const minFuzzyRunes = 8 // phrases shorter than this only match exactly or as a prefix, not as a misspelling
	wordLen := utf8.RuneCountInString(word)
	matchLen := utf8.RuneCountInString(match)
	if strings.HasPrefix(word, match) {
		score := float64(matchLen) / float64(wordLen)
		if score < 1 && matchLen < 4 {
			score *= float64(matchLen) / 4 // short stubs of longer words are weak evidence
		}
		return score
	}
	if min(wordLen, matchLen) < minFuzzyRunes {
		return 0
	}
	ratio := float64(zstr.GetLevenshteinDistance(word, match)) / float64(min(wordLen, matchLen))
	return 0.3 - ratio
}

// makeMatchedWord makes a match of text[start:end].
// Pre and Post are cut so Pre+Match+Post is at most contextChars runes, sharing what is left after Match
// (which is never cut) evenly, giving one side's unused share to the other. They stay within the line the
// match starts/ends on. Pre and Post start/end with "…" if there is more non-space text before/after them.
func makeMatchedWord(text string, start, end int, score float64, contextChars int) MatchedWord {
	preStart := strings.LastIndex(text[:start], "\n") + 1
	postEnd := len(text)
	if i := strings.Index(text[end:], "\n"); i != -1 {
		postEnd = end + i
	}
	preRunes := []rune(text[preStart:start])
	postRunes := []rune(text[end:postEnd])
	budget := max(0, contextChars-utf8.RuneCountInString(text[start:end]))
	preLen := min(len(preRunes), budget/2)
	postLen := min(len(postRunes), budget-preLen)
	preLen = min(len(preRunes), budget-postLen)
	preStart = start - len(string(preRunes[len(preRunes)-preLen:]))
	postEnd = end + len(string(postRunes[:postLen]))
	pre := text[preStart:start]
	if strings.TrimSpace(text[:preStart]) != "" {
		pre = "…" + pre
	}
	post := text[end:postEnd]
	if strings.TrimSpace(text[postEnd:]) != "" {
		post += "…"
	}
	return MatchedWord{
		Pre:   pre,
		Match: text[start:end],
		Post:  post,
		Index: zmath.MakeRange(start, end),
		Score: score,
	}
}

func hashFragments(ws []MatchedWord) uint64 {
	h := fnv.New64a()
	for _, w := range ws {
		h.Write([]byte(w.Pre + "." + w.Match + "." + w.Post))
	}
	return h.Sum64()
}

// combineHashes folds child into parent (as boost's hash_combine), so the order children are added matters.
func combineHashes(parent, child uint64) uint64 {
	return parent ^ (child + 0x9e3779b97f4a7c15 + parent<<6 + parent>>2)
}

func (si *SearchItem) CollapseChildrenWithIdenticalFragments(cutoffLen int) {
	type row struct {
		count int
		hash  uint64
	}
	var rows []row
	for _, c := range si.Children {
		hi := slices.IndexFunc(rows, func(r row) bool {
			return r.hash == c.FragmentsHash
		})
		if hi == -1 {
			rows = append(rows, row{count: 1, hash: c.FragmentsHash})
		} else {
			rows[hi].count++
		}
		if len(si.Children) > 10 {
		}
	}
	for _, r := range rows {
		if r.count > 2 {
			first := true
			for i := 0; i < len(si.Children); i++ {
				if si.Children[i].FragmentsHash == r.hash {
					if first {
						si.Children[i].DuplicateCount = r.count
						first = false
					} else {
						zslices.RemoveAt(&si.Children, i)
						i--
					}
				}
			}
		}
	}
	if len(si.Children) > cutoffLen {
		si.SkippedCount = len(si.Children) - cutoffLen
		si.Children = si.Children[:cutoffLen+1]
	}
}

var wordRegex = regexp.MustCompile(`\S+`)
