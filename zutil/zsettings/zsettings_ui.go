//go:build zui

package zsettings

import (
	"context"
	"reflect"

	"github.com/torlangballe/zed/zui/zcheckbox"
	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zkeyvalue"
	"github.com/torlangballe/zed/zutil/zlocale"
)

type SettingsView struct {
	zcontainer.StackView
}

// SettingsIcon is an icon that pops up a SettingsView when pressed. It makes the SettingsView searchable by searching one
// that isn't presented, and navigates to something in it by popping it up.
type SettingsIcon struct {
	zimageview.XImageView // its SubPart is the popped up settings view while it is open, so search can find things in it
}

var PopupViewFunc func(view, on zview.View, done func()) // done, if not nil, is called when view is presented

func AddSettingsChecks(s *zcontainer.StackView, changedFunc func()) {
	addSettingsCheck(s, "Week Starts on Monday", zlocale.IsMondayFirstInWeek, changedFunc)
	addSettingsCheck(s, "Show Week Numbers", zlocale.IsShowWeekNumbersInCalendars, changedFunc)
	addSettingsCheck(s, "Use 24-hour Clock", zlocale.IsUse24HourClock, changedFunc)
	addSettingsCheck(s, "Show Month before Day", zlocale.IsShowMonthBeforeDay, changedFunc)
}

func addSettingsCheck(s *zcontainer.StackView, title string, option *zkeyvalue.Option[bool], changedFunc func()) *zcheckbox.CheckBox {
	check, label, stack := zcheckbox.NewWithLabel(false, title, "")
	label.SetColor(zgeo.ColorNewGray(0.2, 1))
	label.SearchByText = true
	s.Add(stack, zgeo.CenterLeft)
	if option != nil {
		check.SetOn(option.Get())
		check.SetValueHandler("", func(edited bool) {
			option.Set(check.On(), true)
			if changedFunc != nil {
				changedFunc()
			}
		})
	}
	return check
}

func NewView() *SettingsView {
	v := &SettingsView{}
	v.Init(v, true, "settings")
	v.SetMarginS(zgeo.SizeBoth(10))
	v.SetBGColor(zgeo.ColorLightGray)
	AddSettingsChecks(&v.StackView, nil)
	check, label, stack := zcheckbox.NewWithLabel(zstyle.Dark, "Dark Mode", "zstyle.DarkMode")
	label.SetColor(zgeo.ColorNewGray(0.2, 1))
	label.SearchByText = true
	v.Add(stack, zgeo.CenterLeft)
	check.SetValueHandler("", func(edited bool) {
		zstyle.Dark = check.On()
		zkeyvalue.DefaultStore.SetBool(zstyle.Dark, "zstyle.DarkMode", true)
		zwindow.GetMain().Reload()
	})
	return v
}

func NewIcon() *SettingsIcon {
	v := &SettingsIcon{}
	v.Init(v, "settings", "images/zcore/settings.png", zgeo.SizeD(18, 18))
	v.SetDefaultLightenAmountForMode()
	v.SetSearchable(true)
	v.SetPressedHandler("", 0, func() {
		v.popView(nil)
	})
	return v
}

// popView pops up a SettingsView, and calls done, if not nil, with it once it is presented.
func (v *SettingsIcon) popView(done func(sv *SettingsView)) {
	sv := NewView()
	v.SubPart = sv
	sv.AddOnRemoveFunc(func() {
		if v.SubPart == sv {
			v.SubPart = nil
		}
	})
	var doneFunc func()
	if done != nil {
		doneFunc = func() { done(sv) }
	}
	PopupViewFunc(sv, v, doneFunc)
}

// AddSearchItems adds the items of a settings view that isn't presented, as the real one doesn't exist until it is popped up.
func (v *SettingsIcon) AddSearchItems(ctx context.Context, parent *zuiparts.SearchItem, searchText string, recursive bool) {
	si := parent.MakeChild(searchText, zuiparts.NormalField, "Settings", v.ObjectName(), "", reflect.TypeOf(v), v.ToolTip(), !recursive)
	if !recursive {
		return
	}
	sv := NewView()
	sv.AddSearchItems(ctx, si, searchText, recursive)
	sv.PerformAddRemoveFuncs(false) // it is never added to a window, so this is where its remove functions run
	parent.AddIfMatch(si)
}

// NavigateWithin pops up the settings view, and calls done with it once it is presented, with the crumbs left to find something in it.
// done gets nil if it doesn't appear.
func (v *SettingsIcon) NavigateWithin(crumbPath, searchText string, done func(subView zview.View, crumbPathLeft string)) {
	v.popView(func(sv *SettingsView) {
		if !sv.HasSize() { // the popup failed to open
			done(nil, crumbPath)
			return
		}
		done(sv, zuiparts.ExtractOwnCrumb(sv, crumbPath)) // skips the settings view's own crumb
	})
}
