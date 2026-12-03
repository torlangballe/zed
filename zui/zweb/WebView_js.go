package zweb

import (
	"syscall/js"

	"github.com/torlangballe/zed/zui/zalert"
	"github.com/torlangballe/zed/zui/zdom"
	"github.com/torlangballe/zed/zui/zwindow"
	"github.com/torlangballe/zed/zutil/zfloat"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zhttp"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zslices"
	"github.com/torlangballe/zed/zutil/zstr"
	"github.com/torlangballe/zed/zutil/ztimer"
)

type nativeWebView struct {
}

func (v *WebView) init(minSize zgeo.Size, isFrame bool) {
	v.minSize = minSize
	stype := "div"
	if isFrame {
		stype = "iframe"
	}
	v.Element = zdom.DocumentJS.Call("createElement", stype)
	v.Element.Set("id", "ifrm")
	v.Element.Set("overflow", "auto")
	v.Element.Set("style", "position:absolute")
	if isFrame {
		v.Element.Set("allow", "encrypted-media")
		v.Element.Set("frameBorder", "0")
		// The browser jumps to a #fragment before images etc are loaded and laid out, so it ends up in the wrong place.
		// Re-scroll to the fragment's element once everything is loaded.
		v.Element.Call("addEventListener", "load", js.FuncOf(func(this js.Value, args []js.Value) any {
			v.scrollToURLFragment()
			return nil
		}))
	}
	// doc := v.Element.Get("document")
	// zlog.Info("Doc:", doc.IsUndefined())
	v.SetObjectName("webview") // must be after creation
	v.View = v

	repeater := ztimer.Repeat(0.5, func() bool {
		// zlog.Info("cddoc:", v.JSGet("contentDocument").IsUndefined(), v.Element.Get("document").IsUndefined())
		contentDoc := v.JSGet("contentDocument")
		// zlog.Info("CDOC:", contentDoc, zdom.DocumentJS)
		if !contentDoc.IsUndefined() && !contentDoc.IsNull() {
			newURL := contentDoc.Get("location").Get("href").String()
			if newURL != v.url {
				old := v.url
				v.url = newURL
				v.History = append(v.History, newURL)
				v.updateWidgets()
				v.setTitle()
				if v.URLChangedFunc != nil {
					v.URLChangedFunc(newURL, old)
				}
			}
		}
		return true
	})
	v.AddOnRemoveFunc(repeater.Stop)
}

func (v *WebView) scrollToURLFragment() {
	contentDoc := v.JSGet("contentDocument")
	if contentDoc.IsUndefined() || contentDoc.IsNull() {
		return // cross-origin, can't access
	}
	hash := contentDoc.Get("location").Get("hash").String()
	if len(hash) < 2 {
		return
	}
	id := js.Global().Call("decodeURIComponent", hash[1:])
	e := contentDoc.Call("getElementById", id)
	if e.IsNull() {
		return
	}
	e.Call("scrollIntoView")
}

func (v *WebView) SetRect(r zgeo.Rect) {
	v.NativeView.SetRect(r)
	if v.UseAutoHeight {
		v.SetJSStyle("height", "auto")
	}
}

func (v *WebView) updateWidgets() {
	if v.Back != nil {
		v.Back.SetUsable(len(v.History) > 1)
	}
}

func (v *WebView) SetCookies(cookieMap map[string]string) {
	if cookieMap != nil {
		str := zstr.GetArgsAsURLParameters(cookieMap)
		contentDoc := v.JSGet("contentDocument")
		zlog.Info("SetCookieDoc:", contentDoc.IsUndefined())
		contentDoc.Set("cookie", str)
		// v.Element.Get("document").Set("cookie", str)
	}
}

func (v *WebView) setTitle() {
	str := v.url
	win := zwindow.FromNativeView(&v.NativeView)
	if win != nil {
		// zlog.Info("SetWebViewURLTitle:", str)
		win.SetTitle(str)
	}
	if v.TitleLabel != nil {
		v.TitleLabel.SetText(str)
	}
}

func (v *WebView) SetURL(surl string) {
	v.Element.Set("src", surl)
	old := v.url
	v.url = surl
	if len(v.History) == 0 || zslices.Top(v.History) != surl {
		v.History = append(v.History, surl)
		v.updateWidgets()
	}
	if old != "" && v.URLChangedFunc != nil {
		v.URLChangedFunc(surl, old)
	}
	v.setTitle()
}

func (v *WebView) FetchHTMLAndSet(surl string) {
	var html string
	// zlog.Info("WebView.FetchHTMLAndSet:", surl)
	params := zhttp.MakeParameters()
	_, err := zhttp.Get(surl, params, &html)
	if err != nil {
		zalert.ShowError(err)
		return
	}
	v.SetHTMLContent(html)
}

func (v *WebView) SetHTMLContent(html string) {
	// zlog.Info("WebView.SetHTML", len(html))
	v.Element.Set("innerHTML", html)
}

func (v *WebView) CalculatedSize(total zgeo.Size) (s, max zgeo.Size) {
	h := v.JSGet("scrollHeight").Float()
	zfloat.Maximize(&h, v.minSize.H)
	return zgeo.SizeD(v.minSize.W, h), zgeo.Size{}
}
