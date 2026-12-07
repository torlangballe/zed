//go:build zui

package zmenu

import (
	"context"
	"fmt"
	"math/rand"
	"path"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/torlangballe/zed/zui"
	"github.com/torlangballe/zed/zui/zalert"
	"github.com/torlangballe/zed/zui/zcanvas"
	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zcustom"
	"github.com/torlangballe/zed/zui/zgridlist"
	"github.com/torlangballe/zed/zui/zimage"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zkeyboard"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zpresent"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/ztextinfo"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/zdict"
	"github.com/torlangballe/zed/zutil/zfloat"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zkeyvalue"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zslices"
	"github.com/torlangballe/zed/zutil/ztimer"
	"github.com/torlangballe/zed/zutil/zwords"
)

type EditAction int

const (
	EditCreate EditAction = 1 << iota
	EditTypeName
	EditRename
	EditDelete
)

type MenuedOwner struct {
	View                      zview.View
	Name                      string   // Name is just used for setting View Object Name for debugging
	PopPos                    zgeo.Pos // either View or PopPos
	SelectedHandlerFunc       func(edited bool)
	StaticSelectedHandlerFunc func(id string)
	GetTitleFunc              func(itemCount int) string
	ActionHandlerFunc         func(id string)
	CreateItemsFunc           func() []MenuedOItem
	ClosedFunc                func()
	EditFunc                  func(item *MenuedOItem, action EditAction)
	RowFormat                 string // if set, item names are shown with $N replaced by name and $V by value
	PluralableWord            string // if set, used instead of GetTitle, and pluralized
	TitleForNoneSelected      string
	TitleIsValueIfOne         bool   // if set and IsMultiple, name of value used as title if only one set
	TitleIsAll                string // if != "", all items are listed in title, separated by TitleIsAll string
	Font                      *zgeo.Font
	ImagePath                 string
	IsStatic                  bool // if set, user can't set a different value, but can press and see them. Shows number of items
	IsMultiple                bool
	HasLabelColor             bool
	ShowZeroAsEmpty           bool
	SetTitle                  bool
	StoreKey                  string
	BGColor                   zgeo.Color
	TextColor                 zgeo.Color
	HoverColor                zgeo.Color
	MinWidth                  float64
	DefaultSelected           any
	popupItems                []MenuedOItem
	fixedItems                []MenuedOItem
	hasShortcut               bool
	currentPopupStack         *zcontainer.StackView
	currentList               *zgridlist.GridListView // the popup's list while it is open
	needsSave                 bool
	isRemoved                 bool
}

type MenuedOItem struct {
	Name        string
	Value       any
	Selected    bool
	LabelColor  zgeo.Color
	TextColor   zgeo.Color
	Shortcut    zkeyboard.KeyMod
	IsDisabled  bool
	IsAction    bool
	IsSeparator bool
	IsDebug     bool
	Function    func()
}

var (
	MenuedOItemSeparator        = MenuedOItem{IsSeparator: true}
	MenuedOwnerDefaultBGColor   = zstyle.ColCur(zgeo.ColorNew(0.92, 0.91, 0.90, 1), zgeo.ColorNew(0.22, 0.22, 0.2, 1))
	MenuedOwnerDefaultTextColor = zstyle.GrayCur(0.1, 0.9)
	//	MenuedOwnerDefaultHightlightColor = zstyleColF(zgeo.ColorNewGray(0, 0.7), zgeo.ColorNewGray(1, 0.7))
	MenuedOwnerDefaultHightlightColor = zstyle.ColCur(zgeo.ColorNew(0.035, 0.29, 0.85, 1), zgeo.ColorNew(0.8, 0.8, 1, 1))
	menuOwnersMap                     = map[zview.View]*MenuedOwner{}
)

func NewMenuedOwner() *MenuedOwner {
	o := &MenuedOwner{}
	o.Init()
	return o
}

func (o *MenuedOwner) Init() {
	o.Font = zgeo.FontNice(zgeo.FontDefaultSize, zgeo.FontStyleNormal)
	o.HoverColor = MenuedOwnerDefaultHightlightColor()
	o.BGColor = MenuedOwnerDefaultBGColor()
	o.TextColor = MenuedOwnerDefaultTextColor()
}

func MenuedAction(name string, val any) MenuedOItem {
	var item MenuedOItem
	item.Name = name
	item.Value = val
	item.IsAction = true
	return item
}

func MenuedItem(name string) MenuedOItem {
	var item MenuedOItem
	item.Name = name
	return item
}

func MenuedFuncAction(name string, f func()) MenuedOItem {
	return MenuedSCFuncAction(name, zkeyboard.KeyNone, zkeyboard.ModifierNone, f)
}

func MenuedSCFuncAction(name string, scKey zkeyboard.Key, mod zkeyboard.Modifier, f func()) MenuedOItem {
	var item MenuedOItem
	item.Name = name
	item.Value = rand.Int31()
	item.IsAction = true
	item.Function = f
	item.Shortcut = zkeyboard.KMod(scKey, mod)
	return item
}

func (m *MenuedOItem) SetShortcut(key zkeyboard.Key, mods zkeyboard.Modifier) {
	s := zkeyboard.KMod(key, mods)
	m.Shortcut = s
}

func (o *MenuedOwner) PopInPos(pos zgeo.Pos, items []MenuedOItem) {
	o.UpdateMenuedItems(items)
	o.Build(nil)
	o.PopPos = pos
	o.popup()
}

func (o *MenuedOwner) IsKeyStored() bool {
	if o.StoreKey == "" {
		return false
	}
	_, got := zkeyvalue.DefaultStore.GetDict(o.StoreKey)
	return got
}

func (o *MenuedOwner) Build(view zview.View) {
	if view != nil && o.View == nil {
		view.Native().AddOnRemoveFunc(func() {
			o.isRemoved = true
		})
	}
	spo, _ := view.(zview.SubPartOwner)
	if spo != nil {
		spo.SetSubPart(o)
	}
	view.Native().SetSearchable(true)
	o.View = view
	if view != nil {
		f := func() { // SetPressedDownHandler doesn't fire for some reaspm. so using SetPressedHandler.
			o.MinWidth = view.Rect().Size.W
			o.popup()
		}
		view.Native().SetPressedHandler("", zkeyboard.ModifierNone, f)
		view.Native().SetPressedHandler("", zkeyboard.ModifierAlt, f)
	}
	if o.CreateItemsFunc != nil {
		o.fixedItems = o.CreateItemsFunc()
	}
	items := o.fixedItems
	if !o.needsSave && o.StoreKey != "" {
		dict, got := zkeyvalue.DefaultStore.GetDict(o.StoreKey)
		if got {
			for i, item := range items {
				str := fmt.Sprint(item.Value)
				_, items[i].Selected = dict[str]
			}
		}
	}
	if o.DefaultSelected != nil {
		var selected bool
		var def *MenuedOItem
		for i, item := range items {
			if item.Selected {
				selected = true
				break
			}
			if reflect.DeepEqual(item.Value, o.DefaultSelected) {
				def = &items[i]
			}
		}
		if !selected && def != nil {
			selected = true
			def.Selected = true
		}
	}
	o.UpdateMenuedItems(items)
	if view != nil {
		view.Native().AddOnRemoveFunc(func() {
			delete(menuOwnersMap, view)
		})
		menuOwnersMap[view] = o
	}
	if o.SelectedHandlerFunc != nil {
		o.SelectedHandlerFunc(false)
	}
}

func OwnerForView(view zview.View) *MenuedOwner {
	return menuOwnersMap[view]
}

func (o *MenuedOwner) SelectedItem() *zdict.Item {
	sitems := o.SelectedItems()
	if len(sitems) == 0 {
		return nil
	}
	si := sitems[0]
	return &si
}

func (o *MenuedOwner) SelectedValue() any {
	item := o.SelectedItem()
	if item == nil {
		return nil
	}
	return item.Value
}

func (o *MenuedOwner) SelectedValues() []any {
	var sel []any
	for _, item := range o.SelectedItems() {
		sel = append(sel, item.Value)
	}
	return sel
}

func (o *MenuedOwner) SelectedItems() zdict.Items {
	var sitems zdict.Items
	for _, item := range o.fixedItems {
		if item.Selected {
			sitems = append(sitems, zdict.Item{Name: item.Name, Value: item.Value})
		}
	}
	return sitems
}

func (o *MenuedOwner) Empty() {
	o.fixedItems = o.fixedItems[:0]
}

func (o *MenuedOwner) SetTitleText(text string) {
	if o.View != nil && o.SetTitle || o.TitleIsValueIfOne || o.TitleIsAll != "" || o.PluralableWord != "" || o.GetTitleFunc != nil {
		ts, got := o.View.(ztextinfo.TextSetter)
		if got {
			ts.SetText(text)
		}
	}
}

func (o *MenuedOwner) UpdateTitleAndImage() {
	var nstr string
	if o.IsMultiple && !o.IsStatic {
		if o.TitleIsAll != "" {
			var s []string
			for _, i := range o.fixedItems {
				if !i.IsAction && !i.IsSeparator && i.Selected {
					s = append(s, i.Name)
				}
			}
			o.SetTitleText(strings.Join(s, o.TitleIsAll))
			return
		}
		var count, total int
		for _, i := range o.fixedItems {
			if !i.IsAction && !i.IsSeparator {
				if i.Selected {
					count++
				}
				total++
			}
		}
		if count == 0 && o.TitleForNoneSelected != "" {
			o.SetTitleText(o.TitleForNoneSelected)
			return
		}
		if !(o.TitleIsValueIfOne && count == 1) {
			if o.PluralableWord != "" {
				// if count > 0 {
				nstr = zwords.Pluralize(o.PluralableWord, count)
				// }
			} else if o.GetTitleFunc != nil {
				nstr = o.GetTitleFunc(count)
			} else {
				if count != 0 || !o.ShowZeroAsEmpty {
					nstr = strconv.Itoa(count)
				}
			}
			o.SetTitleText(nstr)
			return
		}
	}
	if o.GetTitleFunc != nil {
		nstr = o.GetTitleFunc(len(o.fixedItems))
		o.SetTitleText(nstr)
		return
	}
	var spath, sval string
	item := o.SelectedItem()

	if item != nil && item.Value != nil {
		sval = fmt.Sprint(item.Value)
		if o.ImagePath != "" {
			spath = path.Join(o.ImagePath, sval+".png")
		}
		nstr = getRowString(o.RowFormat, *item)
	}
	o.SetTitleText(nstr)
	if o.ImagePath != "" {
		io := o.View.(zimage.Owner)
		io.SetImage(nil, spath, nil)
	}
}

// MOItemsFromZDictItemsAndValues creates MenuedOItem slice from zdict Items and a slice or single value of anything
func MOItemsFromZDictItemsAndValues(enum zdict.Items, values any, isActions bool) []MenuedOItem {
	var mItems []MenuedOItem
	var vals []any
	rval := reflect.ValueOf(values)
	if rval.Kind() != reflect.Slice {
		vals = []any{values}
	} else {
		for j := 0; j < rval.Len(); j++ {
			vals = append(vals, rval.Index(j).Interface())
		}
	}
	for _, item := range enum {
		var m MenuedOItem
		sitem := fmt.Sprint(item.Value)
		for _, v := range vals {
			if reflect.DeepEqual(item.Value, v) || sitem == fmt.Sprint(v) {
				m.Selected = true
				break
			}
		}
		m.IsAction = isActions
		m.Name = item.Name
		m.Value = item.Value
		mItems = append(mItems, m)
	}
	return mItems
}

func (o *MenuedOwner) UpdateItems(items zdict.Items, values any, isAction bool) {
	mitems := MOItemsFromZDictItemsAndValues(items, values, isAction)
	o.UpdateMenuedItems(mitems)
}

func (o *MenuedOwner) AddMOItem(item MenuedOItem) {
	o.fixedItems = append(o.fixedItems, item)
}

func (o *MenuedOwner) AddSeparator() {
	var i MenuedOItem
	i.IsSeparator = true
	o.AddMOItem(i)
}

func (o *MenuedOwner) UpdateMenuedItems(items []MenuedOItem) {
	o.fixedItems = items
	o.UpdateTitleAndImage()
}

func (o *MenuedOwner) ChangeSelected(val any, selected, edited bool) {
	for i, item := range o.getItems() {
		if reflect.DeepEqual(item.Value, val) {
			o.fixedItems[i].Selected = selected
			o.UpdateTitleAndImage()
			if o.SelectedHandlerFunc != nil {
				o.SelectedHandlerFunc(edited)
			}
			return
		}
	}
}

func (o *MenuedOwner) SetSelectedValuesAndEdited(vals []any, edited, callHandler bool) {
outer:
	for i, item := range o.getItems() {
		for j, v := range vals {
			if reflect.DeepEqual(item.Value, v) {
				o.fixedItems[i].Selected = true
				zslices.RemoveAt(&vals, j)
				continue outer
			}
		}
		o.fixedItems[i].Selected = false
	}
	o.UpdateTitleAndImage()
	if callHandler && o.SelectedHandlerFunc != nil {
		o.SelectedHandlerFunc(edited)
	}
}

func (o *MenuedOwner) SetSelectedValues(vals []any) {
	o.SetSelectedValuesAndEdited(vals, false, true)
}

func (o *MenuedOwner) SetSelectedValue(val any) {
	o.SetSelectedValues([]any{val})
}

func (o *MenuedOwner) RegenerateItems() {
	o.getItems()
}

func (o *MenuedOwner) getItems() []MenuedOItem {
	items := o.fixedItems
	if o.CreateItemsFunc != nil {
		items = o.CreateItemsFunc()
		o.fixedItems = items
	}
	if zkeyboard.ModifiersAtPress != zkeyboard.ModifierAlt {
		items = zslices.FilteredFunc(items, func(i MenuedOItem) bool {
			if strings.HasSuffix(i.Name, "†") && !i.Selected {
				return false
			}
			return true
		})
	}
	items = zslices.Copy(items)
	if o.RowFormat != "" {
		for i, item := range items {
			if !item.IsSeparator {
				items[i].Name = getRowString(o.RowFormat, zdict.Item{Name: item.Name, Value: item.Value})
			}
		}
	}
	if o.EditFunc != nil {
		if o.CreateItemsFunc == nil {
			for i, item := range items {
				if item.IsSeparator {
					items = o.fixedItems[:i]
					break
				}
			}
		}
		name := "item"
		var item MenuedOItem
		o.EditFunc(&item, EditTypeName)
		if item.Name != "" {
			name = item.Name
		}
		items = append(items, MenuedOItemSeparator)
		add := MenuedFuncAction("Add "+name, func() {
			zalert.PromptForText("Name of "+name, "", func(s string) {
				var nitem MenuedOItem
				nitem.Name = s
				o.EditFunc(&nitem, EditCreate)
				items = append([]MenuedOItem{nitem}, items...)
				for i, item := range items {
					if item.IsSeparator { // sort until separator
						sort.Slice(items[:i], func(i, j int) bool {
							return strings.Compare(items[i].Name, items[j].Name) < 0
						})
						break
					}
				}
			})
		})
		items = append(items, add)
		sel := o.SelectedItem()
		if sel != nil && sel.Value != nil && !reflect.ValueOf(sel.Value).IsZero() {
			rename := MenuedFuncAction(`Rename "`+sel.Name+`"`, func() {
				zalert.PromptForText("Change name of "+sel.Name, sel.Name, func(answer string) {
					_, si := o.itemForValue(sel.Value)
					zlog.Assert(si != -1)
					items[si].Name = answer
					o.EditFunc(&items[si], EditRename)
					o.UpdateTitleAndImage()
				})
			})
			del := MenuedFuncAction(`Delete "`+sel.Name+`"…`, func() {
				zalert.Ask(`Do you want to delete the region "`+sel.Name+`"?`, func(ok bool) {
					if !ok {
						return
					}
					_, si := o.itemForValue(sel.Value)
					zlog.Assert(si != -1)
					o.EditFunc(&items[si], EditDelete)
					zslices.RemoveAt(&items, si)
				})
			})
			items = append(items, rename, del)
		}
		items = zslices.Copy(items)
	}
	return items
}

func (o *MenuedOwner) itemForValue(value any) (*MenuedOItem, int) {
	for i, item := range o.fixedItems {
		if reflect.DeepEqual(item.Value, value) {
			return &o.fixedItems[i], i
		}
	}
	return nil, -1
}

func (o *MenuedOwner) ChangeNameForValue(name string, value any) {
	if zlog.ErrorIf(value == nil, o.View.ObjectName()) {
		return
	}
	for i, item := range o.fixedItems {
		if reflect.DeepEqual(item.Value, value) {
			o.fixedItems[i].Name = name
			return
		}
	}
	zlog.Error("no value to change name for")
}

const (
	gap           = 4
	colorWidth    = 20
	imageWidth    = 40
	checkWidth    = 14
	shortcutWidth = 28
	topMarg       = 6
	bottomMarg    = 2
	rightMarg     = 4
)

func (o *MenuedOwner) popup() {
	o.popupScrolledTo("", nil)
}

// popupScrolledTo opens the popup. If shown isn't nil, it scrolls to the row for item name crumb, and calls shown with the
// row's view (nil if there is no such row) once the popup is presented.
func (o *MenuedOwner) popupScrolledTo(crumb string, shown func(row zview.View)) {
	allAction := true
	o.hasShortcut = false
	setItems := func() { o.popupItems = o.getItems() }
	if shown != nil { // opened by search navigation: get all items, like the search did, so the row searched for is there
		zuiparts.WithSearchItemsMode(setItems)
	} else {
		setItems()
	}
	for _, item := range o.popupItems {
		if !item.IsAction {
			allAction = false
		}
		if item.Shortcut.Key != zkeyboard.KeyNone {
			o.hasShortcut = true
		}
	}
	stack := zcontainer.StackViewVert("menued-pop-stack")
	o.currentPopupStack = stack
	stack.SetMargin(zgeo.RectFromXY2(0, topMarg, 0, -bottomMarg))
	list := zgridlist.NewView("menu-list")
	o.currentList = list
	list.SetMargin(zgeo.RectFromXY2(0, 0, -8, 0))
	list.FocusWidth = 0
	list.JSSet("className", "znofocus")
	stack.SetBGColor(o.BGColor)
	list.MultiSelectable = o.IsMultiple
	list.Selectable = !o.IsMultiple
	list.HoverColor = o.HoverColor
	list.BorderColor.Valid = false
	list.SelectColor = zgeo.ColorClear
	list.PressedColor = zgeo.ColorClear
	list.CellColor = o.BGColor
	list.MakeFullSize = true
	list.MaxColumns = 1
	list.MultiplyColorAlternate = 1
	list.CurrentHoverID = "0"
	list.BorderColor = zgeo.Color{}
	list.DeselectOnEscape = false
	list.CellColorFunc = func(id string) zgeo.Color {
		i := list.IndexOfID(id)
		if o.popupItems[i].IsDebug {
			return zstyle.DebugBackgroundColor()
		}
		return list.CellColor
	}
	stack.Add(list, zgeo.TopLeft|zgeo.Expand)
	lineHeight := o.Font.LineHeight() + 6
	list.CellHeightFunc = func(id string) float64 {
		i, _ := strconv.Atoi(id)
		if o.popupItems[i].IsSeparator {
			return 1
		}
		return lineHeight
	}
	list.CellCountFunc = func() int {
		return len(o.popupItems)
	}
	list.IDAtIndexFunc = func(i int) string {
		return strconv.Itoa(i)
	}
	list.UpdateCellSelectionFunc = o.updateCellSelection

	for i, item := range o.popupItems {
		if item.IsDisabled {
			list.DisabledCells[strconv.Itoa(i)] = true
		}
	}
	rm := float64(rightMarg)
	if o.HasLabelColor {
		rm += 24
	}
	list.CreateCellFunc = o.createRow
	var max string
	for _, item := range o.popupItems {
		if len(item.Name) > len(max) {
			max = item.Name
		}
	}
	w := ztextinfo.WidthOfString(max, o.Font) * 1.1
	if !allAction && !o.IsStatic {
		w += checkWidth + gap
	}
	if o.ImagePath != "" {
		w += imageWidth + gap
	}
	if o.hasShortcut {
		w += shortcutWidth + gap
	}
	w += 40 // test
	zfloat.Maximize(&w, o.MinWidth)
	list.SetMinSize(zgeo.SizeD(w, 0))
	if len(o.popupItems) < 20 {
		list.ShowBar = false
	}
	var typing typeAheadState
	list.HandleKeyFunc = func(km zkeyboard.KeyMod, down bool) bool {
		if km.Key.IsReturnish() {
			// GridListView has already put the hovered row in its selection and cleared the hover, without calling the handler
			ids := list.SelectedIDs()
			if len(ids) == 1 {
				list.SelectCell(ids[0], true, false, nil)
				return true
			}
			if list.CurrentHoverID != "" {
				list.SelectCell(list.CurrentHoverID, true, false, nil)
				return true
			}
		}
		for i, item := range o.popupItems {
			if item.Shortcut.Key == km.Key && item.Shortcut.Modifier == km.Modifier {
				list.SelectCell(strconv.Itoa(i), true, false, nil)
				return true
			}
		}
		return o.typeAhead(list, km, down, &typing)
	}
	list.HandleSelectionChangedFunc = func() {
		if o.IsStatic {
			if o.StaticSelectedHandlerFunc != nil {
				ids := list.SelectedIDs()
				if len(ids) == 1 {
					o.StaticSelectedHandlerFunc(ids[0])
				}
			}
			return
		}
		ids := list.SelectedIDs()
		if len(ids) == 1 {
			i, _ := strconv.Atoi(ids[0])
			item := o.popupItems[i]
			if item.IsSeparator {
				zpresent.Close(stack, false, nil)
				return
			}
			if item.IsAction {
				// o.popupItems[i].Selected = false
				if item.Function != nil {
					zpresent.Close(stack, false, nil)
					item.Function()
					// o.getItems() // getItems+UpdateTitleAndImage assumes things; Entire view owning menu might be gone... removing to see what will happen
					// o.UpdateTitleAndImage()
					if !o.isRemoved {
						o.getItems()
						o.UpdateTitleAndImage()
					}
				} else if o.ActionHandlerFunc != nil {
					id := item.Value.(string)
					zpresent.Close(stack, false, nil)
					o.ActionHandlerFunc(id)
					if !o.isRemoved {
						o.getItems()
						o.UpdateTitleAndImage()
					}
				}
				return
			}
		}
		if !o.IsMultiple && len(ids) != 1 { // a single select menu always has a selection, so don't clear it
			return
		}
		oldSelected := map[string]bool{}
		if !o.IsMultiple {
			for i := range o.popupItems {
				if o.popupItems[i].Selected {
					oldSelected[strconv.Itoa(i)] = true
				}
				o.popupItems[i].Selected = false
			}
		}
		if len(ids) == 1 {
			i, _ := strconv.Atoi(ids[0])
			o.popupItems[i].Selected = !o.popupItems[i].Selected
			list.LayoutCells(true)
			if !o.IsMultiple {
				zpresent.Close(stack, false, nil)
			}
		}
		for _, id := range ids {
			oldSelected[id] = true
		}
		for _, pitem := range o.popupItems {
			for j, sitem := range o.fixedItems {
				if reflect.DeepEqual(pitem.Value, sitem.Value) {
					o.fixedItems[j].Selected = pitem.Selected
					break
				}
			}
		}
		for id := range oldSelected {
			list.UpdateCellSelectionFunc(list, id)
		}
		if o.SelectedHandlerFunc != nil {
			o.SelectedHandlerFunc(true)
		}
		o.UpdateTitleAndImage() // do this after select handler, as it calls getItems() which might clear selection
		list.UnselectAll(false)
		o.saveToStore()
	}
	att := zpresent.AttributesDefault()
	att.Modal = true
	att.ModalDimBackground = false
	att.ModalCloseOnOutsidePress = true
	att.ModalDropShadows[0].Delta = zgeo.SizeBoth(1)
	att.ModalDropShadows[0].Blur = 2
	att.ModalDismissOnEscapeKey = true
	stack.SetStroke(1, zgeo.ColorNewGray(0.5, 1), false)
	pos := o.PopPos
	if o.View != nil {
		nv := o.View.Native()
		pos = nv.AbsoluteRect().Pos
		att.PlaceOverView = o.View                  // so it's presented in o.View's window, not the focused one
		if shown == nil && len(o.popupItems) < 20 { // not scrolling, so row positions are known before layout
			index, rowTop, rowH, found := o.selectedRowTop(list)
			if found { // put the selected row over the button. Alignment makes pos the popup's top-left corner
				pos.Y -= rowTop - (nv.Rect().Size.H-rowH)/2
				att.Alignment = zgeo.Right | zgeo.Bottom
				list.CurrentHoverID = strconv.Itoa(index)
			}
		}
	}
	att.Pos = &pos
	//	list.Focus(true)
	att.PresentedFunc = func(win *zwindow.Window) {
		if win == nil {
			if shown != nil {
				shown(nil)
			}
			return
		}
		ztimer.StartIn(0.1, func() {
			list.Focus(true)
		})
		if shown != nil {
			shown(list.ScrollToCellAndLayout(o.rowIDForCrumb(crumb)))
		}
	}
	att.ClosedFunc = func(dismissed bool) {
		o.currentList = nil
		if !dismissed || o.IsMultiple { // if multiple, we handle any select/deselect done
			o.UpdateTitleAndImage()
			if o.ClosedFunc != nil {
				o.ClosedFunc()
			}
			o.UpdateTitleAndImage()
		}
	}
	zpresent.PresentView(stack, att)
}

// typeAheadState collects characters typed in quick succession, to find the item whose name starts with them.
type typeAheadState struct {
	typed string
	last  time.Time
}

// find returns the index of the next name that starts with the characters typed, starting after current (-1 for none),
// skipping those skip returns true for. handled is true if km was a character it consumed, even if nothing matched, and
// index is -1 if nothing did. Typing the same character repeatedly cycles through the names starting with it.
func (t *typeAheadState) find(names []string, skip func(i int) bool, current int, km zkeyboard.KeyMod, down bool) (index int, handled bool) {
	r := rune(km.Key)
	if !down || km.Modifier&^zkeyboard.ModifierShift != 0 || km.Key >= zkeyboard.KeyReturn || !unicode.IsPrint(r) || (r == ' ' && t.typed == "") {
		return -1, false
	}
	now := time.Now()
	if now.Sub(t.last) > time.Second {
		t.typed = ""
	}
	t.last = now
	t.typed += strings.ToLower(string(r))
	chars := []rune(t.typed)
	cycle := len(chars) > 1 && strings.Trim(t.typed, string(chars[:1])) == "" // same character repeated
	prefix := t.typed
	if cycle {
		prefix = string(chars[:1])
	}
	start := 0
	if current >= 0 && (cycle || len(chars) == 1) {
		start = current + 1
	}
	n := len(names)
	for k := 0; k < n; k++ {
		i := (start + k) % n
		if skip(i) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(names[i]), prefix) {
			return i, true
		}
	}
	return -1, true
}

// typeAhead moves the popup's hover row to the row found by typing km, and returns true if km was a character it handled.
func (o *MenuedOwner) typeAhead(list *zgridlist.GridListView, km zkeyboard.KeyMod, down bool, t *typeAheadState) bool {
	names := make([]string, len(o.popupItems))
	for i, item := range o.popupItems {
		names[i] = item.Name
	}
	skip := func(i int) bool {
		item := o.popupItems[i]
		return item.IsSeparator || item.IsDisabled || list.DisabledCells[strconv.Itoa(i)]
	}
	cur, err := strconv.Atoi(list.CurrentHoverID)
	if err != nil {
		cur = -1
	}
	i, handled := t.find(names, skip, cur, km, down)
	if i != -1 {
		id := strconv.Itoa(i)
		list.SetHoverID(id)
		list.ScrollToCellAndLayout(id)
	}
	return handled
}

// selectedRowTop returns the index of the first selected item's row, its y from the top of the popup, and its height.
func (o *MenuedOwner) selectedRowTop(list *zgridlist.GridListView) (index int, top, height float64, found bool) {
	top = topMarg
	for i, item := range o.popupItems {
		h := list.CellHeightFunc(strconv.Itoa(i))
		if item.Selected && !item.IsAction && !item.IsSeparator {
			return i, top, h, true
		}
		top += h
	}
	return 0, 0, 0, false
}

// markPopupRow places a search match overlay over row in stack. It's a free child of stack, so it is
// removed with the popup, and it isn't interactive, so the row can still be pressed.
// NavigateWithin opens the popup for a menu/<item name> crumbPath, scrolled to the row, and calls done with the row's view.
// The row is marked by the caller, using FindChildWithCrumbs to find it.
func (o *MenuedOwner) NavigateWithin(crumbPath, searchText string, done func(subView zview.View, crumbPathLeft string)) {
	if zuiparts.ExtractCrumb(&crumbPath) != "menu" {
		done(nil, crumbPath)
		return
	}
	crumb := zuiparts.ExtractCrumb(&crumbPath)
	if o.View != nil {
		o.MinWidth = o.View.Rect().Size.W
	}
	o.popupScrolledTo(crumb, func(row zview.View) {
		done(row, crumbPath)
	})
}

// FindChildWithCrumbs finds the row view in a menu/<item name> crumbPath, if the popup is open and the row is created.
func (o *MenuedOwner) FindChildWithCrumbs(rootView zview.View, crumbPath string) (child zview.View, crumbPathLeft string, dir zgeo.Alignment) {
	rest := crumbPath
	if o.currentList == nil || zuiparts.ExtractCrumb(&rest) != "menu" {
		return nil, crumbPath, zgeo.AlignmentNone
	}
	id := o.rowIDForCrumb(zuiparts.ExtractCrumb(&rest))
	if id == "" {
		return nil, crumbPath, zgeo.AlignmentNone
	}
	if rest != "" {
		id += "/" + rest
	}
	child, crumbPathLeft, dir = o.currentList.FindChildWithCrumbs(o.currentList, id)
	if child == nil {
		return nil, crumbPath, dir
	}
	return child, crumbPathLeft, dir
}

// rowIDForCrumb returns the id of the open popup's row for the item named crumb, or "" if it has none.
// The name is the crumb, not the index, as the items when searching can differ from the ones when opening,
// like actions that need a selection.
func (o *MenuedOwner) rowIDForCrumb(crumb string) string {
	for i, item := range o.popupItems {
		if item.Name == crumb {
			return strconv.Itoa(i)
		}
	}
	return ""
}

func (o *MenuedOwner) ClosePopup() {
	if o.currentPopupStack != nil {
		zpresent.Close(o.currentPopupStack, false, nil)
	}
}

func (o *MenuedOwner) HandleShortcut(sc zkeyboard.KeyMod, inFocus bool) bool {
	items := o.getItems()
	for i, item := range items {
		if item.IsDisabled {
			continue
		}
		if item.Shortcut.Matches(sc) {
			if o.CreateItemsFunc != nil {
				// o.items = o.CreateItemsFunc() // we need to re-generate menu items -- done in getItems above
				item = items[i]
				if item.Function != nil {
					go item.Function()
					return true
				}
				zlog.Assert(o.ActionHandlerFunc != nil)
				id := item.Value.(string)
				o.ActionHandlerFunc(id)
				return true
			}
		}
	}
	return false
}

func (o *MenuedOwner) updateCellSelection(grid *zgridlist.GridListView, id string) {
	// zlog.Info("updateCellSelection:", id)
	i, _ := strconv.Atoi(id)
	if zlog.ErrorIf(i >= len(o.popupItems), i, len(o.popupItems), o.Name) {
		return
	}
	item := o.popupItems[i]
	col := o.TextColor
	if grid.IsHoverCell(id) {
		col = grid.HoverColor.ContrastingGray()
	} else if item.TextColor.Valid {
		col = item.TextColor
	}
	if item.IsDisabled || o.IsStatic {
		col.SetOpacity(0.5)
	}
	v := grid.CellView(id)
	zcontainer.ViewRangeChildren(v, false, false, func(view zview.View) bool {
		label, _ := view.(*zlabel.Label)
		if label != nil {
			label.SetColor(col)
			if label.ObjectName() == "status" {
				str := ""
				if item.Selected {
					str = "√"
				}
				label.SetText(str)
			}
		}
		return true
	})
}

func (o *MenuedOwner) createRow(grid *zgridlist.GridListView, id string) zview.View {
	v := zcontainer.New("id")
	i, _ := strconv.Atoi(id)
	item := o.popupItems[i]
	if item.IsSeparator {
		v.SetDrawHandler(func(rect zgeo.Rect, canvas *zcanvas.Canvas, view zview.View) {
			canvas.SetColor(zstyle.DefaultBGColor())
			canvas.StrokeHorizontal(rect.Min().X, rect.Max().X+1, rect.Center().Y+1, 1, zgeo.PathLineButt)
			canvas.SetColor(zstyle.DefaultFGColor())
			canvas.StrokeHorizontal(rect.Min().X, rect.Max().X+1, rect.Center().Y, 1, zgeo.PathLineButt)
		})
		return v
	}
	marg := zgeo.SizeD(4, 0)

	if !item.IsAction {
		status := zlabel.New("")
		status.SetObjectName("status")
		status.SetFont(o.Font)
		if item.Selected {
			status.SetText("√")
		}
		v.Add(status, zgeo.CenterLeft, marg)
	}
	marg.W += 20
	title := zlabel.New(item.Name)
	title.SetText(item.Name)
	title.SetObjectName("title")
	font := *o.Font
	if item.IsAction {
		font.Style = zgeo.FontStyleItalic
	}
	title.SetFont(&font)
	v.Add(title, zgeo.CenterLeft, marg)

	marg.W = 8

	if o.ImagePath != "" {
		sval := fmt.Sprint(item.Value)
		spath := path.Join(o.ImagePath, sval+".png")
		iv := zimageview.NewWithCachedPath(spath, zgeo.SizeD(32, 20))
		iv.DownsampleImages = true
		v.Add(iv, zgeo.CenterRight, marg)
		marg.W += gap + imageWidth
	}
	if o.HasLabelColor {
		if item.LabelColor.Valid {
			cv := zcustom.NewView(id)
			col := item.LabelColor
			if item.IsDisabled {
				col.SetOpacity(0.5)
			}
			cv.SetMinSize(zgeo.SizeD(colorWidth, 12))
			cv.SetBGColor(col)
			cv.SetCorner(2)
			cv.SetObjectName("color-label")
			v.Add(cv, zgeo.CenterRight, marg)

		}
		marg.W += gap + colorWidth
	}
	if o.hasShortcut {
		singleLetterKey := false
		str := item.Shortcut.AsString(singleLetterKey)
		keyLabel := zlabel.New(str)
		title.SetObjectName("shortcut")
		font := o.Font
		font.Style = zgeo.FontStyleBold
		keyLabel.SetFont(font)
		v.Add(keyLabel, zgeo.CenterRight, marg)
		marg.W += gap + shortcutWidth
	}
	return v
}

func (o *MenuedOwner) saveToStore() {
	if o.StoreKey != "" {
		dict := zdict.Dict{}
		for _, item := range o.fixedItems {
			if item.Selected {
				str := fmt.Sprint(item.Value)
				dict[str] = true
			}
		}
		zkeyvalue.DefaultStore.SetDict(dict, o.StoreKey, true)
	}
	o.needsSave = false
}

func (o *MenuedOwner) Dump() {
	for _, item := range o.fixedItems {
		zlog.Info("MDump:", item.Name, item.Selected)
	}
}

func (o *MenuedOwner) AddSearchItems(ctx context.Context, parent *zuiparts.SearchItem, searchText string, recursive bool) {
	si := parent.MakeChild(searchText, zuiparts.NormalField, o.Name, "menu", "", reflect.TypeOf(o), "", !recursive)
	if !recursive {
		return
	}
	for _, ditem := range o.getItems() {
		if ditem.IsDebug && !zui.DebugOwnerMode || ditem.IsSeparator {
			continue
		}
		str := ditem.Name
		if !ditem.IsAction && ditem.Value != nil {
			str += fmt.Sprintf(" : %v", ditem.Value)
		}
		si.AddChild(searchText, zuiparts.PressField, str, ditem.Name, "", reflect.TypeOf(ditem), "") // crumb is the name, as the items can differ when the popup is opened, see rowIDForCrumb
	}
	parent.AddIfMatch(si)
}
