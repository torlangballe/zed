//go:build zui

package zmenu

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zkeyboard"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/ztextinfo"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zutil/zdict"
	"github.com/torlangballe/zed/zutil/zfloat"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zkeyvalue"
)

// File created by Claude claude-sonnet-5-5 on behalf of Tor Langballe

const MenuSeparatorID = "$sep"

type MenuType interface {
	UpdateItems(items zdict.Items, valuesSlicePtr any, isAction bool)
}

// MenuView is a button that pops up a menu of items, using its MenuList, and shows a title label and, if framed, a corner, stroke and
// a free child arrows image. It is created by NewView, that selects a single value from zdict items,
// or by NewViewWithMenuList, where the caller sets up the MenuList, which can be static or select several.
type MenuView struct {
	zcontainer.StackView
	MenuList                   *MenuList
	typing                     typeAheadState
	WidthFromRows              bool // if set (the default), the width is that of the widest row, otherwise it is based on the title
	label                      *zlabel.Label
	CurrentSelectIsProgramatic bool
	maxWidth                   float64
	selectedHandler            func(edited bool)
	storeKey                   string
	defaultValue               any // selected if nothing else is, set by NewView, UpdateItems and SetStoreKey
}

const menuViewHeight = 22.0

func NewView(name string, items zdict.Items, value any) *MenuView {
	ml := NewMenuList()
	ml.Name = name
	ml.SetTitle = true
	v := NewViewWithMenuList(ml, nil)
	if len(items) > 0 {
		v.UpdateItems(items, value, false)
	}
	return v
}

// NewViewWithMenuList creates a framed MenuView that opens menuList's popup with items when pressed, showing its title and selection.
// menuList should be set up before, as Build uses things like its StoreKey. If it has no SelectedHandlerFunc, MenuView's is used,
// which calls the handler set with SetSelectedHandler.
func NewViewWithMenuList(menuList *MenuList, items []MenuListItem) *MenuView {
	v := &MenuView{MenuList: menuList, WidthFromRows: true}
	v.init(menuViewName(menuList), true)
	v.build(items)
	return v
}

// build sets menuList's items and builds it with v.
func (v *MenuView) build(items []MenuListItem) {
	ml := v.MenuList
	ml.UpdateMenuListItems(items)
	ml.Build(v)
	if ml.SelectedHandlerFunc == nil {
		ml.SelectedHandlerFunc = v.handleMenuListSelected // after Build, which calls it
	}
	if v.isSingleSelect() {
		v.ensureSelected()
	}
}

// isSingleSelect is true if v's MenuList has one value selected, set from fixed items.
func (v *MenuView) isSingleSelect() bool {
	ml := v.MenuList
	return !ml.IsMultiple && !ml.IsStatic && ml.CreateItemsFunc == nil && ml.EditFunc == nil
}

// NewImageViewWithMenuList creates a MenuView with only an image, that opens the MenuList popup with items when pressed.
func NewImageViewWithMenuList(menuList *MenuList, items []MenuListItem, imagePath string, size zgeo.Size) *MenuView {
	v := &MenuView{MenuList: menuList} // image only, so width isn't from rows
	v.init(menuViewName(menuList), false)
	iv := zimageview.XNew("image", imagePath, size)
	iv.SetInteractive(false)
	v.AddAdvanced(iv, zgeo.Center, zgeo.RectNull, zgeo.SizeNull, -1, true)
	v.build(items)
	return v
}

func menuViewName(menuList *MenuList) string {
	if menuList.Name == "" {
		return "menu"
	}
	return menuList.Name
}

// init sets up v. If framed, it gets a corner, stroke and arrows.
func (v *MenuView) init(name string, framed bool) {
	v.StackView.Init(v, false, name)
	v.SetMinSize(zgeo.SizeD(20, 22))
	v.SetSpacing(4)
	v.label = zlabel.New("")
	v.label.SetObjectName("title")
	v.label.SetInteractive(false)
	v.label.SetTextAlignment(zgeo.CenterLeft)
	v.label.SetWrap(ztextinfo.WrapTailTruncate)
	v.label.SetColor(zstyle.DefaultFGColor())
	v.label.SetFont(zgeo.FontNice(zgeo.FontDefaultSize, zgeo.FontStyleNormal))
	margin := zgeo.RectNull
	if framed {
		margin = zgeo.RectFromXY2(8, 0, -20, 0)
		v.SetCorner(8)
		v.SetStroke(1, zgeo.ColorNewGray(0, 0.5), true)
		v.SetColor(zstyle.Gray(0.97, 0.3))
		arrows := zimageview.XNew("arrows", "images/zcore/zmenu-arrows.png", zgeo.SizeBoth(12))
		arrows.SetInteractive(false)
		v.AddAdvanced(arrows, zgeo.CenterRight, zgeo.RectFromXY2(0, 0, -4, 0), zgeo.SizeNull, -1, true)
	}
	v.Add(v.label, zgeo.CenterLeft|zgeo.HorExpand, margin)
	v.SetKeyHandler(func(km zkeyboard.KeyMod, down bool) bool {
		if v.typeAheadSelect(km, down) {
			return true
		}
		if !down && km.Key.IsReturnish() && km.Modifier == zkeyboard.ModifierNone {
			if v.PressedHandler() != nil {
				v.PressedHandler()()
				return true
			}
		}
		return false
	})
}

// typeAheadSelect selects the item found by typing km when the menu is closed and has focus, like a native select does.
// It returns true if km was a character it handled.
func (v *MenuView) typeAheadSelect(km zkeyboard.KeyMod, down bool) bool {
	if !v.isSingleSelect() { // others have several selected, or items that are made when needed
		return false
	}
	ml := v.MenuList
	items := ml.fixedItems
	names := make([]string, len(items))
	cur := -1
	for i, item := range items {
		names[i] = getRowString(ml.RowFormat, zdict.Item{Name: item.Name, Value: item.Value})
		if item.Selected && cur == -1 {
			cur = i
		}
	}
	skip := func(i int) bool { return items[i].IsSeparator || items[i].IsDisabled || items[i].IsAction }
	i, handled := v.typing.find(names, skip, cur, km, down)
	if i != -1 && i != cur {
		for j := range items {
			items[j].Selected = (j == i)
		}
		ml.UpdateTitleAndImage()
		if ml.SelectedHandlerFunc != nil {
			ml.SelectedHandlerFunc(true)
		}
	}
	return handled
}

func (v *MenuView) SetText(text string) {
	v.label.SetText(text)
}

func (v *MenuView) Text() string {
	return v.label.Text()
}

func (v *MenuView) SetFont(font *zgeo.Font) {
	v.StackView.SetFont(font)
	v.label.SetFont(font)
}

func (v *MenuView) SetTextColor(col zgeo.Color) {
	v.label.SetColor(col)
}

func (v *MenuView) SetMinWidth(min float64) {
	s := v.MinSize()
	s.W = min
	v.SetMinSize(s)
}

// SetSubPart and GetSubPart make MenuView a zview.SubPartOwner, so search finds its MenuList.
func (v *MenuView) SetSubPart(sp any) {
	if o, _ := sp.(*MenuList); o != nil {
		v.MenuList = o
	}
}

func (v *MenuView) GetSubPart() any {
	return v.MenuList
}

func (v *MenuView) AddSearchItems(ctx context.Context, parent *zuiparts.SearchItem, searchText string, recursive bool) {
	if !v.IsSearchable() {
		return
	}
	si := parent.MakeChild(searchText, zuiparts.NormalField, v.Text(), v.ObjectName(), "", reflect.TypeOf(v), v.ToolTip(), false)
	if len(si.Fragments) == 0 {
		si.Type = zuiparts.FillerField
	}
	if recursive {
		zuiparts.AddSearchItemsIfAny(ctx, v.MenuList, si, searchText, recursive)
	}
	parent.AddIfMatch(si)
}

// handleMenuListSelected is the MenuList's SelectedHandlerFunc, unless it had one. It stores the value if edited, and calls
// the handler set with SetSelectedHandler.
func (v *MenuView) handleMenuListSelected(edited bool) {
	if edited && v.storeKey != "" {
		zkeyvalue.DefaultStore.SetItem(v.storeKey, v.MenuList.SelectedValue(), true)
	}
	if v.selectedHandler != nil {
		v.selectedHandler(edited && !v.CurrentSelectIsProgramatic)
	}
}

func (v *MenuView) ReadyToShow(beforeWindow bool) {
	if beforeWindow && v.storeKey != "" {
		val, got := zkeyvalue.DefaultStore.GetItemAsAny(v.storeKey)
		if got {
			v.SelectWithValue(val)
		}
	}
}

func (v *MenuView) Empty() {
	v.MenuList.Empty()
	v.MenuList.UpdateTitleAndImage()
}

func (v *MenuView) AddSeparator() {
	v.MenuList.AddSeparator()
}

func (v *MenuView) AddItem(name string, value any) {
	v.MenuList.AddMenuListItem(MenuListItem{Name: name, Value: value})
	v.ensureSelected()
}

func (v *MenuView) RemoveItemByValue(value any) {
	sval := fmt.Sprint(value)
	for i, item := range v.MenuList.fixedItems {
		if !item.IsSeparator && fmt.Sprint(item.Value) == sval {
			v.MenuList.fixedItems = append(v.MenuList.fixedItems[:i:i], v.MenuList.fixedItems[i+1:]...)
			break
		}
	}
	v.MenuList.UpdateTitleAndImage()
	v.ensureSelected()
}

func (v *MenuView) ChangeNameForValue(name string, value any) {
	if value != nil {
		v.MenuList.ChangeNameForValue(name, value)
	}
}

// UpdateItems replaces the items. For a single select menu, the current selection is kept if it is still there, and then value
// is selected, if not nil. Otherwise value can be a slice of values to select.
func (v *MenuView) UpdateItems(items zdict.Items, value any, isAction bool) {
	if isAction || !v.isSingleSelect() {
		v.MenuList.UpdateItems(items, value, isAction)
		return
	}
	old := v.MenuList.SelectedValue()
	var mitems []MenuListItem
	for _, item := range items {
		m := MenuListItem{Name: item.Name, Value: item.Value}
		if item.Name == MenuSeparatorID {
			m = MenuListItem{IsSeparator: true}
		} else if old != nil {
			m.Selected = fmt.Sprint(item.Value) == fmt.Sprint(old)
		}
		mitems = append(mitems, m)
	}
	v.MenuList.UpdateMenuListItems(mitems)
	if value != nil {
		v.defaultValue = value
	}
	if !v.SelectWithValue(value) {
		v.ensureSelected()
	}
}

// SelectWithValue selects the item with value (compared as strings), and calls the selected handler as not edited.
func (v *MenuView) SelectWithValue(value any) bool {
	if value == nil {
		return false
	}
	items := v.MenuList.fixedItems
	for i, item := range items {
		if !item.IsSeparator && fmt.Sprint(item.Value) == fmt.Sprint(value) {
			for j := range items {
				items[j].Selected = (j == i)
			}
			v.MenuList.UpdateTitleAndImage()
			if v.selectedHandler != nil {
				v.CurrentSelectIsProgramatic = true
				v.selectedHandler(false)
				v.CurrentSelectIsProgramatic = false
			}
			return true
		}
	}
	return false
}

func (v *MenuView) SetSelectedHandler(handler func(edited bool)) {
	v.selectedHandler = handler
}

func (v *MenuView) CurrentValue() any {
	return v.MenuList.SelectedValue()
}

func (v *MenuView) CurrentItem() *zdict.Item {
	return v.MenuList.SelectedItem()
}

func (v *MenuView) GetDump() string {
	return fmt.Sprintf("%+v", v.MenuList.fixedItems)
}

func getRowString(format string, item zdict.Item) string {
	if format == "" {
		return item.Name
	}
	str := strings.Replace(format, "$N", item.Name, -1)
	str = strings.Replace(str, "$V", fmt.Sprint(item.Value), -1)
	return str
}

func (v *MenuView) CalculatedSize(total zgeo.Size) (s, max zgeo.Size) {
	if !v.WidthFromRows {
		return v.StackView.CalculatedSize(total)
	}
	var maxStr string
	for _, item := range v.MenuList.fixedItems {
		rowStr := getRowString(v.MenuList.RowFormat, zdict.Item{Name: item.Name, Value: item.Value})
		if len(rowStr) > len(maxStr) {
			maxStr = rowStr
		}
	}
	w := ztextinfo.WidthOfString(maxStr, v.Font())
	if v.maxWidth != 0 {
		zfloat.Minimize(&w, v.maxWidth)
	}
	w += 32 // text margins (8 + 20) from menuOwningButtonSetup, plus a little
	s = zgeo.SizeD(w, menuViewHeight)
	max = s
	if v.maxWidth == 0 || len(v.MenuList.fixedItems) == 0 {
		max.W = 0
	}
	return s, max
}

func (v *MenuView) MaxWidth() float64 {
	return v.maxWidth
}

func (v *MenuView) SetMaxWidth(max float64) {
	v.maxWidth = max
}

func (v *MenuView) SetStoreKey(key string, def any) {
	if zuiparts.IsGettingSearchItems() {
		return
	}
	v.storeKey = key
	if def != nil {
		v.defaultValue = def
	}
	if a, got := zkeyvalue.DefaultStore.GetItemAsAny(key); got && v.SelectWithValue(a) {
		return
	}
	v.ensureSelected()
}

// ensureSelected makes sure an item is selected if there are any: the stored value, else the default value, else the first item.
// It is called whenever items change, since they might not be there yet when store key and default are set.
func (v *MenuView) ensureSelected() {
	items := v.MenuList.fixedItems
	if len(items) == 0 || v.MenuList.SelectedItem() != nil {
		return
	}
	if v.storeKey != "" {
		a, got := zkeyvalue.DefaultStore.GetItemAsAny(v.storeKey)
		if got && v.SelectWithValue(a) {
			return
		}
	}
	if v.SelectWithValue(v.defaultValue) {
		return
	}
	for _, item := range items {
		if !item.IsSeparator && !item.IsAction {
			v.SelectWithValue(item.Value)
			if v.MenuList.SelectedItem() == nil { // value is nil, so can't be selected by it
				for i := range items {
					items[i].Selected = (items[i].Name == item.Name)
				}
				v.MenuList.UpdateTitleAndImage()
			}
			return
		}
	}
}

func MenuViewCurrentValue(storeKey string, def any) any {
	a, got := zkeyvalue.DefaultStore.GetItemAsAny(storeKey)
	if !got {
		return def
	}
	return a
}
