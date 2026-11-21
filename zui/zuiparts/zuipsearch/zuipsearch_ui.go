package search

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zgridlist"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zpresent"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/ztext"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zui/zwidgets"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/zgeo"
)

type searchView struct {
	zcontainer.StackView
	SearchField *ztext.SearchField
	back        *zimageview.XImageView
	activity    *zwidgets.ActivityView
	list        *zgridlist.GridListView
	rows        []searchRow // what list shows, cell id is index in rows
	root        zview.View
	cancel      context.CancelFunc // cancels the search in progress
}

type searchRow struct {
	readPath  string // titles of the item and its ancestors, separated by /
	crumbPath string // path-escaped crumbs of the item and its ancestors, separated by /, for use in a URL
	item      *zuiparts.SearchItem
}

type PartsSearchIcon struct {
	zimageview.XImageView
	root zview.View
}

func NewPartsSearchIcon(root zview.View) *PartsSearchIcon {
	v := &PartsSearchIcon{}
	v.root = root
	v.XImageView.Init(v, "zuipart-search:", "images/zcore/magnifier.png", zgeo.SizeBoth(18))
	v.SetPressedHandler("", 0, func() {
		OpenSearchWindow(root)
	})
	return v
}

func newSearchView(root zview.View) *searchView {
	v := &searchView{}
	v.Init(v, true, "zui-parts-search")
	v.SetMinSize(zgeo.SizeD(500, 10))
	v.root = root
	bar := zcontainer.StackViewHor("bar")
	bar.SetMarginS(zgeo.SizeD(4, 0))
	v.Add(bar, zgeo.TopLeft|zgeo.HorExpand)

	v.back = zimageview.XNew("back", "images/zcore/triangle-left-gray.png", zgeo.SizeBoth(14))
	v.back.SetDefaultLightenAmountForMode()
	v.back.SetToolTip("Back")
	v.back.SetPressedHandler("", 0, v.handleBack)
	bar.Add(v.back, zgeo.CenterLeft)

	v.SearchField = ztext.NewSearchField(ztext.Style{}, 15, false)
	v.SearchField.SetValueHandler("", func(edited bool) {
		v.handleSearch(v.SearchField.Text())
	})
	bar.Add(v.SearchField, zgeo.CenterLeft|zgeo.HorExpand)

	v.activity = zwidgets.NewActivityView(zgeo.SizeBoth(16), zstyle.DefaultFGColor())
	v.activity.Start()
	bar.Add(v.activity, zgeo.CenterRight)

	v.list = zgridlist.NewView("list")
	v.list.MaxColumns = 1
	v.list.CellCountFunc = func() int {
		return len(v.rows)
	}
	v.list.CreateCellFunc = func(grid *zgridlist.GridListView, id string) zview.View {
		i, _ := strconv.Atoi(id)
		return makeSearchCell(v.rows[i])
	}
	lineHeight := zgeo.FontNice(0, zgeo.FontStyleBold).LineHeight() + 2
	v.list.CellHeightFunc = func(id string) float64 {
		i, err := strconv.Atoi(id)
		if err != nil || len(v.rows[i].item.Fragments) == 0 && v.rows[i].item.SkippedCount == 0 { // i >= len(v.rows) ||
			return lineHeight // makeSearchCell only adds a fragment line if there are fragments
		}
		return lineHeight * 2
	}

	v.Add(v.list, zgeo.TopLeft|zgeo.Expand)

	return v
}

func (v *searchView) handleBack() {

}

// cancelSearch cancels the search in progress, if any.
func (v *searchView) cancelSearch() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

// handleSearch cancels any search in progress and starts a new one for text.
func (v *searchView) handleSearch(text string) {
	v.cancelSearch()
	v.rows = nil
	v.list.RecreateCells = true // cell ids are row indexes, so old cells would show old rows
	v.ArrangeChildren()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	go func() {
		defer cancel()
		arrangedTime := time.Now()
		items := zuiparts.GetSearchItems(ctx, text, 65, v.root)
		v.rows = nil
		v.addRowsForItems(ctx, "", "", items, &arrangedTime, 0)
		v.ArrangeChildren()
	}()
}

// addRowsForItems adds a row for each leaf item (one without children) under items. It arranges the list each
// time a second has passed since *arrangedTime, so rows show while adding, and sets *arrangedTime to now when it does.
// readPath is the styled titles of the items' ancestors separated by /, with title matches in bold.
// crumbPath is the path-escaped crumbs of the items' ancestors separated by /.
func (v *searchView) addRowsForItems(ctx context.Context, readPath, crumbPath string, items []*zuiparts.SearchItem, arrangedTime *time.Time, dups int) {
	for _, item := range items {
		if ctx.Err() != nil {
			return
		}
		itemPath := readPath
		if len(item.TitleMatches) != 0 {
			itemPath = joinPath(readPath, styledTitle(item))
		} else if item.Title != "" {
			itemPath = joinPath(readPath, html.EscapeString(item.Title))
		}
		itemCrumbs := crumbPath
		if item.Crumb != "" {
			crumb := item.Crumb
			if crumbPath == "" {
				crumb = zuiparts.CrumbURLPrefix
			}
			itemCrumbs = joinCrumbs(crumbPath, crumb)
		}
		if item.DuplicateCount > dups {
			dups = item.DuplicateCount
		}
		if len(item.Children) != 0 {
			v.addRowsForItems(ctx, itemPath, itemCrumbs, item.Children, arrangedTime, item.DuplicateCount)
			if item.SkippedCount == 0 {
				continue
			}
		}
		row := searchRow{readPath: itemPath, crumbPath: itemCrumbs, item: item}
		row.item.DuplicateCount = dups
		v.rows = append(v.rows, row)
		if time.Since(*arrangedTime) >= time.Second {
			v.ArrangeChildren()
			*arrangedTime = time.Now()
		}
	}
}

func makeSearchLabel(main bool, str string) *zlabel.Label {
	label := zlabel.New(str)
	label.SetFont(zgeo.FontNice(0, zgeo.FontStyleBold))
	col := zstyle.DefaultFGColor()
	if !main {
		col.Colors.B = 0.8
	}
	label.SetColor(col)
	return label
}

// styledTitle returns item's title HTML-escaped, with the parts in its TitleMatches in bold.
func styledTitle(item *zuiparts.SearchItem) string {
	var str string
	pos := 0
	for _, mw := range item.TitleMatches {
		str += html.EscapeString(item.Title[pos:mw.Index.Min]) + "<b>" + html.EscapeString(item.Title[mw.Index.Min:mw.Index.Max]) + "</b>"
		pos = mw.Index.Max
	}
	return str + html.EscapeString(item.Title[pos:])
}

func joinPath(path, title string) string {
	if path == "" {
		return title
	}
	return path + " / " + title
}

// joinCrumbs adds crumb to path, path-escaped so a / in it doesn't split it.
func joinCrumbs(path, crumb string) string {
	crumb = url.PathEscape(crumb)
	if path == "" {
		return crumb
	}
	return path + "/" + crumb
}

// makeSearchCell makes a cell with the row's path above its best matching fragment's text, if any, with the match in bold.
func makeSearchCell(row searchRow) zview.View {
	s := zcontainer.StackViewVert("match")
	s.SetSpacing(0)
	pathLabel := makeSearchLabel(false, "")
	pathLabel.SetStyledText(row.readPath)
	surl := row.crumbPath
	pathLabel.SetToolTip(surl)
	s.Add(pathLabel, zgeo.TopLeft|zgeo.HorExpand)
	if row.item.SkippedCount != 0 {
		skipLabel := zlabel.New(fmt.Sprintf("••• %d rows skipped", row.item.SkippedCount))
		skipLabel.SetFont(zgeo.FontNice(zgeo.FontDefaultSize+1, zgeo.FontStyleItalic))
		skipLabel.SetColor(zgeo.ColorBlack)
		s.Add(skipLabel, zgeo.CenterRight)
	}
	if len(row.item.Fragments) != 0 {
		mw := slices.MaxFunc(row.item.Fragments, func(a, b zuiparts.MatchedWord) int {
			return int((a.Score - b.Score) * 100000)
		})
		label := makeSearchLabel(true, "")
		label.SetFont(zgeo.FontNice(0, zgeo.FontStyleNormal)) // normal, so the bold match stands out
		label.SetStyledText(html.EscapeString(mw.Pre) + "<b>" + html.EscapeString(mw.Match) + "</b>" + html.EscapeString(mw.Post))
		s.Add(label, zgeo.TopLeft|zgeo.HorExpand)
	}
	if row.item.DuplicateCount != 0 {
		dupLabel := zlabel.New(fmt.Sprintf("%d duplicates", row.item.DuplicateCount))
		dupLabel.SetColor(zgeo.ColorDarkGray)
		dupLabel.SetBGColor(zgeo.ColorLightGray)
		dupLabel.SetCorner(2)
		s.Add(dupLabel, zgeo.BottomRight).Free = true
	}
	return s
}

func OpenSearchWindow(root zview.View) {
	v := newSearchView(root)
	// att := zpresent.ModalPopupAttributes()
	// 	center := v.AbsoluteRect().Center()
	// 	att.Pos = &center
	// }
	att := zpresent.Attributes{}
	att.ID = "zuiparts"
	att.Alignment = zgeo.TopRight | zgeo.HorOut | zgeo.VertExpand | zgeo.VertShrink
	att.RelativeToWindow = zwindow.FromNativeView(root.Native())
	att.FocusView = v.SearchField.TextView
	// att.FocusView = v.grid.Grid
	// att.Options.Alignment = zgeo.TopLeft | zgeo.BottomRight | zgeo.Out
	att.PresentedFunc = func(win *zwindow.Window) {
		// if done != nil {
		// 	done()
		// }
	}
	att.ClosedFunc = func(dismissed bool) {
		v.cancelSearch()
		// zlog.Info("Events View dismissed")
		// v.repeater.Stop()
		// v.repeater = nil // we set it do nil so we can check when filling events returns from get
	}
	// att.TitledMargin = zgeo.RectFromXY2(zstyle.DefaultRowLeftMargin, 0, 0, 0)
	zpresent.PresentView(v, att)
}
