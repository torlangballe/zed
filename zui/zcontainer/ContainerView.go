//go:build zui

package zcontainer

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/torlangballe/zed/zui/zcustom"
	"github.com/torlangballe/zed/zui/zimage"
	"github.com/torlangballe/zed/zui/zkeyboard"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/zdebug"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zslices"
	"github.com/torlangballe/zed/zutil/zstr"
	"github.com/torlangballe/zed/zutil/ztimer"
)

// Original class created by Tor Langballe on 23-sept-2014.
type ContainerView struct {
	zcustom.CustomView
	margin             zgeo.Rect
	singleOrientation  bool
	Cells              []Cell
	InitialFocusedView zview.View
}

type Cell struct {
	zgeo.LayoutCell
	NotInGrid bool
	IsPopup   bool       // a Free cell whose view is drawn above everything, see PopupView
	popupOver zview.View // if set, the popup is aligned relative to this view, which can be anywhere inside the container, see PopupOver
	View      zview.View
	AnyInfo   any
}

type CellsCounter interface {
	CountChildren() int
}

type CellsOwner interface {
	GetCells() *[]Cell
}

type CellAdder interface {
	AddCell(cell Cell, index int) *Cell
}

type AdvancedAdder interface {
	AddAdvanced(view zview.View, align zgeo.Alignment, marg zgeo.Rect, maxSize zgeo.Size, index int, free bool) *Cell
}

// ContainerGetter is a view that is or embeds a ContainerView, see ContainerView.Container.
type ContainerGetter interface {
	Container() *ContainerView
}

type ChildrenOwner interface {
	GetChildren(includeCollapsed bool) []zview.View
}

type Arranger interface {
	ArrangeChildren()
	// ArrangeChild(Cell, zgeo.Rect) zgeo.Rect
}

type ChildArranger interface {
	ArrangeChild(Cell, zgeo.Rect) zgeo.Rect
}

type Collapser interface {
	CollapseChild(view zview.View, collapse bool, arrange bool) bool
}

var (
	GroupingStrokeColor  = zgeo.ColorNewGray(0.7, 1)
	GroupingStrokeWidth  = 2.0
	GroupingStrokeCorner = 4.0
	GroupingMargin       = 10.0
	AlertButtonsOnRight  = true
)

func init() {
	zview.RangeChildrenFunc = func(root zview.View, recursive, includeCollapsed bool, got func(zview.View) bool) {
		// ct, _ := root.(ChildrenOwner)
		// zlog.Info("RangeAllVisibleChildrenFunc:", ct != nil, reflect.TypeOf(root))
		ViewRangeChildren(root, recursive, includeCollapsed, got)
	}
	zview.ChildOfViewFunc = ChildView
	zview.FindLayoutCellForView = func(view zview.View) *zgeo.LayoutCell {
		co, _ := view.Native().Parent().View.(CellsOwner)
		if co != nil {
			for _, c := range *(co.GetCells()) {
				if c.View == view {
					return &c.LayoutCell
				}
			}
		}
		return nil
	}
	zuiparts.ViewRangeChildrenFunc = ViewRangeChildren
}

func New(name string) *ContainerView {
	v := &ContainerView{}
	v.Init(v, name)
	return v
}

func (v *ContainerView) Init(view zview.View, name string) {
	v.CustomView.Init(view, name)
}

func CountChildren(v zview.View) int {
	ct, _ := v.(CellsCounter)
	if ct == nil {
		return 0
	}
	return ct.CountChildren()
}

// Container returns v, so the ContainerView in a StackView or other view embedding it can be gotten from a zview.View.
func (v *ContainerView) Container() *ContainerView {
	return v
}

func (v *ContainerView) GetChildren(includeCollapsed bool) (children []zview.View) {
	for _, c := range v.Cells {
		if (includeCollapsed || !c.Collapsed) && c.View != nil {
			children = append(children, c.View)
		}
	}
	return
}

func (v *ContainerView) GetCells() *[]Cell {
	return &v.Cells
}

func ArrangeAncestorContainer(view zview.View) {
	a := FindAncestorArranger(view)
	if a == nil {
		zlog.Error("no parent arranger", view.Native().Hierarchy(), zdebug.CallingStackString())
		return
	}
	ArrangeChildrenOptimized(a.(zview.View))
}

func FindAncestorArranger(view zview.View) Arranger {
	nv := view.Native()
	for {
		if nv.Parent() == nil {
			return nil
		}
		nv = nv.Parent()
		a, _ := nv.View.(Arranger)
		if a != nil {
			return a
		}
	}
}

func (v *ContainerView) CountChildren() int {
	return len(v.Cells)
}

func (v *ContainerView) addCellWithAdder(cell Cell, index int) *Cell {
	a, _ := v.View.(CellAdder)
	return a.AddCell(cell, index)
}

func (v *ContainerView) Add(view zview.View, align zgeo.Alignment, params ...any) (first *Cell) {
	return v.AddBefore(view, nil, align, params...)
}

func (v *ContainerView) AddBefore(view, before zview.View, align zgeo.Alignment, params ...any) (first *Cell) {
	var maxSize zgeo.Size
	var marg zgeo.Rect
	var got bool
	if len(params) > 0 {
		marg, got = params[0].(zgeo.Rect)
		if !got {
			m := params[0].(zgeo.Size)
			marg = zgeo.RectMarginForSizeAndAlign(m, align)
		}
	}
	if len(params) > 1 {
		maxSize = params[1].(zgeo.Size)
	}
	i := -1
	if before != nil {
		_, i = v.FindCellWithView(before)
	}
	return v.AddAdvanced(view, align, marg, maxSize, i, false)
}

func (v *ContainerView) AddAlertButton(button zview.View) {
	a := zgeo.VertCenter
	if AlertButtonsOnRight {
		a |= zgeo.Right
	} else {
		a |= zgeo.Left
	}
	v.Add(button, a)
}

func (v *ContainerView) SetMargin(margin zgeo.Rect) {
	v.margin = margin
}

func (v *ContainerView) Margin() zgeo.Rect {
	return v.margin
}

func (v *ContainerView) SetMarginS(margin zgeo.Size) {
	v.margin = zgeo.RectFromMinMax(margin.Pos(), margin.Pos().Negative())
}

func (v *ContainerView) SetSingleOrientation(single bool) {
	v.singleOrientation = single
}

func (v *ContainerView) AddCell(cell Cell, index int) (cvs *Cell) {
	if index < 0 || index >= len(v.Cells) {
		v.Cells = append(v.Cells, cell)
		if cell.View != nil {
			v.AddChild(cell.View, nil)
		}
		return &v.Cells[len(v.Cells)-1]
	}
	before := v.Cells[index].View
	n := append(append([]Cell{}, v.Cells[:index]...), cell) // convoluted way of doing it due to append altering first argument
	v.Cells = append(n, v.Cells[index:]...)
	// for i, c := range v.Cells {
	// 	zlog.Info("AddCell insert:", v.ObjectName(), i, c.View.ObjectName())
	// }
	if cell.View != nil {
		v.AddChild(cell.View, before)
	}
	return &v.Cells[index]
}

// func (v *ContainerView) AddView(view zview.View, align zgeo.Alignment) *Cell {
// 	return v.AddAdvanced(view, align, zgeo.SizeNull, zgeo.SizeNull, -1, false)
// }

func (v *ContainerView) AddAdvanced(view zview.View, align zgeo.Alignment, marg zgeo.Rect, maxSize zgeo.Size, index int, free bool) *Cell {
	collapsed := false
	// zlog.Info("CV AddAdvancedView:", view != nil, view.Native() != nil)
	name := "nil"
	if view != nil {
		name = view.ObjectName()
	}
	lc := zgeo.LayoutCell{
		Alignment: align,
		Margin:    marg,
		MaxSize:   maxSize,
		Collapsed: collapsed,
		Free:      free,
		Name:      name,
	}
	return v.addCellWithAdder(Cell{LayoutCell: lc, View: view}, index)
}

// PopupView adds view as a popup cell. It is a native child of v, so it is owned and removed like other children,
// but it is drawn above everything, see zview.NativeView.SetAsTopLayer. It is placed with align and marg relative to
// the cell named relativeTo, or v if empty, and kept inside the window. Remove it with RemoveChild.
func (v *ContainerView) PopupView(view zview.View, align zgeo.Alignment, marg zgeo.Rect, relativeTo string) *Cell {
	return v.addPopup(view, align, marg, relativeTo, nil)
}

func (v *ContainerView) addPopup(view zview.View, align zgeo.Alignment, marg zgeo.Rect, relativeTo string, over zview.View) *Cell {
	view.Native().SetAsTopLayer(true)
	cell := v.AddAdvanced(view, align, marg, zgeo.SizeNull, -1, true)
	cell.IsPopup = true
	cell.RelativeToName = relativeTo
	cell.popupOver = over
	if v.IsPresented() {
		v.ArrangeChild(*cell, zgeo.Rect{Size: v.Rect().Size}.Plus(v.margin))
	}
	return cell
}

// PopupOver adds view as a popup (see PopupView) to the nearest ContainerView at or above over, placed with align and
// marg relative to over's rect. If over is nil, the current window's top view is used. It closes when the mouse is pressed outside it, or Escape is pressed in it, which
// uses view's key handler. closed (if not nil) is called with dismissed true then, or with what is passed to the
// returned close func. Closing focuses the view that had focus when it opened, or over if none did.
// It isn't closed or called if the container is removed first.
// If focus isn't nil, it is focused once shown, so it gets keys like Escape. It is done after a short delay, so the
// mouse down that might have opened the popup has finished, as it would otherwise take the focus.
func PopupOver(view, over, focus zview.View, align zgeo.Alignment, marg zgeo.Rect, closed func(dismissed bool)) (close func(dismissed bool)) {
	if over == nil {
		win := zwindow.Current()
		if win == nil {
			win = zwindow.GetMain()
		}
		over = zwindow.TopView(win)
	}
	host := nearestContainer(over)
	if host == nil {
		zlog.Error("no container to pop up in:", over.Native().Hierarchy())
		return func(bool) {}
	}
	var oldFocus zview.View
	if win := zwindow.FromNativeView(over.Native()); win != nil {
		oldFocus = zwindow.TopView(win).Native().GetFocusedChildView(true)
	}
	if oldFocus == nil {
		oldFocus = over
	}
	nv := view.Native()
	isClosed := false
	nv.AddOnRemoveFunc(func() {
		isClosed = true
	})
	close = func(dismissed bool) {
		if isClosed {
			return
		}
		host.RemoveChild(view, true)
		oldFocus.Native().Focus(true)
		if closed != nil {
			closed(dismissed)
		}
	}
	nv.SetOutsidePressHandler(func() {
		close(true)
	})
	nv.SetKeyHandler(func(km zkeyboard.KeyMod, down bool) bool {
		if km.Key != zkeyboard.KeyEscape || km.Modifier != zkeyboard.ModifierNone {
			return false
		}
		if down {
			close(true)
		}
		return true
	})
	host.addPopup(view, align, marg, "", over)
	if focus != nil {
		ztimer.StartIn(0.1, func() {
			if !isClosed {
				focus.Native().Focus(true)
			}
		})
	}
	return close
}

// nearestContainer returns the ContainerView of view, or of its nearest parent with one.
func nearestContainer(view zview.View) *ContainerView {
	for nv := view.Native(); nv != nil; nv = nv.Parent() {
		cg, _ := nv.View.(ContainerGetter)
		if cg != nil {
			return cg.Container()
		}
	}
	return nil
}

func (v *ContainerView) Contains(view zview.View) bool {
	for _, c := range v.Cells {
		if c.View == view {
			return true
		}
	}
	return false
}

func (v *ContainerView) SetRect(rect zgeo.Rect) {
	// zlog.Info("CV SetRect2", v.ObjectName(), rect)
	v.CustomView.SetRect(rect)
	// zlog.Info("CV SetRect2", v.ObjectName(), v.CustomView.LocalRect())
	at := v.View.(Arranger) // in case we are a stack or something inheriting from ContainerView
	//	start := time.Now()
	at.ArrangeChildren()
	// d := time.Since(start)
	// if d > time.Millisecond*50 {
	// 	zlog.Info("CV SetRect2", v.ObjectName(), d)
	// }
}

func (v *ContainerView) CalculatedSize(total zgeo.Size) (s, max zgeo.Size) {
	s = v.MinSize()
	return s, zgeo.Size{}
}

// func (v *ContainerView) SetAsFullView(useableArea bool) {
// 	sm := zscreen.GetMain()
// 	r := sm.Rect
// 	if useableArea {
// 		r = sm.UsableRect
// 	}
// 	v.SetRect(r)
// 	v.SetMinSize(r.Size)
// }

func (v *ContainerView) ReadyToShow(beforeWindow bool) {
	v.CustomView.ReadyToShow(beforeWindow)
	// zlog.Info("Container Ready0", v.Hierarchy(), beforeWindow, v.InitialFocusedView != nil)
	if beforeWindow {
		return
	}
	if v.InitialFocusedView == nil {
		return
	}
	foc := v.Native().GetFocusedChildView(true)
	// zlog.Info("Container Ready1", v.Hierarchy(), foc != nil)
	if foc != nil {
		return
	}
	has := (v.InitialFocusedView == v.View)
	if !has {
		has = v.HasViewRecursive(v.InitialFocusedView)
	}
	// zlog.Info("Container Ready", v.Hierarchy(), has, zlog.Pointer(v.InitialFocusedView), zlog.Pointer(v.View))
	if has {
		v.InitialFocusedView.Native().Focus(true)
	}
}

func (v *ContainerView) ArrangeChildrenAnimated() {
	//        ZAnimation.Do(duration 0.6, animations  { [weak self] () in
	v.ArrangeChildren()
	//        })
}

func (v *ContainerView) ArrangeChild(c Cell, r zgeo.Rect) zgeo.Rect {
	if c.Alignment == zgeo.AlignmentNone {
		return zgeo.RectNull
	}
	ir := r.ExpandedD(-1) // -2?
	total := ir.Size
	var winSize zgeo.Size
	if c.IsPopup { // it can be as big as the window, not just v
		win := zwindow.FromNativeView(v.Native())
		if win == nil {
			return zgeo.RectNull
		}
		winSize = win.ContentRect().Size
		total = winSize
	}
	s, _ := c.View.CalculatedSize(total)
	if c.popupOver != nil { // over can be anywhere inside v, so get its rect relative to v
		r = c.popupOver.Native().AbsoluteRect()
		r.Pos.Subtract(v.AbsoluteRect().Pos)
	} else if c.RelativeToName != "" {
		rv, _ := v.FindCellWithName(c.RelativeToName)
		// zlog.Info("CV Arrange relname:", c.View.Native().Hierarchy(), c.RelativeToName, rv != nil)
		if rv != nil && rv.View != nil {
			r = rv.View.Rect()
		}
	}
	var rv = r.AlignPro(s, c.Alignment, c.Margin, c.MaxSize, c.MinSize)
	// if c.View != nil && c.View.ObjectName() == "left-pole" {
	// 	zlog.Info("ALIGN:", r, s, c.Alignment, c.Margin, "->", rv)
	// }
	if c.IsPopup { // it's in the top layer, so its rect is in window coordinates
		rv.Pos.Add(v.AbsoluteRect().Pos)
		rv = rv.MovedInto(zgeo.Rect{Size: winSize})
		c.View.SetRect(rv)
		c.View.Native().ShowTopLayer()
		return rv
	}
	c.View.SetRect(rv)
	return rv
}

func ContainerIsLoading(ct ChildrenOwner) bool {
	// zlog.Info("ContainerIsLoading1", ct.(zview.View).ObjectName(), len(ct.GetChildren(false)))
	for _, v := range ct.GetChildren(true) {
		// zlog.Info("ContainerIsLoading Child", v.ObjectName())
		iloader, got := v.(zimage.Loader)
		if got {
			loading := iloader.IsLoading()
			// zlog.Info("ContainerIsLoading image loading", v.ObjectName(), loading)
			if loading {
				return true
			}
		} else {
			ct, _ := v.(ChildrenOwner)
			// zlog.Info("CV Sub IsLoading:", v.ObjectName(), v.ObjectName(), ct != nil)
			if ct != nil {
				if ContainerIsLoading(ct) {
					// zlog.Info("ContainerIsLoading sub loading", len(ct.GetChildren(false)))
					return true
				}
			}
		}
	}
	// zlog.Info("ContainerIsLoading Done", ct.(View).ObjectName())
	return false
}

// WhenContainerLoaded waits for all sub-parts images etc to be loaded before calling done.
// done received waited=true if it had to wait
func WhenContainerLoaded(ct ChildrenOwner, done func(waited bool)) {
	// start := time.Now()
	ztimer.RepeatAtMostEvery(0.1, func() bool {
		if ContainerIsLoading(ct) {
			// zlog.Info("Wait:", ct.(View).ObjectName())
			return true
		}
		if done != nil {
			// zlog.Info("Waited:", time.Since(start), ct.(zview.View).ObjectName())
			done(true)
		}
		return false
	})
}

func (v *ContainerView) ArrangeChildren() {
	v.ArrangeAdvanced(false)
}

func (v *ContainerView) ArrangeAdvanced(freeOnly bool) {
	layouter, _ := v.View.(zview.Layouter)
	if layouter != nil {
		layouter.HandleBeforeLayout()
	}
	r := zgeo.Rect{Size: v.Rect().Size}.Plus(v.margin)
	for _, c := range v.Cells {
		if c.View == nil {
			continue
		}
		clayouter, _ := c.View.(zview.Layouter)
		if clayouter != nil {
			clayouter.HandleBeforeLayout()
		}
		if c.Alignment != zgeo.AlignmentNone && (!freeOnly || c.Free) {
			// zlog.Info("ArrangeAdvanced:", v.ObjectName(), v.Rect(), c.View.ObjectName(), c.View.Rect().Size, c.Alignment)
			v.ArrangeChild(c, r)
			at, _ := c.View.(Arranger) // we might be "inherited" by StackView or something
			if at != nil {
				at.ArrangeChildren()
			}
		}
	}
	if layouter != nil {
		layouter.HandleAfterLayout()
	}
	for _, c := range v.Cells {
		clayouter, _ := c.View.(zview.Layouter)
		if clayouter != nil {
			clayouter.HandleAfterLayout()
		}
	}
}

func (v *ContainerView) IsViewCollapsed(view zview.View) bool {
	cell, _ := v.FindCellWithView(view)
	if cell == nil {
		return false
	}
	return cell.Collapsed
}

func (v *ContainerView) CollapseChild(view zview.View, collapse bool, arrange bool) (changed bool) {
	cell, _ := v.FindCellWithView(view)
	if cell == nil {
		return false
	}
	changed = (cell.Collapsed != collapse)
	// if cell.View.ObjectName() == "xxx" {
	// zlog.Info("COLLAPSE:", collapse, "changed:", changed, "arrange:", arrange, v.Hierarchy(), view.ObjectName())
	// }
	if collapse {
		cell.View.Show(false)
	}
	nc, _ := view.(*zcustom.CustomView)

	if changed {
		cell.Collapsed = collapse
		if collapse {
			//detachFromContainer := false
			v.CustomView.RemoveChild(view, false)
			// if view.ObjectName() == "SL01@dash" {
			// 	zlog.Info("Collapse:", view.ObjectName())
			// }
			// v.RemoveChild(view)
			cell = nil // force this to avoid use from here on
			// zlog.Info("COLLAPSED:", view.ObjectName())
		} else {
			if nc != nil {
				nc.SetVisible(true)
			}
			v.AddChild(cell.View, nil)
		}
	}
	if arrange && v.IsPresented() {
		at := v.View.(Arranger) // we might be "inherited" by StackView or something
		at.ArrangeChildren()
	}
	if !collapse {
		cell.View.Show(true)
		zview.ExposeView(cell.View)
	}
	return changed
}

func (v *ContainerView) CollapseChildWithName(name string, collapse bool, arrange bool) bool {
	view, _ := v.FindViewWithName(name, false)
	// zlog.Info("Collapse:", name, collapse, view != nil)
	if view != nil {
		return v.CollapseChild(view, collapse, arrange)
	}
	return false
}

// ViewRangeChildren loops through *view's* children (if it's a container) calling foreach for each one.
// If foreach returns false it stops, and returns false itself
func ViewRangeChildren(view zview.View, subViews, includeCollapsed bool, foreach func(view zview.View) bool) bool {
	ct, _ := view.(ChildrenOwner)
	// zlog.Info("ContainerViewRangeChildren1:", view.Native().Hierarchy(), ct != nil)
	if ct == nil {
		return true // we return true here, as it wasn't a container
	}
	children := ct.GetChildren(includeCollapsed)
	for _, c := range children {
		if c == nil {
			zlog.Fatal("nil child in range", view.Native().Hierarchy())
		}
		cont := foreach(c)
		// zlog.Info("ContainerViewRangeChildren2:", c.ObjectName(), subViews, cont)
		if !cont {
			return false
		}
	}
	if !subViews {
		return true
	}
	for _, c := range children {
		if !ViewRangeChildren(c, subViews, includeCollapsed, foreach) {
			return false
		}
	}
	return true
}

func (v *ContainerView) RemoveNamedChild(name string, all, callRemoveFuncs bool) bool {
	for {
		removed := false
		for _, c := range v.Cells {
			if c.View == nil {
				continue
			}
			if c.View.ObjectName() == name {
				v.RemoveChild(c.View, callRemoveFuncs)
				removed = true
				if !all {
					return true
				}
			}
		}
		if !removed {
			return false
		}
	}
}

func (v *ContainerView) HasViewRecursive(view zview.View) bool {
	var has bool
	// zlog.Info("HasViewRecursive0:", reflect.TypeOf(v), reflect.TypeOf(v.View), ":", reflect.TypeOf(view))
	if v.View == view {
		return true
	}
	includeCollapsed := true
	recursive := true
	// zlog.Info("HasViewRecursive1:", zlog.Pointer(view), view.ObjectName())
	ViewRangeChildren(v.View, recursive, includeCollapsed, func(child zview.View) bool {
		// zlog.Info("HasViewRecursive:", view.ObjectName(), zlog.Pointer(view), "==", child.ObjectName(), zlog.Pointer(child))
		if child == view {
			has = true
			return false
		}
		return true
	})
	return has
}

func (v *ContainerView) FindViewWithName(name string, recursive bool) (zview.View, int) {
	return ContainerOwnerFindViewWithName(v, name, recursive)
}

func ContainerOwnerFindViewWithName(view zview.View, name string, recursive bool) (zview.View, int) {
	var found zview.View
	ct, _ := view.(ChildrenOwner)
	if ct == nil {
		var str string
		if view != nil {
			str = zstr.Spaced(view.Native().Hierarchy(), reflect.TypeOf(view))
		}
		zlog.Fatal("view is not container", str)
		return nil, -1
	}
	fi := -1
	i := 0
	includeCollapsed := true
	ViewRangeChildren(view, recursive, includeCollapsed, func(view zview.View) bool {
		// zlog.Info("FindViewWithName:", name, "==", view.ObjectName())
		if view.ObjectName() == name {
			found = view
			fi = i
			return false
		}
		i++
		return true
	})
	return found, fi
}

func (v *ContainerView) FindCellWithName(name string) (*Cell, int) {
	for i, c := range v.Cells {
		if c.View == nil {
			continue
		}
		if c.View.ObjectName() == name {
			return &v.Cells[i], i
		}
	}
	return nil, -1
}

func (v *ContainerView) FindCellWithView(view zview.View) (*Cell, int) {
	// zlog.Info("FindCellWithView:", zlog.Pointer(view), reflect.ValueOf(view).Type(), view != nil)
	zlog.Assert(view != nil)
	nv := view.Native()
	zlog.Assert(nv != nil)
	for i, c := range v.Cells {
		if c.View == nil {
			continue
		}
		// fmt.Printf("FindCellWithView: %d) %s %p == %p %v\n", i, c.View.ObjectName(), c.View.Native(), view.Native(), c.View.Native() == view.Native())
		// zlog.Info("FindCellWithView:", i, c.View.ObjectName(), reflect.TypeOf(c.View), reflect.TypeOf(view))
		if c.View.Native() == nv {
			return &v.Cells[i], i
		}
	}
	return nil, -1
}

func CellInParent(child zview.View) *Cell {
	co, _ := child.Native().Parent().View.(CellsOwner)
	if co == nil {
		return nil
	}
	cells := co.GetCells()
	for i, c := range *cells {
		if c.View == child {
			return &(*cells)[i]
		}
	}
	return nil
}

func (v *ContainerView) RemoveChild(subView zview.View, callRemoveFuncs bool) {
	v.DetachChild(subView)
	v.CustomView.RemoveChild(subView, callRemoveFuncs)
}

func (v *ContainerView) RemoveChildrenFunc(remove func(cell Cell) bool) {
	for i := 0; i < len(v.Cells); i++ {
		c := v.Cells[i]
		if remove(c) {
			v.CustomView.RemoveChild(c.View, true)
			zslices.RemoveAt(&v.Cells, i)
			i--
		}
	}
}

func (v *ContainerView) RemoveAllChildren() {
	for _, c := range v.Cells {
		if c.View == nil {
			continue
		}
		v.CustomView.RemoveChild(c.View, true)
	}
	v.Cells = v.Cells[:0]
}

func (v *ContainerView) DetachChild(subView zview.View) {
	for i, c := range v.Cells {
		if c.View == subView {
			zslices.RemoveAt(&v.Cells, i)
			break
		}
	}
}

func (v *ContainerView) ReplaceChild(child, with zview.View) {
	c, _ := v.FindCellWithView(child)
	if c == nil {
		zlog.Error("CV ReplaceChild: old not found:", child.Native().Hierarchy(), "in:", v.Hierarchy(), zdebug.CallingStackString())
		for _, c := range v.GetChildren(true) {
			fmt.Printf("Children: %s %p != %p %v\n", c.ObjectName(), c, child, c == child)
		}
		return
	}
	v.NativeView.ReplaceChild(child, with)
	c.View = with
}

// CollapseView collapses/uncollapses a view in its parent which is Collapsable type. (ContainerView)
func CollapseView(v zview.View, collapse, arrange bool) bool {
	p := v.Native().Parent()
	c := p.View.(Collapser) // crash if parent isn't ContainerView of some sort
	return c.CollapseChild(v, collapse, arrange)
}

// SortChildren re-arranges order of Cells with views in them.
// It does not curr
func (v *ContainerView) SortChildren(less func(a, b zview.View) bool) {
	sort.Slice(v.Cells, func(i, j int) bool {
		return less(v.Cells[i].View, v.Cells[j].View)
	})
}

func ChildView(v zview.View, path string) zview.View {
	if path == "" {
		return v
	}
	parts := strings.Split(path, "/")
	// zlog.Info("ViewChild:", v.ObjectName(), path)
	name := parts[0]
	if name == ".." {
		path = strings.Join(parts[1:], "/")
		parent := v.Native().Parent()
		if parent != nil {
			return ChildView(parent, path)
		}
		return nil
	}
	ct, _ := v.(ChildrenOwner)
	if ct == nil {
		zlog.Error("ChildView from non-container", v.Native().Hierarchy(), reflect.TypeOf(v))
		return nil
	}
	for _, ch := range ct.GetChildren(true) {
		// zlog.Info("Childs:", name, "'"+ch.ObjectName()+"'")
		if name == "*" || ch.ObjectName() == name {
			if len(parts) == 1 {
				return ch
			}
			path = strings.Join(parts[1:], "/")
			gotView := ChildView(ch, path)
			if gotView != nil || name != "*" {
				return gotView
			}
		}
	}
	return nil
}

func ArrangeChildrenAtRootContainer(view zview.View, toModalWindowRootOnly bool) {
	root := view.Native().RootParent(toModalWindowRootOnly)
	a, _ := root.View.(Arranger)
	if a != nil {
		a.ArrangeChildren()
		return
	}
}

func FocusNext(view zview.View, recursive, loop bool) {
	foc := view.Native().GetFocusedChildView(false)
	var first *zview.NativeView
	ViewRangeChildren(view, recursive, false, func(view zview.View) bool {
		if !view.Native().CanTabFocus() || !view.Native().IsShown() {
			return true
		}
		first = view.Native()
		if foc != nil && view == foc {
			foc = nil
			return true
		}
		if foc == nil {
			view.Native().Focus(true)
			first = nil
			return false
		}
		return true
	})
	if loop && first != nil {
		first.Focus(true)
	}
}

func DumpHierarchy(view zview.View, add string) {
	s, _ := view.CalculatedSize(zgeo.SizeD(4000, 4000))
	fmt.Println(add+view.ObjectName(), reflect.TypeOf(view), view.Rect().Size, s)
	co, _ := view.(CellsOwner)
	if co == nil {
		return
	}
	add += "  "
	for _, cell := range *co.GetCells() {
		if cell.View == nil {
			fmt.Println(add + "nil")
			continue
		}
		DumpHierarchy(cell.View, add)
	}
}

func (v *ContainerView) AddSearchItems(ctx context.Context, parent *zuiparts.SearchItem, searchText string, recursive bool) {
	// var name string
	// if zstr.HasPrefix(v.ObjectName(), "$labelize.stack.", &name) {
	// 	item := zuiparts.MakeSearchItem(zuiparts.StaticField, namexxx,xxx "", name)
	// 	got = append(got, item)
	// 	subPath := zuiparts.AddedPath(currentPath, zuiparts.StaticField, name, name)
	// 	for _, c := range v.Cells {
	// 		var post string
	// 		if c.View != nil {
	// 			if zstr.HasPrefix(c.View.ObjectName(), "$labelize.label.", &post) {
	// 				if post == ".$desc" {
	// 					sig, _ := c.View.(zuiparts.SearchableItemsGetter)
	// 					if sig != nil {
	// 						item := sig.GetSearchableItems(subPath)
	// 						got = append(got, item...)
	// 					}
	// 				}
	// 			} else {
	// 				sig, _ := c.View.(zuiparts.SearchableItemsGetter)
	// 				if sig != nil {
	// 					parts := sig.GetSearchableItems(subPath)
	// 					got = append(got, parts...)
	// 				}
	// 			}
	// 		}
	// 	}
	// 	return got
	// }
	si := parent.MakeChild("", zuiparts.FillerField, "", v.ObjectName(), "", reflect.TypeOf(v), v.ToolTip(), !recursive)
	if !recursive {
		return
	}
	for _, c := range v.Cells {
		if ctx.Err() != nil {
			return
		}
		if c.View != nil && c.View.Native().IsSearchable() {
			adder, _ := c.View.(zuiparts.SearchItemsAdder)
			if adder != nil {
				adder.AddSearchItems(ctx, si, searchText, recursive)
			}
		}
	}
	parent.AddIfMatch(si)
}

func (v *ContainerView) HandleShortcut(sc zkeyboard.KeyMod, inFocus bool) bool {
	// zlog.Info("HandleOutsideShortcutRecursively1", view.Native().Hierarchy(), hasFocus)
	// var handled bool
	// if hasFocus.IsUnknown() {
	// 	if view.Native().IsInAFocusedView() {
	// 		hasFocus = zbool.True
	// 	}
	// }
	focused := v.RootParent(true).GetFocusedChildView(true)
	isInFocus := (focused != nil && (focused == v || focused.Native().IsParentOf(&v.NativeView)))
	if v.CustomView.HandleShortcut(sc, isInFocus) {
		return true
	}
	includeCollapsed := false
	children := v.GetChildren(includeCollapsed)
	for _, childView := range children {
		handler, _ := childView.(zkeyboard.ShortcutHandler)
		if handler != nil {
			if handler.HandleShortcut(sc, isInFocus) {
				return true
			}
		}
	}
	return false
}

func ArrangeChildrenOptimized(v zview.View) {
	a := v.(Arranger)
	v.Native().SetJSStyle("display", "none")
	a.ArrangeChildren()
	v.Native().SetJSStyle("display", "")
}
