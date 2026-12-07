package search

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/torlangballe/zed/zui/zanimation"
	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zgridlist"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zkeyboard"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zpresent"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/ztext"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zui/zwidgets"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zmath"
	"github.com/torlangballe/zed/zutil/zstr"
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
	searchText  string             // the text rows are results for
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

// hoverOverlay outlines the view found for the hovered row. It's a free cell in zuiparts.GUIRoot (or a popup, see overlayRootFor),
// added on the first hover over a row and then reused, placed with SetRect, as its AlignmentNone cell isn't arranged.
// It's hidden when hovering out of the rows, and removed when the search view is removed.
var hoverOverlay *zlabel.Label

// hoverOverlayRoot is the view hoverOverlay is a free cell in.
var hoverOverlayRoot zview.View

func NewPartsSearchIcon(root zview.View) *PartsSearchIcon {
	v := &PartsSearchIcon{}
	v.root = root
	v.XImageView.Init(v, "zuipart-search:", "images/zcore/magnifier.png", zgeo.SizeBoth(18))
	v.SetPressedHandler("", 0, func() {
		OpenSearchWindow(root, "")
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
	v.SearchField.TextView.SetKeyHandler(func(km zkeyboard.KeyMod, down bool) bool {
		if down && km.Key.IsReturnish() && km.Modifier == zkeyboard.ModifierNone { // searching only happens on return, not while typing
			removeHoverOverlay()
			v.handleSearch(v.SearchField.Text())
			return true
		}
		if down && km.Key == zkeyboard.KeyDownArrow && km.Modifier == zkeyboard.ModifierNone && len(v.rows) != 0 {
			v.list.Focus(true)
			return true
		}
		return false
	})
	v.SearchField.SetValueHandler("", func(edited bool) {
		removeHoverOverlay() // the text changed, so the overlay is for an old search
	})
	bar.Add(v.SearchField, zgeo.CenterLeft|zgeo.HorExpand)

	v.activity = zwidgets.NewActivityView(zgeo.SizeNull)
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
	v.list.HandleHoverOverFunc = v.handleHover
	v.list.HandleReturnInRow = v.handleReturnInRow
	v.list.HandleRowDoubleTappedFunc = v.handleReturnInRow
	v.Add(v.list, zgeo.TopLeft|zgeo.Expand)
	v.AddOnRemoveFunc(removeHoverOverlay)

	return v
}

func (v *searchView) handleHover(id string) {
	i, err := strconv.Atoi(id)
	if err != nil || i >= len(v.rows) { // id is "" when hovering out of a cell
		hideHoverOverlay()
		return
	}
	row := v.rows[i]
	// FindChildWithCrumbs doesn't navigate, so it stops at e.g. an unselected tab or a row without a cell.
	view, crumbsLeft, dir := zuiparts.FindChildWithCrumbs(nil, row.crumbPath)
	if view == nil {
		hideHoverOverlay()
		return
	}
	var text string
	if crumbsLeft != "" {
		text = "⋮" // the match is further in, in something not shown, like an unselected tab
	}
	showHoverOverlay(view, text, dir)
}

// showHoverOverlay places hoverOverlay over view with text, creating it and adding it to zuiparts.GUIRoot first if needed.
// If dir has a side set, the match is a child of view out of sight in that direction, and the overlay is instead
// a hoverArrowStripSize strip at that edge of view, with triangles pointing that way.
func showHoverOverlay(view zview.View, text string, dir zgeo.Alignment) {
	const hoverArrowStripSize = 40
	root := overlayRootFor(view)
	adder, _ := root.(zcontainer.AdvancedAdder)
	if adder == nil {
		return
	}
	if hoverOverlay != nil && hoverOverlayRoot != root { // view is somewhere else, like in a popup, so move the overlay there
		removeHoverOverlay()
	}
	if hoverOverlay == nil {
		hoverOverlay = zlabel.New("")
		hoverOverlay.SetObjectName("search-hover-overlay")
		hoverOverlay.SetInteractive(false) // so it doesn't take the pointer from what's under it
		hoverOverlay.SetSearchable(false)
		hoverOverlay.SetColor(zgeo.ColorYellow)
		hoverOverlay.OutsideDropStroke(1, zgeo.ColorBlack) // black outline so the yellow text reads on any background
		// 2px black, 3px yellow, 2px black, inside the overlay's rect, as inset shadows; earlier ones are drawn on top.
		// The overlay is 7 pixels bigger than the view on each side, so the lines are outside it.
		hoverOverlay.SetJSStyle("boxShadow", "inset 0 0 0 2px black, inset 0 0 0 5px "+zgeo.ColorYellow.Hex()+", inset 0 0 0 7px black")
		hoverOverlay.SetCorner(8)
		hoverOverlay.SetJSStyle("boxSizing", "border-box") // so the margin (CSS padding) is inside the rect, not added to it
		adder.AddAdvanced(hoverOverlay, zgeo.AlignmentNone, zgeo.RectNull, zgeo.SizeNull, -1, true)
		hoverOverlayRoot = root
	}
	// AbsoluteRect is in window coordinates; the overlay is placed in root's scrolled content.
	hoverOverlay.SetTextAlignment(zgeo.BottomRight)
	r := view.Native().AbsoluteRect()
	rootAbs := root.Native().AbsoluteRect()
	r.Pos = r.Pos.Minus(rootAbs.Pos).Plus(root.Native().ContentOffset())
	visibleRect := zgeo.Rect{Pos: root.Native().ContentOffset(), Size: rootAbs.Size} // root's visible area, in its content
	r = r.ExpandedD(7).Intersected(visibleRect)
	arrow := dir.TrianglesForDir()
	if arrow != "" {
		text = arrow
		// A strip at the edge of view towards the child, with triangles. Corners go in a top/bottom strip.
		switch {
		case dir&zgeo.Top != 0:
			r.SetMaxY(r.Min().Y + hoverArrowStripSize)
		case dir&zgeo.Bottom != 0:
			r.SetMinY(r.Max().Y - hoverArrowStripSize)
		case dir&zgeo.Left != 0:
			r.SetMaxX(r.Min().X + hoverArrowStripSize)
		case dir&zgeo.Right != 0:
			r.SetMinX(r.Max().X - hoverArrowStripSize)
		}
		hoverOverlay.SetTextAlignment(zgeo.Center)
	}
	hoverOverlay.SetFont(zgeo.FontNice(zgeo.FontDefaultSize*1.5, zgeo.FontStyleNormal))
	hoverOverlay.SetMargin(zgeo.RectFromXY2(0, 0, 8, 12))
	hoverOverlay.SetText(text)
	animateHoverOverlayTo(r)
	hoverOverlay.Show(true)
}

// animateHoverOverlayTo moves hoverOverlay from where it is to r, or just sets it if hidden or not placed yet.
func animateHoverOverlayTo(r zgeo.Rect) {
	const hoverAnimationSecs = 0.2
	hoverAnimationCount++
	start := hoverOverlay.Rect()
	if !hoverOverlay.IsShown() || start.IsNull() {
		hoverOverlay.SetRect(r)
		return
	}
	count := hoverAnimationCount
	zanimation.Animate(hoverOverlay, hoverAnimationSecs, func(t float64) bool {
		if count != hoverAnimationCount || hoverOverlay == nil {
			return false
		}
		if t == -1 { // done
			hoverOverlay.SetRect(r)
			return false
		}
		var ar zgeo.Rect
		ar.Pos.X = zmath.EaseInOutInterpolate(start.Pos.X, r.Pos.X, t)
		ar.Pos.Y = zmath.EaseInOutInterpolate(start.Pos.Y, r.Pos.Y, t)
		ar.Size.W = zmath.EaseInOutInterpolate(start.Size.W, r.Size.W, t)
		ar.Size.H = zmath.EaseInOutInterpolate(start.Size.H, r.Size.H, t)
		hoverOverlay.SetRect(ar)
		return true
	})
}

func hideHoverOverlay() {
	hoverAnimationCount++ // stops any animation in progress
	if hoverOverlay != nil {
		hoverOverlay.Show(false)
	}
}

// overlayRootFor is zuiparts.GUIRoot, or if view is in a modal popup, the popup's top view.
// Otherwise the overlay would be behind the popup's blocker, which is added to the window after GUIRoot.
func overlayRootFor(view zview.View) zview.View {
	nv := view.Native()
	for _, p := range nv.AllParents() {
		if p.ObjectName() == "$blocker" {
			return nv.RootParent(true).View
		}
	}
	return zuiparts.GUIRoot
}

// removeHoverOverlay removes hoverOverlay from the view it was added to, if added.
func removeHoverOverlay() {
	if hoverOverlay == nil {
		return
	}
	remover, _ := hoverOverlayRoot.(interface {
		RemoveChild(subView zview.View, callRemoveFuncs bool)
	})
	if remover != nil {
		remover.RemoveChild(hoverOverlay, true)
	}
	hoverOverlay = nil
}

func (v *searchView) handleBack() {

}

func (v *searchView) handleReturnInRow(id string) {
	i, _ := strconv.Atoi(id)
	row := v.rows[i]
	gotoViewInCrumbPath(row.crumbPath, v.searchText, func(zview.View, error) {
		v.handleHover(id)
	})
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
	v.searchText = text
	v.rows = nil
	v.list.RecreateCells = true // cell ids are row indexes, so old cells would show old rows
	v.ArrangeChildren()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.activity.Start()
	go func() {
		defer cancel()
		arrangedTime := time.Now()
		items := zuiparts.GetSearchItems(ctx, text, 65, v.root)
		v.rows = nil
		v.addRowsForItems(ctx, "", "", items, &arrangedTime, 0)
		v.ArrangeChildren()
		v.activity.Stop()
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
			itemPath = zstr.Concat("/", readPath, styledTitle(item))
		} else if item.Title != "" {
			itemPath = zstr.Concat("/", readPath, html.EscapeString(item.Title))
		}
		itemCrumb := crumbPath
		if itemCrumb == "" {
			itemCrumb = zuiparts.CrumbURLPrefix
		} else if item.Crumb != "" {
			itemCrumb = zstr.Concat("/", itemCrumb, url.PathEscape(item.Crumb))
		}
		itemDups := max(dups, item.DuplicateCount)
		if len(item.Children) != 0 {
			v.addRowsForItems(ctx, itemPath, itemCrumb, item.Children, arrangedTime, item.DuplicateCount)
			if item.SkippedCount == 0 {
				continue
			}
		}
		row := searchRow{readPath: itemPath, crumbPath: itemCrumb, item: item}
		row.item.DuplicateCount = itemDups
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

func gotoViewInCrumbPath(crumbPath, searchText string, got func(zview.View, error)) {
	zuiparts.MakeViewAtCrumbPathVisible(nil, crumbPath, searchText, 1, got)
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

// OpenSearchWindow shows a search view for root. If text isn't empty, it's set in the search field and searched for.
func OpenSearchWindow(root zview.View, text string) {
	v := newSearchView(root)
	att := zpresent.Attributes{}
	att.ID = "zuiparts"
	att.Alignment = zgeo.TopRight | zgeo.HorOut | zgeo.VertExpand | zgeo.VertShrink
	att.RelativeToWindow = zwindow.FromNativeView(root.Native())
	if att.RelativeToWindow != nil {
		att.RelativeToWindow.AddFocusHandler(v, true, func() { // v owns it, so it's removed with v
			if hoverOverlayRoot == zuiparts.GUIRoot { // not for one in a popup, as showing the popup focuses the window
				hideHoverOverlay()
			}
		})
	}
	att.FocusView = v.SearchField.TextView
	att.PresentedFunc = func(win *zwindow.Window) {
		if text != "" {
			v.SearchField.SetText(text)
			v.handleSearch(text)
		}
	}
	att.ClosedFunc = func(dismissed bool) {
		v.cancelSearch()
	}
	zpresent.PresentView(v, att)
}

// hoverAnimationCount is increased for each new position of hoverOverlay, or when hiding it, so an animation in progress sees it's outdated and stops.
var hoverAnimationCount int
