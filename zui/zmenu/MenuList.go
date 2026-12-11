//go:build zui

package zmenu

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"path"
	"reflect"
	"slices"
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
	"github.com/torlangballe/zed/zutil/zstr"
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

type MenuList struct {
	View                      zview.View
	Name                      string   // Name is just used for setting View Object Name for debugging
	PopPos                    zgeo.Pos // either View or PopPos
	SelectedHandlerFunc       func(edited bool)
	StaticSelectedHandlerFunc func(id string)
	GetTitleFunc              func(itemCount int) string
	ActionHandlerFunc         func(id string)
	CreateItemsFunc           func() []MenuListItem
	ClosedFunc                func()
	EditFunc                  func(item *MenuListItem, action EditAction)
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
	popupItems                []MenuListItem
	fixedItems                []MenuListItem
	hasShortcut               bool
	closePopup                func(dismissed bool)    // closes the popup while it is open
	currentList               *zgridlist.GridListView // the popup's list while it is open
	needsSave                 bool
	isRemoved                 bool
	typing                    typeAheadState // for type-ahead in the popup, and in the closed menu, see typeAheadSelect
}

type MenuListItem struct {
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
	MenuListItemSeparator    = MenuListItem{IsSeparator: true}
	MenuListDefaultBGColor   = zstyle.ColCur(zgeo.ColorNew(0.92, 0.91, 0.90, 1), zgeo.ColorNew(0.22, 0.22, 0.2, 1))
	MenuListDefaultTextColor = zstyle.GrayCur(0.1, 0.9)
	//	MenuListDefaultHightlightColor = zstyleColF(zgeo.ColorNewGray(0, 0.7), zgeo.ColorNewGray(1, 0.7))
	MenuListDefaultHightlightColor = zstyle.ColCur(zgeo.ColorNew(0.035, 0.29, 0.85, 1), zgeo.ColorNew(0.8, 0.8, 1, 1))
	menuListsMap                   = map[zview.View]*MenuList{}
)

func NewMenuList() *MenuList {
	ml := &MenuList{}
	ml.Init()
	return ml
}

func (ml *MenuList) Init() {
	ml.Font = zgeo.FontNice(zgeo.FontDefaultSize, zgeo.FontStyleNormal)
	ml.HoverColor = MenuListDefaultHightlightColor()
	ml.BGColor = MenuListDefaultBGColor()
	ml.TextColor = MenuListDefaultTextColor()
}

func MenuListAction(name string, val any) MenuListItem {
	var item MenuListItem
	item.Name = name
	item.Value = val
	item.IsAction = true
	return item
}

func MenuListItemNamed(name string) MenuListItem {
	var item MenuListItem
	item.Name = name
	return item
}

func MenuListFuncAction(name string, f func()) MenuListItem {
	return MenuListSCFuncAction(name, zkeyboard.KeyNone, zkeyboard.ModifierNone, f)
}

func MenuListSCFuncAction(name string, scKey zkeyboard.Key, mod zkeyboard.Modifier, f func()) MenuListItem {
	var item MenuListItem
	item.Name = name
	item.Value = rand.Int31()
	item.IsAction = true
	item.Function = f
	item.Shortcut = zkeyboard.KMod(scKey, mod)
	return item
}

func (m *MenuListItem) SetShortcut(key zkeyboard.Key, mods zkeyboard.Modifier) {
	s := zkeyboard.KMod(key, mods)
	m.Shortcut = s
}

func (ml *MenuList) PopInPos(pos zgeo.Pos, items []MenuListItem) {
	ml.UpdateMenuListItems(items)
	ml.Build(nil)
	ml.PopPos = pos
	ml.popup()
}

func (ml *MenuList) IsKeyStored() bool {
	if ml.StoreKey == "" {
		return false
	}
	_, got := zkeyvalue.DefaultStore.GetDict(ml.StoreKey)
	return got
}

func (ml *MenuList) Build(view zview.View) {
	if view != nil && ml.View == nil {
		view.Native().AddOnRemoveFunc(func() {
			ml.isRemoved = true
		})
	}
	view.Native().SetSearchable(true)
	ml.View = view
	if view != nil {
		f := func() { // SetPressedDownHandler doesn't fire for some reaspm. so using SetPressedHandler.
			ml.MinWidth = view.Rect().Size.W
			ml.popup()
		}
		view.Native().SetPressedHandler("", zkeyboard.ModifierNone, f)
		view.Native().SetPressedHandler("", zkeyboard.ModifierAlt, f)
	}
	if ml.CreateItemsFunc != nil {
		ml.fixedItems = ml.CreateItemsFunc()
	}
	ml.selectStoredOrDefault()
	ml.UpdateTitleAndImage()
	if view != nil {
		view.Native().AddOnRemoveFunc(func() {
			delete(menuListsMap, view)
		})
		menuListsMap[view] = ml
	}
	if ml.SelectedHandlerFunc != nil {
		ml.SelectedHandlerFunc(false)
	}
}

// SetStoreKey sets StoreKey, and DefaultSelected if def isn't nil, selects the stored values, or def if none are selected,
// and calls SelectedHandlerFunc as not edited. Selections made in the popup are then stored with key.
func (ml *MenuList) SetStoreKey(key string, def any) {
	if zuiparts.IsGettingSearchItems() {
		return
	}
	ml.StoreKey = key
	if def != nil {
		ml.DefaultSelected = def
	}
	ml.selectStoredOrDefault()
	ml.UpdateTitleAndImage()
	if ml.SelectedHandlerFunc != nil {
		ml.SelectedHandlerFunc(false)
	}
}

// selectStored selects the items whose values are stored with StoreKey, returning true if it did.
// If not IsMultiple, it only does so if one of the items is stored, so a stale stored value doesn't clear the selection.
func (ml *MenuList) selectStored() bool {
	if ml.needsSave || ml.StoreKey == "" {
		return false
	}
	dict, got := zkeyvalue.DefaultStore.GetDict(ml.StoreKey)
	if !got {
		return false
	}
	items := ml.fixedItems
	isStored := func(item MenuListItem) bool {
		_, got := dict[fmt.Sprint(item.Value)]
		return got
	}
	if !ml.IsMultiple && !zslices.ContainsFunc(items, isStored) {
		return false
	}
	for i, item := range items {
		items[i].Selected = isStored(item)
	}
	return true
}

// selectStoredOrDefault selects the stored values, and then DefaultSelected if nothing is selected.
func (ml *MenuList) selectStoredOrDefault() {
	ml.selectStored()
	if ml.DefaultSelected == nil || ml.SelectedItem() != nil {
		return
	}
	sdef := fmt.Sprint(ml.DefaultSelected)
	for i, item := range ml.fixedItems {
		if !item.IsSeparator && fmt.Sprint(item.Value) == sdef {
			ml.fixedItems[i].Selected = true
			return
		}
	}
}

// StoredValue returns the value a single select MenuList stored with storeKey, converted to def's type,
// or def if none is stored or it can't be converted.
func StoredValue(storeKey string, def any) any {
	dict, _ := zkeyvalue.DefaultStore.GetDict(storeKey)
	if len(dict) == 0 || def == nil {
		return def
	}
	var str string
	for str = range dict {
		break
	}
	ptr := reflect.New(reflect.TypeOf(def))
	if zstr.SetStringToAny(ptr.Interface(), str) != nil {
		return def
	}
	return ptr.Elem().Interface()
}

func MenuListForView(view zview.View) *MenuList {
	return menuListsMap[view]
}

func (ml *MenuList) SelectedItem() *zdict.Item {
	sitems := ml.SelectedItems()
	if len(sitems) == 0 {
		return nil
	}
	si := sitems[0]
	return &si
}

func (ml *MenuList) SelectedValue() any {
	item := ml.SelectedItem()
	if item == nil {
		return nil
	}
	return item.Value
}

func (ml *MenuList) SelectedValues() []any {
	var sel []any
	for _, item := range ml.SelectedItems() {
		sel = append(sel, item.Value)
	}
	return sel
}

func (ml *MenuList) SelectedItems() zdict.Items {
	var sitems zdict.Items
	for _, item := range ml.fixedItems {
		if item.Selected {
			sitems = append(sitems, zdict.Item{Name: item.Name, Value: item.Value})
		}
	}
	return sitems
}

func (ml *MenuList) Empty() {
	ml.fixedItems = ml.fixedItems[:0]
}

func (ml *MenuList) SetTitleText(text string) {
	if ml.View != nil && ml.SetTitle || ml.TitleIsValueIfOne || ml.TitleIsAll != "" || ml.PluralableWord != "" || ml.GetTitleFunc != nil {
		ts, got := ml.View.(ztextinfo.TextSetter)
		if got {
			ts.SetText(text)
		}
	}
}

func (ml *MenuList) UpdateTitleAndImage() {
	var nstr string
	if ml.IsMultiple && !ml.IsStatic {
		if ml.TitleIsAll != "" {
			var s []string
			for _, i := range ml.fixedItems {
				if !i.IsAction && !i.IsSeparator && i.Selected {
					s = append(s, i.Name)
				}
			}
			ml.SetTitleText(strings.Join(s, ml.TitleIsAll))
			return
		}
		var count, total int
		for _, i := range ml.fixedItems {
			if !i.IsAction && !i.IsSeparator {
				if i.Selected {
					count++
				}
				total++
			}
		}
		if count == 0 && ml.TitleForNoneSelected != "" {
			ml.SetTitleText(ml.TitleForNoneSelected)
			return
		}
		if !(ml.TitleIsValueIfOne && count == 1) {
			if ml.PluralableWord != "" {
				// if count > 0 {
				nstr = zwords.Pluralize(ml.PluralableWord, count)
				// }
			} else if ml.GetTitleFunc != nil {
				nstr = ml.GetTitleFunc(count)
			} else {
				if count != 0 || !ml.ShowZeroAsEmpty {
					nstr = strconv.Itoa(count)
				}
			}
			ml.SetTitleText(nstr)
			return
		}
	}
	if ml.GetTitleFunc != nil {
		nstr = ml.GetTitleFunc(len(ml.fixedItems))
		ml.SetTitleText(nstr)
		return
	}
	var spath, sval string
	item := ml.SelectedItem()

	if item != nil && item.Value != nil {
		sval = fmt.Sprint(item.Value)
		if ml.ImagePath != "" {
			spath = path.Join(ml.ImagePath, sval+".png")
		}
		nstr = getRowString(ml.RowFormat, *item)
	}
	ml.SetTitleText(nstr)
	if ml.ImagePath != "" {
		io := ml.View.(zimage.Owner)
		io.SetImage(nil, spath, nil)
	}
}

// MenuListItemsFromZDictItemsAndValues creates MenuListItem slice from zdict Items and a slice or single value of anything
func MenuListItemsFromZDictItemsAndValues(enum zdict.Items, values any, isActions bool) []MenuListItem {
	var mItems []MenuListItem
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
		var m MenuListItem
		if item.Name == MenuSeparatorID {
			mItems = append(mItems, MenuListItem{IsSeparator: true})
			continue
		}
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

func (ml *MenuList) UpdateItems(items zdict.Items, values any, isAction bool) {
	mitems := MenuListItemsFromZDictItemsAndValues(items, values, isAction)
	ml.UpdateMenuListItems(mitems)
}

func (ml *MenuList) AddMenuListItem(item MenuListItem) {
	ml.fixedItems = append(ml.fixedItems, item)
}

func (ml *MenuList) AddSeparator() {
	var i MenuListItem
	i.IsSeparator = true
	ml.AddMenuListItem(i)
}

func (ml *MenuList) UpdateMenuListItems(items []MenuListItem) {
	ml.fixedItems = items
	ml.UpdateTitleAndImage()
}

func (ml *MenuList) ChangeSelected(val any, selected, edited bool) {
	for i, item := range ml.getItems() {
		if reflect.DeepEqual(item.Value, val) {
			ml.fixedItems[i].Selected = selected
			ml.UpdateTitleAndImage()
			if ml.SelectedHandlerFunc != nil {
				ml.SelectedHandlerFunc(edited)
			}
			return
		}
	}
}

func (ml *MenuList) SetSelectedValuesAndEdited(vals []any, edited, callHandler bool) {
outer:
	for i, item := range ml.getItems() {
		for j, v := range vals {
			if reflect.DeepEqual(item.Value, v) {
				ml.fixedItems[i].Selected = true
				zslices.RemoveAt(&vals, j)
				continue outer
			}
		}
		ml.fixedItems[i].Selected = false
	}
	ml.UpdateTitleAndImage()
	if callHandler && ml.SelectedHandlerFunc != nil {
		ml.SelectedHandlerFunc(edited)
	}
}

func (ml *MenuList) SetSelectedValues(vals []any) {
	ml.SetSelectedValuesAndEdited(vals, false, true)
}

func (ml *MenuList) SetSelectedValue(val any) {
	ml.SetSelectedValues([]any{val})
}

func (ml *MenuList) RegenerateItems() {
	ml.getItems()
}

func (ml *MenuList) getItems() []MenuListItem {
	items := ml.fixedItems
	if ml.CreateItemsFunc != nil {
		items = ml.CreateItemsFunc()
		ml.fixedItems = items
	}
	if zkeyboard.ModifiersAtPress != zkeyboard.ModifierAlt {
		items = zslices.FilteredFunc(items, func(i MenuListItem) bool {
			if strings.HasSuffix(i.Name, "†") && !i.Selected {
				return false
			}
			return true
		})
	}
	items = zslices.Copy(items)
	if ml.RowFormat != "" {
		for i, item := range items {
			if !item.IsSeparator {
				items[i].Name = getRowString(ml.RowFormat, zdict.Item{Name: item.Name, Value: item.Value})
			}
		}
	}
	if ml.EditFunc != nil {
		if ml.CreateItemsFunc == nil {
			for i, item := range items {
				if item.IsSeparator {
					items = ml.fixedItems[:i]
					break
				}
			}
		}
		name := "item"
		var item MenuListItem
		ml.EditFunc(&item, EditTypeName)
		if item.Name != "" {
			name = item.Name
		}
		items = append(items, MenuListItemSeparator)
		add := MenuListFuncAction("Add "+name, func() {
			zalert.PromptForText("Name of "+name, "", func(s string) {
				var nitem MenuListItem
				nitem.Name = s
				ml.EditFunc(&nitem, EditCreate)
				items = append([]MenuListItem{nitem}, items...)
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
		sel := ml.SelectedItem()
		if sel != nil && sel.Value != nil && !reflect.ValueOf(sel.Value).IsZero() {
			rename := MenuListFuncAction(`Rename "`+sel.Name+`"`, func() {
				zalert.PromptForText("Change name of "+sel.Name, sel.Name, func(answer string) {
					_, si := ml.itemForValue(sel.Value)
					zlog.Assert(si != -1)
					items[si].Name = answer
					ml.EditFunc(&items[si], EditRename)
					ml.UpdateTitleAndImage()
				})
			})
			del := MenuListFuncAction(`Delete "`+sel.Name+`"…`, func() {
				zalert.Ask(`Do you want to delete the region "`+sel.Name+`"?`, func(ok bool) {
					if !ok {
						return
					}
					_, si := ml.itemForValue(sel.Value)
					zlog.Assert(si != -1)
					ml.EditFunc(&items[si], EditDelete)
					zslices.RemoveAt(&items, si)
				})
			})
			items = append(items, rename, del)
		}
		items = zslices.Copy(items)
	}
	return items
}

func (ml *MenuList) itemForValue(value any) (*MenuListItem, int) {
	for i, item := range ml.fixedItems {
		if reflect.DeepEqual(item.Value, value) {
			return &ml.fixedItems[i], i
		}
	}
	return nil, -1
}

func (ml *MenuList) ChangeNameForValue(name string, value any) {
	if zlog.ErrorIf(value == nil, ml.View.ObjectName()) {
		return
	}
	for i, item := range ml.fixedItems {
		if reflect.DeepEqual(item.Value, value) {
			ml.fixedItems[i].Name = name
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

func (ml *MenuList) popup() {
	ml.popupScrolledTo("", nil)
}

// popupScrolledTo opens the popup. If shown isn't nil, it scrolls to the row for item name crumb, and calls shown with the
// row's view (nil if there is no such row) once the popup is presented.
func (ml *MenuList) popupScrolledTo(crumb string, shown func(row zview.View)) {
	allAction := true
	ml.hasShortcut = false
	setItems := func() { ml.popupItems = ml.getItems() }
	if shown != nil { // opened by search navigation: get all items, like the search did, so the row searched for is there
		zuiparts.WithSearchItemsMode(setItems)
	} else {
		setItems()
	}
	for _, item := range ml.popupItems {
		if !item.IsAction {
			allAction = false
		}
		if item.Shortcut.Key != zkeyboard.KeyNone {
			ml.hasShortcut = true
		}
	}
	stack := zcontainer.StackViewVert("menued-pop-stack")
	var closePopup func(dismissed bool) // set when it's presented below
	stack.SetMargin(zgeo.RectFromXY2(0, topMarg, 0, -bottomMarg))
	list := zgridlist.NewView("menu-list")
	ml.currentList = list
	list.SetMargin(zgeo.RectFromXY2(0, 0, -8, 0))
	list.FocusWidth = 0
	list.JSSet("className", "znofocus")
	stack.SetBGColor(ml.BGColor)
	list.MultiSelectable = ml.IsMultiple
	list.Selectable = !ml.IsMultiple
	list.HoverColor = ml.HoverColor
	list.BorderColor.Valid = false
	list.SelectColor = zgeo.ColorClear
	list.PressedColor = zgeo.ColorClear
	list.CellColor = ml.BGColor
	list.MakeFullSize = true
	list.MaxColumns = 1
	list.MultiplyColorAlternate = 1
	list.CurrentHoverID = "0"
	list.BorderColor = zgeo.Color{}
	list.DeselectOnEscape = false
	list.CellColorFunc = func(id string) zgeo.Color {
		i := list.IndexOfID(id)
		if ml.popupItems[i].IsDebug {
			return zstyle.DebugBackgroundColor()
		}
		return list.CellColor
	}
	stack.Add(list, zgeo.TopLeft|zgeo.Expand)
	lineHeight := ml.Font.LineHeight() + 6
	list.CellHeightFunc = func(id string) float64 {
		i, _ := strconv.Atoi(id)
		if ml.popupItems[i].IsSeparator {
			return 1
		}
		return lineHeight
	}
	list.CellCountFunc = func() int {
		return len(ml.popupItems)
	}
	list.IDAtIndexFunc = func(i int) string {
		return strconv.Itoa(i)
	}
	list.UpdateCellSelectionFunc = ml.updateCellSelection

	for i, item := range ml.popupItems {
		if item.IsDisabled {
			list.DisabledCells[strconv.Itoa(i)] = true
		}
	}
	rm := float64(rightMarg)
	if ml.HasLabelColor {
		rm += 24
	}
	list.CreateCellFunc = ml.createRow
	var max string
	for _, item := range ml.popupItems {
		if len(item.Name) > len(max) {
			max = item.Name
		}
	}
	w := ztextinfo.WidthOfString(max, ml.Font) * 1.1
	if !allAction && !ml.IsStatic {
		w += checkWidth + gap
	}
	if ml.ImagePath != "" {
		w += imageWidth + gap
	}
	if ml.hasShortcut {
		w += shortcutWidth + gap
	}
	w += 40 // test
	zfloat.Maximize(&w, ml.MinWidth)
	list.SetMinSize(zgeo.SizeD(w, 0))
	if len(ml.popupItems) < 20 {
		list.ShowBar = false
	}
	list.HandleKeyFunc = func(km zkeyboard.KeyMod, down bool) bool {
		if km.Key == zkeyboard.KeyEscape && km.Modifier == zkeyboard.ModifierNone {
			if down {
				closePopup(true)
			}
			return true
		}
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
		for i, item := range ml.popupItems {
			if item.Shortcut.Key == km.Key && item.Shortcut.Modifier == km.Modifier {
				list.SelectCell(strconv.Itoa(i), true, false, nil)
				return true
			}
		}
		return ml.typeAhead(list, km, down)
	}
	list.HandleSelectionChangedFunc = func() {
		if ml.IsStatic {
			if ml.StaticSelectedHandlerFunc != nil {
				ids := list.SelectedIDs()
				if len(ids) == 1 {
					ml.StaticSelectedHandlerFunc(ids[0])
				}
			}
			return
		}
		ids := list.SelectedIDs()
		if len(ids) == 1 {
			i, _ := strconv.Atoi(ids[0])
			item := ml.popupItems[i]
			if item.IsSeparator {
				closePopup(false)
				return
			}
			if item.IsAction {
				// ml.popupItems[i].Selected = false
				if item.Function != nil {
					closePopup(false)
					item.Function()
					// ml.getItems() // getItems+UpdateTitleAndImage assumes things; Entire view owning menu might be gone... removing to see what will happen
					// ml.UpdateTitleAndImage()
					if !ml.isRemoved {
						ml.getItems()
						ml.UpdateTitleAndImage()
					}
				} else if ml.ActionHandlerFunc != nil {
					id := item.Value.(string)
					closePopup(false)
					ml.ActionHandlerFunc(id)
					if !ml.isRemoved {
						ml.getItems()
						ml.UpdateTitleAndImage()
					}
				}
				return
			}
		}
		if !ml.IsMultiple && len(ids) != 1 { // a single select menu always has a selection, so don't clear it
			return
		}
		oldSelected := map[string]bool{}
		if !ml.IsMultiple {
			for i := range ml.popupItems {
				if ml.popupItems[i].Selected {
					oldSelected[strconv.Itoa(i)] = true
				}
				ml.popupItems[i].Selected = false
			}
		}
		if len(ids) == 1 {
			i, _ := strconv.Atoi(ids[0])
			ml.popupItems[i].Selected = !ml.popupItems[i].Selected
			list.LayoutCells(true)
			if !ml.IsMultiple {
				closePopup(false)
			}
		}
		for _, id := range ids {
			oldSelected[id] = true
		}
		for _, pitem := range ml.popupItems {
			for j, sitem := range ml.fixedItems {
				if reflect.DeepEqual(pitem.Value, sitem.Value) {
					ml.fixedItems[j].Selected = pitem.Selected
					break
				}
			}
		}
		for id := range oldSelected {
			list.UpdateCellSelectionFunc(list, id)
		}
		if ml.SelectedHandlerFunc != nil {
			ml.SelectedHandlerFunc(true)
		}
		ml.UpdateTitleAndImage() // do this after select handler, as it calls getItems() which might clear selection
		list.UnselectAll(false)
		ml.saveToStore()
	}
	stack.SetStroke(1, zgeo.ColorNewGray(0.5, 1), false)
	var scrollY float64
	presented := func() {
		if scrollY != 0 {
			list.SetContentOffset(scrollY, false, nil)
			list.LayoutCells(false)
		}
		ztimer.StartIn(0.1, func() {
			list.Focus(true)
		})
		if shown != nil {
			shown(list.ScrollToCellAndLayout(ml.rowIDForCrumb(crumb)))
		}
	}
	closed := func(dismissed bool) {
		ml.currentList = nil
		if !dismissed || ml.IsMultiple { // if multiple, we handle any select/deselect done
			ml.UpdateTitleAndImage()
			if ml.ClosedFunc != nil {
				ml.ClosedFunc()
			}
			ml.UpdateTitleAndImage()
		}
	}
	if ml.View == nil { // TODO: popping up at PopPos, with no view to own the popup
		return
	}
	nv := ml.View.Native()
	host := popupHostFor(ml.View)
	win := zwindow.FromNativeView(nv)
	if host == nil || win == nil {
		zlog.Error("menu view has no container or window to pop up in:", nv.Hierarchy())
		return
	}
	pos := nv.AbsoluteRect().Pos
	var align zgeo.Alignment
	if shown == nil {
		index, top, offset, found := ml.placeSelectedRowOver(nv, list, stack)
		if found { // put the selected row over the view
			pos.Y = top
			scrollY = offset
			align = zgeo.Right | zgeo.Bottom // makes pos the popup's top-left corner
			list.CurrentHoverID = strconv.Itoa(index)
		}
	}
	winRect := zgeo.Rect{Size: win.ContentRect().Size}
	size, _ := stack.CalculatedSize(winRect.Size)
	if align == zgeo.AlignmentNone { // open towards the middle of the window, like zpresent does
		center := winRect.Center()
		align = zgeo.Right | zgeo.Bottom
		if pos.X > center.X {
			align = zgeo.Left | zgeo.Bottom
		}
		if pos.Y > center.Y {
			align = align&zgeo.Horizontal | zgeo.Top
		}
	}
	topLeft := zgeo.Rect{Pos: pos}.Align(size, align|zgeo.Out, zgeo.SizeNull).Pos
	marg := zgeo.Rect{Pos: topLeft.Minus(host.Native().AbsoluteRect().Pos).Minus(host.Margin().Pos)} // PopupView aligns in host's rect inside its margin
	shadow := zstyle.DropShadowDefault()
	shadow.Delta = zgeo.SizeBoth(1)
	shadow.Blur = 2
	stack.SetDropShadow(shadow)
	stack.SetCorner(5)
	isClosed := false
	stack.AddOnRemoveFunc(func() { // also when host is removed with the popup open
		isClosed = true
		ml.closePopup = nil
	})
	closePopup = func(dismissed bool) {
		if isClosed {
			return
		}
		host.RemoveChild(stack, true)
		nv.Focus(true)
		closed(dismissed)
	}
	ml.closePopup = closePopup
	stack.SetOutsidePressHandler(func() {
		closePopup(true)
	})
	host.PopupView(stack, zgeo.TopLeft, marg, "")
	presented()
}

// popupHost is a container a menu can be popped up in, see zcontainer.ContainerView.PopupView.
type popupHost interface {
	zview.View
	PopupView(view zview.View, align zgeo.Alignment, marg zgeo.Rect, relativeTo string) *zcontainer.Cell
	RemoveChild(subView zview.View, callRemoveFuncs bool)
	Margin() zgeo.Rect
}

// popupHostFor returns view if it is a popupHost, or its nearest parent that is. Containers whose element can't show
// children, like XImageView's <img>, are skipped.
func popupHostFor(view zview.View) popupHost {
	for nv := view.Native(); nv != nil; nv = nv.Parent() {
		host, _ := nv.View.(popupHost)
		if host != nil && nv.CanShowChildren() {
			return host
		}
	}
	return nil
}

// typeAheadState collects characters typed in quick succession, to find the item whose name starts with them.
type typeAheadState struct {
	typed string
	last  time.Time
}

// find returns the index of the next item whose name, formatted with rowFormat, starts with the characters typed, starting after
// current (-1 for none), skipping separators, disabled items and those skip returns true for. handled is true if km was a character
// it consumed, even if nothing matched, and index is -1 if nothing did. Typing the same character repeatedly cycles through the
// items starting with it.
func (t *typeAheadState) find(items []MenuListItem, rowFormat string, skip func(i int) bool, current int, km zkeyboard.KeyMod, down bool) (index int, handled bool) {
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
	n := len(items)
	for k := 0; k < n; k++ {
		i := (start + k) % n
		item := items[i]
		if item.IsSeparator || item.IsDisabled || skip(i) {
			continue
		}
		name := getRowString(rowFormat, zdict.Item{Name: item.Name, Value: item.Value})
		if strings.HasPrefix(strings.ToLower(name), prefix) {
			return i, true
		}
	}
	return -1, true
}

// typeAhead moves the popup's hover row to the row found by typing km, and returns true if km was a character it handled.
func (ml *MenuList) typeAhead(list *zgridlist.GridListView, km zkeyboard.KeyMod, down bool) bool {
	skip := func(i int) bool { return list.DisabledCells[strconv.Itoa(i)] }
	cur, err := strconv.Atoi(list.CurrentHoverID)
	if err != nil {
		cur = -1
	}
	i, handled := ml.typing.find(ml.popupItems, "", skip, cur, km, down) // popupItems are already formatted with RowFormat
	if i != -1 {
		id := strconv.Itoa(i)
		list.SetHoverID(id)
		list.ScrollToCellAndLayout(id)
	}
	return handled
}

// isSingleSelect is true if ml has one value selected, set from fixed items.
func (ml *MenuList) isSingleSelect() bool {
	return !ml.IsMultiple && !ml.IsStatic && ml.CreateItemsFunc == nil && ml.EditFunc == nil
}

// typeAheadSelect selects the item found by typing km when a single select menu is closed and its view has focus, like a
// native select does, calling SelectedHandlerFunc as edited and storing it. It returns true if km was a character it handled.
func (ml *MenuList) typeAheadSelect(km zkeyboard.KeyMod, down bool) bool {
	if !ml.isSingleSelect() { // others have several selected, or items made when needed
		return false
	}
	items := ml.fixedItems
	cur := slices.IndexFunc(items, func(item MenuListItem) bool { return item.Selected })
	skip := func(i int) bool { return items[i].IsAction }
	i, handled := ml.typing.find(items, ml.RowFormat, skip, cur, km, down)
	if i != -1 && i != cur {
		for j := range items {
			items[j].Selected = (j == i)
		}
		ml.UpdateTitleAndImage()
		if ml.SelectedHandlerFunc != nil {
			ml.SelectedHandlerFunc(true)
		}
		ml.saveToStore()
	}
	return handled
}

// placeSelectedRowOver returns the y of the popup's top, and how far to scroll its list, so the selected row is centered
// over nv, like a native select. The popup is kept inside nv's window, showing fewer rows with a scroll bar if needed.
func (ml *MenuList) placeSelectedRowOver(nv *zview.NativeView, list *zgridlist.GridListView, stack *zcontainer.StackView) (index int, top, scrollY float64, found bool) {
	const winMarg = 4
	index, rowTop, rowH, found := ml.selectedRowTop(list)
	win := zwindow.FromNativeView(nv)
	if !found || win == nil {
		return 0, 0, 0, false
	}
	r := nv.AbsoluteRect()
	want := r.Pos.Y + (r.Size.H-rowH)/2 - rowTop // the popup's top that puts the row over nv, if all rows are shown
	total := win.ContentRect().Size              // what PopupView calculates the popup's size with
	maxY := win.ContentRect().Size.H - winMarg
	list.ShowBar = false
	full, _ := stack.CalculatedSize(total)
	top = math.Max(want, winMarg)
	bottom := math.Min(want+full.H, maxY)
	if bottom-top < full.H { // it doesn't fit, so show as many rows as do, and scroll so the row is still over nv
		list.ShowBar = true
		for n := int((bottom-top)/rowH) + 1; n > 0; n-- {
			list.MaxRowsForFullSize = n
			s, _ := stack.CalculatedSize(total)
			if s.H <= bottom-top {
				break
			}
		}
	}
	return index, top, top - want, true
}

// selectedRowTop returns the index of the first selected item's row, its y from the top of the popup, and its height.
// Like GridListView.ForEachCell, a row's height includes the list's CellSpacing.H, rounded up to whole pixels.
func (ml *MenuList) selectedRowTop(list *zgridlist.GridListView) (index int, top, height float64, found bool) {
	top = topMarg
	for i, item := range ml.popupItems {
		h := math.Ceil(list.CellHeightFunc(strconv.Itoa(i)) + list.CellSpacing.H)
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
func (ml *MenuList) NavigateWithin(crumbPath, searchText string, done func(subView zview.View, crumbPathLeft string)) {
	if zuiparts.ExtractCrumb(&crumbPath) != "menu" {
		done(nil, crumbPath)
		return
	}
	crumb := zuiparts.ExtractCrumb(&crumbPath)
	if ml.View != nil {
		ml.MinWidth = ml.View.Rect().Size.W
	}
	ml.popupScrolledTo(crumb, func(row zview.View) {
		done(row, crumbPath)
	})
}

// FindChildWithCrumbs finds the row view in a menu/<item name> crumbPath, if the popup is open and the row is created.
func (ml *MenuList) FindChildWithCrumbs(rootView zview.View, crumbPath string) (child zview.View, crumbPathLeft string, dir zgeo.Alignment) {
	rest := crumbPath
	if ml.currentList == nil || zuiparts.ExtractCrumb(&rest) != "menu" {
		return nil, crumbPath, zgeo.AlignmentNone
	}
	id := ml.rowIDForCrumb(zuiparts.ExtractCrumb(&rest))
	if id == "" {
		return nil, crumbPath, zgeo.AlignmentNone
	}
	if rest != "" {
		id += "/" + rest
	}
	child, crumbPathLeft, dir = ml.currentList.FindChildWithCrumbs(ml.currentList, id)
	if child == nil {
		return nil, crumbPath, dir
	}
	return child, crumbPathLeft, dir
}

// rowIDForCrumb returns the id of the open popup's row for the item named crumb, or "" if it has none.
// The name is the crumb, not the index, as the items when searching can differ from the ones when opening,
// like actions that need a selection.
func (ml *MenuList) rowIDForCrumb(crumb string) string {
	for i, item := range ml.popupItems {
		if item.Name == crumb {
			return strconv.Itoa(i)
		}
	}
	return ""
}

func (ml *MenuList) ClosePopup() {
	if ml.closePopup != nil {
		ml.closePopup(false)
	}
}

func (ml *MenuList) HandleShortcut(sc zkeyboard.KeyMod, inFocus bool) bool {
	items := ml.getItems()
	for i, item := range items {
		if item.IsDisabled {
			continue
		}
		if item.Shortcut.Matches(sc) {
			if ml.CreateItemsFunc != nil {
				// ml.items = ml.CreateItemsFunc() // we need to re-generate menu items -- done in getItems above
				item = items[i]
				if item.Function != nil {
					go item.Function()
					return true
				}
				zlog.Assert(ml.ActionHandlerFunc != nil)
				id := item.Value.(string)
				ml.ActionHandlerFunc(id)
				return true
			}
		}
	}
	return false
}

func (ml *MenuList) updateCellSelection(grid *zgridlist.GridListView, id string) {
	// zlog.Info("updateCellSelection:", id)
	i, _ := strconv.Atoi(id)
	if zlog.ErrorIf(i >= len(ml.popupItems), i, len(ml.popupItems), ml.Name) {
		return
	}
	item := ml.popupItems[i]
	col := ml.TextColor
	if grid.IsHoverCell(id) {
		col = grid.HoverColor.ContrastingGray()
	} else if item.TextColor.Valid {
		col = item.TextColor
	}
	if item.IsDisabled || ml.IsStatic {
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

func (ml *MenuList) createRow(grid *zgridlist.GridListView, id string) zview.View {
	v := zcontainer.New("id")
	i, _ := strconv.Atoi(id)
	item := ml.popupItems[i]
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
		status.SetFont(ml.Font)
		if item.Selected {
			status.SetText("√")
		}
		v.Add(status, zgeo.CenterLeft, marg)
	}
	marg.W += 20
	title := zlabel.New(item.Name)
	title.SetText(item.Name)
	title.SetObjectName("title")
	font := *ml.Font
	if item.IsAction {
		font.Style = zgeo.FontStyleItalic
	}
	title.SetFont(&font)
	v.Add(title, zgeo.CenterLeft, marg)

	marg.W = 8

	if ml.ImagePath != "" {
		sval := fmt.Sprint(item.Value)
		spath := path.Join(ml.ImagePath, sval+".png")
		iv := zimageview.NewWithCachedPath(spath, zgeo.SizeD(32, 20))
		iv.DownsampleImages = true
		v.Add(iv, zgeo.CenterRight, marg)
		marg.W += gap + imageWidth
	}
	if ml.HasLabelColor {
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
	if ml.hasShortcut {
		singleLetterKey := false
		str := item.Shortcut.AsString(singleLetterKey)
		keyLabel := zlabel.New(str)
		title.SetObjectName("shortcut")
		font := ml.Font
		font.Style = zgeo.FontStyleBold
		keyLabel.SetFont(font)
		v.Add(keyLabel, zgeo.CenterRight, marg)
		marg.W += gap + shortcutWidth
	}
	return v
}

func (ml *MenuList) saveToStore() {
	if ml.StoreKey != "" {
		dict := zdict.Dict{}
		for _, item := range ml.fixedItems {
			if item.Selected {
				str := fmt.Sprint(item.Value)
				dict[str] = true
			}
		}
		zkeyvalue.DefaultStore.SetDict(dict, ml.StoreKey, true)
	}
	ml.needsSave = false
}

func (ml *MenuList) Dump() {
	for _, item := range ml.fixedItems {
		zlog.Info("MDump:", item.Name, item.Selected)
	}
}

func (ml *MenuList) AddSearchItems(ctx context.Context, parent *zuiparts.SearchItem, searchText string, recursive bool) {
	si := parent.MakeChild(searchText, zuiparts.NormalField, ml.Name, "menu", "", reflect.TypeOf(ml), "", !recursive)
	if !recursive {
		return
	}
	for _, ditem := range ml.getItems() {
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
