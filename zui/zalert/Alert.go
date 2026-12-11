//go:build zui

package zalert

import (
	"math"

	"github.com/torlangballe/zed/zui/zbutton"
	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zkeyboard"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zpresent"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/ztext"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zscreen"
	"github.com/torlangballe/zed/zutil/zstr"
	"github.com/torlangballe/zed/zutil/zwords"
)

//  Created by Tor Langballe on /7/11/15.

type Alert struct {
	Text                       string
	OKButton                   string
	CancelButton               string
	OtherButton                string
	UploadButton               string
	DestructiveButton          string
	SubText                    string
	BuildGUI                   bool
	HandleUpload               func(data []byte, filename string)
	DialogView                 zview.View
	MimesOrExtensionsForUpload []string
}

type StatusSetter interface {
	Clear(id string)
	ClearAll()
	SetError(id, str string, secs int, details ...any)
	SetOKText(id, str string, secs int, details ...any)
}

type Result int

const (
	Cancel Result = iota
	OK
	Destructive
	Other
	Upload
	borderMargin = 10
)

func init() {
	zpresent.ShowErrorFunc = func(title, subTitle string) {
		a := New(title)
		a.SubText = subTitle
		a.Show(nil)
	}
}

func New(items ...interface{}) *Alert {
	a := &Alert{}
	str := zstr.Spaced(items...)
	a.OKButton = zwords.OK()
	a.Text = str
	return a
}

func NewWithCancel(items ...interface{}) *Alert {
	a := New(items...)
	a.SetCancel("")
	return a
}

func (a *Alert) SetCancel(text string) {
	if text == "" {
		text = zwords.Cancel()
	}
	a.CancelButton = text
}

// func (a *Alert) SetOther(text string) {
// 	a.OtherButton = text
// }

// func (a *Alert) SetDestructive(text string) {
// 	a.DestructiveButton = text
// }

// func (a *Alert) SetSub(text string) {
// 	a.SubText = text
// }

func Show(items ...interface{}) {
	a := New(items...)
	a.Show(nil)
}

func Ask(title string, handle func(ok bool)) {
	alert := NewWithCancel(title)
	alert.Show(func(a Result) {
		handle(a == OK)
	})
}

func ShowError(err error, items ...interface{}) {
	str := zstr.Spaced(items...)
	if err != nil {
		str = zstr.Concat("\n", err, str)
	}
	a := New(str)
	a.Show(nil)
	zlog.Error(zlog.StackAdjust(1), str, err)
}

func (a *Alert) ShowOK(handle func()) {
	a.Show(func(a Result) {
		if handle != nil && a == OK {
			handle()
		}
	})
}

// var SetStatus func(parts ...interface{}) = func(parts ...interface{}) {
// 	zlog.Info(parts...)
// }

// var StatusLabel *widgets.StatusLabel

// var statusTimer *ztimer.Timer

// ShowStatus shows an status/error in a label on gui, and can hide it after secs
// func ShowStatus(secs float64, parts ...interface{}) {
// 	// zlog.Info("ShowStatus", len(parts))
// 	SetStatus(parts...)
// 	if statusTimer != nil {
// 		statusTimer.Stop()
// 	}
// 	if secs != 0 {
// 		statusTimer = ztimer.StartIn(secs, func() {
// 			statusTimer = nil
// 			SetStatus("")
// 		})
// 	}
// }

func (a *Alert) addButtonIfNotEmpty(stack, bar *zcontainer.StackView, text string, handle func(result Result), result Result) {
	if text != "" {
		if result == Upload {
			zlog.Assert(a.HandleUpload != nil)
			button := zbutton.New(text)
			button.SetUploader(a.MimesOrExtensionsForUpload, func(data []byte, filename string) {
				a.HandleUpload(data, filename)
				zpresent.Close(a.DialogView, false, nil)
			}, nil, nil)
			bar.Add(button, zgeo.CenterRight)
		} else {
			button := zbutton.New(text)
			bar.Add(button, zgeo.CenterRight)
			if result == Cancel {
				button.MakeEscapeCanceler()
			}
			button.SetPressedHandler("", zkeyboard.ModifierNone, func() {
				zpresent.Close(stack, result == Cancel, func(dismissed bool) {
					if handle != nil {
						handle(result)
					}
				})
			})
			// 	button.SetKeyHandler(func(km zkeyboard.KeyMod, down bool) bool {
			// 		zlog.Info("PRess:", km.Key.IsReturnish(), km.Modifier)
			// 		if !down {
			// 			return false
			// 		}
			// 		if km.Key.IsReturnish() && km.Modifier == 0 {
			// 			zpresent.Close(stack, result == Cancel, func(dismissed bool) {
			// 				if handle != nil {
			// 					handle(result)
			// 				}
			// 			})
			// 			return true
			// 		}
			// 		return false
			// 	})
		}
	}
}

func (a *Alert) Show(handle func(result Result)) {
	if a.UploadButton != "" || a.OKButton != zwords.OK() {
		a.BuildGUI = true
	}
	if !a.BuildGUI {
		a.showNative(handle)
		return
	}

	textWidth := math.Min(640, zscreen.GetMain().Rect.Size.W/2)

	stack := zcontainer.StackViewVert("alert")
	stack.SetMargin(zgeo.RectFromXY2(borderMargin, borderMargin, -borderMargin, -borderMargin))
	stack.SetBGColor(zstyle.DefaultBGColor())

	label := zlabel.New(a.Text)
	label.SetFont(zgeo.FontNice(zgeo.FontDefaultSize, zgeo.FontStyleNormal))
	label.SetMaxLines(0)
	label.SetMaxWidth(textWidth)
	stack.Add(label, zgeo.TopCenter|zgeo.HorExpand)
	if a.SubText != "" {
		subLabel := zlabel.New(a.SubText)
		subLabel.SetMaxLines(0)
		subLabel.SetFont(zgeo.FontNice(zgeo.FontDefaultSize-2, zgeo.FontStyleNormal))
		// subLabel.SetMaxLines(4)
		stack.Add(subLabel, zgeo.TopCenter|zgeo.HorExpand)
	}
	bar := zcontainer.StackViewHor("bar")
	stack.Add(bar, zgeo.TopRight|zgeo.HorExpand, zgeo.SizeD(0, 10))

	a.addButtonIfNotEmpty(stack, bar, a.CancelButton, handle, Cancel)
	a.addButtonIfNotEmpty(stack, bar, a.DestructiveButton, handle, Destructive)
	a.addButtonIfNotEmpty(stack, bar, a.OtherButton, handle, Other)
	a.addButtonIfNotEmpty(stack, bar, a.UploadButton, handle, Upload)
	a.addButtonIfNotEmpty(stack, bar, a.OKButton, handle, OK)

	a.DialogView = stack
	att := zpresent.AttributesDefault()
	att.Modal = true
	zpresent.PresentView(stack, att)
}

// addButton adds an OK or Cancel button to bar, that calls done, and then close with dismissed set for Cancel if done returns true.
func addButton(bar *zcontainer.StackView, title string, isOKButton bool, done func(isOKButton bool) (close bool), close func(dismissed bool)) *zbutton.Button {
	button := zbutton.New(title)
	button.SetMinWidth(80)
	bar.Add(button, zgeo.TopRight)
	button.SetPressedHandler("", zkeyboard.ModifierNone, func() {
		button.SetUsable(false)
		go func() {
			if done(isOKButton) {
				close(!isOKButton)
			} else {
				button.SetUsable(true)
			}
		}()
	})
	return button
}

const DisableOKCancelKeyDefaults = 1

func PresentOKCanceledView(view zview.View, title string, att zpresent.Attributes, barViews []zview.View, done func(ok bool) (close bool)) {
	stack := zcontainer.StackViewVert("alert")
	stack.SetBGColor(zstyle.DefaultBGColor())
	stack.SetMargin(zgeo.RectFromXY2(borderMargin, borderMargin, -borderMargin, -borderMargin))

	stack.Add(view, zgeo.TopCenter|zgeo.Expand)
	bar := zcontainer.StackViewHor("bar")
	bar.SetMargin(zgeo.RectFromXY2(5, 5, -5, -5))
	stack.Add(bar, zgeo.TopRight|zgeo.HorExpand, zgeo.SizeD(0, 2))

	close := func(dismissed bool) {
		zpresent.Close(stack.Native().Parent(), dismissed, nil)
	}
	cancelButton := addButton(bar, "Cancel", false, done, close)
	okButton := addButton(bar, "OK", true, done, close)
	if att.CustomFlags&DisableOKCancelKeyDefaults == 0 {
		okButton.MakeReturnKeyDefault()
		cancelButton.MakeEscapeCanceler()
	}
	for _, v := range barViews {
		bar.Add(v, zgeo.TopLeft)
	}
	att.Modal = true
	if title != "" {
		zpresent.PresentTitledView(stack, title, att, nil, nil)
	} else {
		zpresent.PresentView(stack, att)
	}
}

// PopupOKCanceledView pops up view with a Cancel and OK button below, and a title bar if title isn't empty, over the
// over view, with zcontainer.PopupOver. It is modal: the rest of the page is dimmed and can't be used while it's open.
// done is called when a button is pressed, and it closes if done returns true. Return presses OK, unless in a
// multi-line text view, and Escape closes it as a Cancel, calling done(false) without the option to stay open.
func PopupOKCanceledView(view, over zview.View, title string, barViews []zview.View, done func(ok bool) (close bool)) {
	root := zcontainer.StackViewVert("alert#type:dialog") // a <dialog> is shown modally, see zview.NativeView.SetAsTopLayer
	root.SetSpacing(0)
	root.SetBGColor(zstyle.DefaultBGColor())
	root.SetDropShadow(zstyle.DropShadowDefault())
	if zstyle.Dark {
		root.SetStroke(1, zgeo.ColorDarkGray, false)
	}
	if title != "" {
		titleBar, _ := zpresent.MakeBar(title, zgeo.HorCenter)
		root.Add(titleBar, zgeo.TopCenter|zgeo.HorExpand)
	}
	stack := zcontainer.StackViewVert("alert")
	stack.SetMargin(zgeo.RectFromXY2(borderMargin, borderMargin, -borderMargin, -borderMargin))
	stack.Add(view, zgeo.TopCenter|zgeo.Expand)
	bar := zcontainer.StackViewHor("bar")
	bar.SetMargin(zgeo.RectFromXY2(5, 5, -5, -5))
	stack.Add(bar, zgeo.TopRight|zgeo.HorExpand, zgeo.SizeD(0, 2))
	root.Add(stack, zgeo.TopCenter|zgeo.Expand)

	var closePopup func(dismissed bool)
	doneCalled := false // set when a button calls done, so closing doesn't call it again
	close := func(dismissed bool) {
		doneCalled = true
		closePopup(dismissed)
	}
	addButton(bar, "Cancel", false, done, close)
	okButton := addButton(bar, "OK", true, done, close)
	okButton.SetStroke(2, zstyle.Col(zgeo.ColorNew(0.4, 0.4, 1, 1), zgeo.ColorNew(0.8, 0.8, 1, 1)), true) // the look of MakeReturnKeyDefault,
	okButton.SetCorner(6)                                                                                 // its window key handler doesn't get keys from a popup
	for _, v := range barViews {
		bar.Add(v, zgeo.TopLeft)
	}
	stack.SetKeyHandler(func(km zkeyboard.KeyMod, down bool) bool { // root's key handler is PopupOver's, for Escape
		if !down || !km.Key.IsReturnish() || km.Modifier != zkeyboard.ModifierNone {
			return false
		}
		tv, _ := stack.GetFocusedChildView(false).(*ztext.TextView)
		if tv != nil && tv.MaxLines() > 1 {
			return false
		}
		okButton.ClickAll()
		return true
	})
	closePopup = zcontainer.PopupOver(root, over, view, zgeo.TopLeft, zgeo.Rect{}, func(dismissed bool) {
		if !doneCalled { // closed with Escape
			go done(false)
		}
	})
}
