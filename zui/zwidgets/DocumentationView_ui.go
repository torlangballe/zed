//go:build zui

package zwidgets

import (
	"context"
	"reflect"
	"strings"

	"github.com/torlangballe/zed/zui"
	"github.com/torlangballe/zed/zui/zapp"
	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zkeyboard"
	"github.com/torlangballe/zed/zui/zpresent"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zui/zweb"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zmarkdown"
	"github.com/torlangballe/zed/zutil/zstr"
	"github.com/torlangballe/zed/zutil/ztimer"
)

// https://apple.stackexchange.com/questions/365857/create-system-preferences-url-to-privacy-files-and-folders-in-10-15-catalina
// https://dillinger.io

type DocumentationIconView struct {
	zimageview.XImageView
	docPath string
	Modal   bool
}

type DocumentationView struct {
	zcontainer.StackView
	WebView *zweb.WebView
	// OldContentHash int64 -- what is this?
}

var (
	DocumentationDefaultIconColor = zstyle.GrayCur(0.9, 0.5)
	DocumentationViewDefaultModal = false
	DocumentationShowInBrowser    bool
	DocumentationCookieMap        map[string]string
)

func DocumentationIconViewNew(docPath, anchor string) *DocumentationIconView {
	v := &DocumentationIconView{}
	v.XImageView.Init(v, "doc", "images/zcore/docs-icon.png", zgeo.SizeBoth(20))
	v.SetColor(DocumentationDefaultIconColor())
	v.Modal = DocumentationViewDefaultModal
	v.SetSearchable(true)
	v.docPath = docPath
	v.SetPressedHandler("", zkeyboard.ModifierNone, func() {
		// editor := CodeEditorViewNew("editor")
		// attr := PresentViewAttributes{}
		// PresentView(editor, attr, func(win *Window) {
		// }, nil)
		DocumentationViewPresent(docPath, anchor, "", v.Modal, nil) // go
	})
	return v
}

func (v *DocumentationIconView) NavigateWithin(crumbPath, searchText string, done func(subView zview.View, crumbPathLeft string)) {
	if !v.IsSearchable() {
		return
	}
	// doc := zuiparts.ExtractCrumb(&crumbPath)
	// if doc != v.docPath {
	// 	zlog.Error("DocumentationIconView.NavigateWithin got wrong doc:", doc, "!=", v.docPath)
	// 	return
	// }
	header := zuiparts.ExtractCrumb(&crumbPath)
	DocumentationViewPresent(v.docPath, header, searchText, false, nil)
}

func (v *DocumentationView) handleURLChange(surl, oldURL string) {
	var rest string
	if zstr.HasPrefix(surl, oldURL, &rest) {
		if zstr.FirstRuneAsString(rest) == "#" {
			return
		}
	}
	// This is done because jumping to a new page sometimes doesn't scroll to top
	// TODO: Should be general in WebView? Figure out why.
	v.SetYContentOffset(0)
}

func DocumentationViewNew(minSize zgeo.Size) *DocumentationView {
	v := &DocumentationView{}
	v.Init(v, true, "docview")
	v.SetSpacing(0)

	isFrame := true
	isMakeBar := true
	v.WebView = zweb.NewView(minSize, isFrame, isMakeBar)
	v.WebView.URLChangedFunc = v.handleURLChange
	v.Add(v.WebView.Bar, zgeo.TopLeft|zgeo.HorExpand)
	v.Add(v.WebView, zgeo.TopLeft|zgeo.Expand)

	if zui.DebugOwnerMode {
		edit := zimageview.NewWithCachedPath("images/zcore/edit-dark-gray.png", zgeo.SizeBoth(zweb.DefaultBarIconSize))
		edit.DownsampleImages = true
		// edit.SetPressedHandler(v.startEdit)
		v.WebView.Bar.Add(edit, zgeo.CenterLeft)
	}
	return v
}

// func (v *DocumentationView) startEdit() {
// 	zlog.Info("Edit")
// 	editor := zcode.NewEditorView("", 50, 50)
// 	hstack := v.NativeView.Child("hstack").(*zcontainer.StackView)
// 	hstack.AddAdvanced(editor, zgeo.TopLeft|zgeo.Expand, zgeo.SizeNull, zgeo.SizeNull, 0, false)
// 	v.ArrangeChildren()
// }

// func setCSSFile(win *Window, surl string) {
// 	var css string
// 	params := zhttp.MakeParameters()
// 	_, err := zhttp.Get(surl, params, &css)
// 	if zlog.OnError(err) {
// 		return
// 	}
// 	wdoc := win.element.Get("document")
// 	style := wdoc.Call("createElement", "style")
// 	style.Set("innerHTML", css)
// 	body := wdoc.Get("body")
// 	body.Call("insertBefore", style, body.Get("firstElementChild"))
// 	zlog.Info("DOCSTYLE:", style, len(css))

// }

func DocumentationViewPresent(doc, anchor, highlight string, modal bool, done func()) error {
	path := zapp.MakeMarkdownURL(doc, anchor, highlight, false)
	zlog.Info("DocPresent:", path)
	if DocumentationShowInBrowser {
		opts := zwindow.Options{
			URL: path,
		}
		zwindow.Open(opts)
		return nil
	}
	opts := zwindow.Options{}
	opts.ID = "doc:" + path
	if zwindow.ExistsActivate(opts.ID) {
		return nil
	}
	v := DocumentationViewNew(zgeo.SizeD(980, 800))

	attr := zpresent.AttributesDefault()
	attr.Options = opts
	attr.FocusView = v.WebView.Bar
	if modal {
		attr.ModalCloseOnOutsidePress = true
		attr.Modal = true
	}
	attr.PresentedFunc = func(win *zwindow.Window) {
		if win == nil {
			return
		}
		// zlog.Info("SetCookie", path, DocumentationCookieMap)
		v.WebView.SetCookies(DocumentationCookieMap)
		v.WebView.SetURL(path)
		if strings.Contains(path, "#") {
			ztimer.StartIn(0.5, func() {
				v.WebView.SetURL(path)
			})
		}
		if done != nil {
			done()
		}
	}
	zpresent.PresentView(v, attr)
	return nil
}

func (v *DocumentationIconView) AddSearchItems(ctx context.Context, parent *zuiparts.SearchItem, searchText string, recursive bool) {
	if !v.IsSearchable() {
		return
	}
	si := parent.MakeChild(searchText, zuiparts.NormalField, "doc", v.ObjectName(), "", reflect.TypeOf(v), v.ToolTip(), !recursive)
	for _, kv := range zapp.CachedHeadingPartsForDoc[v.docPath+".md"] {
		header := kv.Key
		if header == "" {
			header = "prelude"
		}
		crumb := zmarkdown.HeaderToAnchorID(header)
		si.AddChild(searchText, zuiparts.Documentation, header, crumb, kv.Value, reflect.TypeOf(kv), "")
	}
	parent.AddIfMatch(si)

}
