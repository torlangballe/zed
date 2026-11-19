// File created by Claude Opus 5.5 (claude-opus-5-5) on behalf of Tor Langballe

package zmarkdown

import (
	"testing"

	"github.com/torlangballe/zed/zutil/ztesting"
)

func TestToPlainText(t *testing.T) {
	for _, c := range []struct {
		md, want string
	}{
		{"## Stream Bitrate", "Stream Bitrate"},
		{"Set the **stream bitrate** and *jitter* or __loss__ and _delay_.", "Set the stream bitrate and jitter or loss and delay."},
		{"Keep snake_case_names and 2*3*4 as is", "Keep snake_case_names and 2*3*4 as is"},
		{"See [the wall](walls.md#top) and ![logo](logo.png) or [ref][1].", "See the wall and logo or ref."},
		{"Run `zcmd --help` now", "Run zcmd --help now"},
		{"- one\n* two\n+ three\n1. four\n2) five", "one\ntwo\nthree\nfour\nfive"},
		{"> quoted\n> text", "quoted\ntext"},
		{"before\n```go\nx := 1\n```\nafter", "before\nx := 1\nafter"},
		{"| Name | Value |\n|------|:-----:|\n| a | 1 |", "Name  Value\na  1"},
		{"above\n\n---\n\nbelow", "above\n\n\nbelow"}, // the rule's line is removed, the blank lines around it kept
		{"a <b>bold</b> word<br/>", "a bold word"},
		{"~~old~~ new", "old new"},
		{`not \*emphasis\* here`, "not *emphasis* here"},
		{"text\n[1]: http://example.com\nmore", "text\nmore"},
	} {
		ztesting.Equal(t, ToPlainText(c.md), c.want, "md:", c.md)
	}
}
