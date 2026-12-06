//go:build zui

package zapp

import (
	"path"
	"strings"
	"time"

	"github.com/torlangballe/zed/zui"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/xrpc"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zhttp"
	"github.com/torlangballe/zed/zutil/zkeyvalue"
	"github.com/torlangballe/zed/zutil/zlocale"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zmarkdown"
	"github.com/torlangballe/zed/zutil/zprocess"
	"github.com/torlangballe/zed/zutil/zstr"
	"github.com/torlangballe/zed/zutil/ztime"
	"github.com/torlangballe/zed/zutil/ztimer"
)

type nativeApp struct {
}

const offsetKey = "zui.ServerTimeOffset"

var (
	ServerTimeDifference         time.Duration
	DocumentationPathPrefix      = "doc/"
	MarkdownFilesCachedForSearch = zprocess.NewOnceWait()
	getTimeCount                 int
)

func NewCurrentTimeLabel() *zlabel.Label {
	if zlocale.IsDisplayServerTime.Get() && ServerTimezoneName == "" {
		offset, got := zkeyvalue.DefaultStore.GetInt(offsetKey, 0)
		if !got {
			_, offset = time.Now().In(time.Local).Zone()
		}
		ztime.ServerTimezoneOffsetSecs = offset
	}
	label := zlabel.New("")
	label.SetObjectName("time")
	label.SetFont(zgeo.FontDefault(0))
	label.SetColor(zstyle.DefaultFGColor())
	label.SetMinWidth(145)
	label.SetTextAlignment(zgeo.Right)
	label.SetPressedDownHandler("", 0, func() bool {
		toggleTimeZoneMode(label)
		return true
	})
	ztimer.RepeatForeverNow(1, func() {
		if getTimeCount%10 == 0 {
			if !fetchTimeInfo() {
				getTimeCount = 0
				return
			}
		}
		getTimeCount++
		updateCurrentTime(label)
	})
	return label
}

func fetchTimeInfo() bool {
	var info TimeInfo
	start := time.Now()
	err := xrpc.MainCaller().Call("AppCalls.GetTimeInfo", nil, &info)
	if zlog.OnError(err) {
		return false
	}
	since := time.Since(start)
	ServerTimezoneName = info.ZoneName
	ztime.ServerTimezoneOffsetSecs = info.ZoneOffsetSeconds
	zkeyvalue.DefaultStore.SetInt(info.ZoneOffsetSeconds, offsetKey, true)
	if since > time.Second {
		return false
	}
	t, err := time.Parse(ztime.JavascriptISO, info.JSISOTimeString)
	if err != nil {
		zlog.Error("parse", err)
		return false
	}
	mid := start.Add(since / 2)
	ServerTimeDifference = mid.Sub(t)
	return true
}

func updateCurrentTime(label *zlabel.Label) {
	if ServerTimezoneName == "" {
		label.SetText("")
		return
	}
	format := "15:04:05"
	t := time.Now()
	str := ""
	if zlocale.IsDisplayServerTime.Get() {
		t = t.Add(ServerTimeDifference)
		loc := time.FixedZone(ServerTimezoneName, ztime.ServerTimezoneOffsetSecs)
		t = t.In(loc)
		// zlog.Info("updateCurrentTime:", t, loc, t.Location(), loc == nil, ServerTimezoneName)
		format += "-07"
		str = "☁️"
	}
	str += t.Format(format)
	col := zstyle.DefaultFGColor()
	if ServerTimeDifference > time.Second*2 {
		col = zgeo.ColorRed
	}
	label.SetColor(col)
	label.SetText(str)
}

func appNew(a *App) {
}

func toggleTimeZoneMode(label *zlabel.Label) {
	zlog.Info("toggleTimeZoneMode:", zlocale.IsDisplayServerTime != nil)
	zlocale.IsDisplayServerTime.Set(!zlocale.IsDisplayServerTime.Get(), false)
	zwindow.GetMain().Reload()
}

// Docs:

type DocText []zstr.KeyValue

var CachedHeadingPartsForDoc = map[string]DocText{} // map of doc-name : []Heading:Text

func CacheMarkdownFilesForSearch() {
	for _, fname := range MarkdownFileNames {
		setMarkdownAsCachedSearchableItems(fname)
	}
	MarkdownFilesCachedForSearch.Done()
}

func setMarkdownAsCachedSearchableItems(docPath string) {
	params := zhttp.MakeParameters()
	surl := MakeMarkdownURL(docPath, "", "", true)
	var text string
	_, err := zhttp.Get(surl, params, &text)
	if zlog.OnError(err, surl) {
		return
	}
	// Split text into sections of a heading line (# to ######) and the text after it until the next heading.
	// Each section is added as Key: the heading without #'s, Value: the text after it, both converted to plain text.
	// Text before the first heading has an empty Key. Lines in ``` or ~~~ fenced code blocks are never headings.
	var st DocText
	var header string
	var pos, textStart int
	var inCode bool
	addSection := func(end int) {
		section := zmarkdown.ToPlainText(text[textStart:end])
		if header == "" && section == "" {
			return
		}
		st = append(st, zstr.KeyValue{Key: header, Value: section})
	}
	for line := range strings.SplitAfterSeq(text, "\n") {
		lineStart := pos
		pos += len(line)
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		title := strings.TrimLeft(line, "#")
		hashes := len(line) - len(title)
		if hashes == 0 || hashes > 6 || (title != "" && !strings.ContainsRune(" \t\r\n", rune(title[0]))) {
			continue // not a heading, e.g. #tag
		}
		addSection(lineStart)
		header = zmarkdown.ToPlainText(strings.TrimSpace(strings.TrimRight(strings.TrimSpace(title), "#")))
		textStart = pos
	}
	addSection(len(text))
	CachedHeadingPartsForDoc[docPath] = st
}

// MakeMarkdownURL makes a url to docPath. If highlight is set, the server marks all instances of it,
// and the view scrolls to the first one unless anchor is set.
func MakeMarkdownURL(docPath, anchor, highlight string, rawMarkdown bool) string {
	if !zhttp.StringStartsWithHTTPX(docPath) {
		docPath = DocumentationPathPrefix + docPath
	}
	if path.Ext(docPath) == "" {
		docPath = docPath + ".md"
	}
	args := map[string]string{}
	if zui.DebugOwnerMode {
		args["zdev"] = "1"
	}
	if rawMarkdown {
		args["raw"] = "1"
	}
	if zstyle.Dark {
		args["dark"] = "1"
	}
	if highlight != "" {
		args["highlight"] = highlight
		if anchor == "" {
			anchor = zmarkdown.FirstHighlightAnchorID
		}
	}
	surl, _ := zhttp.MakeURLWithArgs(docPath, args)
	if anchor != "" {
		surl += "#" + anchor
	}
	return surl
}
