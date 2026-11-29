package zlabel

import (
	"fmt"
	"strings"

	"github.com/torlangballe/zed/zui/zdom"
	"github.com/torlangballe/zed/zui/zkeyboard"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/ztextinfo"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zutil/zdevice"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zlog"
)

func (label *Label) InitAsLink(view zview.View, title, surl string, newWindow bool) {
	label.MakeJSElement(view, "a")
	label.init(title)
	label.SetURL(surl, newWindow)
}

func (label *Label) Init(view zview.View, text string) {
	label.MakeJSElement(view, "label")
	label.init(text)
}

func (label *Label) init(text string) {
	// zlog.Info("Label New:", label.textInfo.SplitItems, text)
	style := label.JSStyle()
	style.Set("textAlign", "left")
	style.Set("lineHeight", "1")
	style.Set("whiteSpace", "preWrap")
	label.pressWithModifierToClipboard = -1
	label.SetColor(zstyle.DefaultFGColor())
	label.wrap = ztextinfo.WrapNone
	label.SetObjectName(text)
	label.SetMaxLines(1)
	label.SetKeyHandler(func(km zkeyboard.KeyMod, down bool) bool {
		if down || km.Modifier != 0 || label.PressedHandler() == nil {
			return false
		}
		if km.Key.IsReturnish() {
			label.PressedHandler()()
			return true
		}
		return false
	})
	label.SetText(text)
	f := zgeo.FontNice(zgeo.FontDefaultSize, zgeo.FontStyleNormal)
	label.SetFont(f)
	setPadding(label)
}

func (label *Label) SetURL(surl string, newWindow bool) {
	label.JSSet("href", surl)
	label.SetUsable(surl != "")
	if newWindow {
		label.JSSet("target", "_blank")
		label.JSSet("rel", "noopener noreferrer")
		return
	}
	label.JSSet("target", "")
	label.JSSet("rel", "")
}


func (v *Label) SetText(text string) {
	if v.Text() == text {
		return
	}
	v.text = text
	v.NativeView.SetInnerText(text)
	setPadding(v)
}

// SetStyledText sets html as the label's content, so tags like <b>, <i>, <u>, <s> and <code> style the text.
// Only use it with trusted html, or escape any text that isn't. Text() returns the text without the tags.
func (v *Label) SetStyledText(html string) {
	v.JSSet("innerHTML", html)
	v.text = v.JSGet("innerText").String()
	setPadding(v)
}

func setPadding(v *Label) {
	pad := v.margin

	pad.Pos.Y++
	if zdevice.CurrentWasmBrowser != zdevice.Safari && zdevice.OS() != zdevice.MacOSType {
		pad.Pos.Y++
	}
	v.SetNativePadding(pad)
}

func (v *Label) SetBGColor(c zgeo.Color) {
	v.NativeView.SetBGColor(c)
}

func (v *Label) SetFont(font *zgeo.Font) {
	v.NativeView.SetFont(font)
	setPadding(v)
}

func (v *Label) SetWrap(wrap ztextinfo.WrapType) {
	zlog.Assert(wrap == ztextinfo.WrapTailTruncate || wrap == ztextinfo.WrapChar)
	v.wrap = wrap
	v.SetMaxLines(v.maxLines)
}

func (v *Label) SetMaxLines(max int) {
	// zlog.Info("Label.SetMaxLines:", max, v.ObjectName())
	v.maxLines = max
	style := v.JSStyle()
	if max == 1 {
		// style.Set("overflow", "hidden")
		// style.Set("display", "inline-block")
		// zlog.Info("Label.SetMaxLines here!")
		// style.Set("text-overflow", "ellipsis")
		style.Set("whiteSpace", "nowrap")
	} else {
		style.Set("overflow", "hidden")
		style.Set("textOverflow", "initial")
		style.Set("whiteSpace", "pre-wrap")
	}
	if v.wrap == ztextinfo.WrapTailTruncate {
		style.Set("overflow", "hidden")
		style.Set("textOverflow", "ellipsis")
	} else if v.wrap == ztextinfo.WrapChar {

		style.Set("word-break", "break-all")
		style.Set("textOverflow", "clip")
	}
	setVerticalAlignment(v) // as it depends on v.wrap
	// v.SetStyleForAllPlatforms("line-clamp", fmt.Sprint(max))
}

func (v *Label) SetRect(r zgeo.Rect) {
	if zdevice.CurrentWasmBrowser == zdevice.Firefox {
		r.IncMinY(-1)
	}
	r.Size.H--
	v.NativeView.SetRect(r)
}

// SetTextAlignment sets the horizontal and vertical alignment of the text within the label.
// Vertical alignment uses flex, which stops text-overflow ellipsis working, so it isn't done for WrapTailTruncate labels.
func (v *Label) SetTextAlignment(a zgeo.Alignment) {
	v.alignment = a
	str := "left"
	if a&zgeo.Right != 0 {
		str = "right"
	} else if a&zgeo.HorCenter != 0 {
		str = "center"
	}
	v.JSStyle().Set("textAlign", str)
	setVerticalAlignment(v)
}

// setVerticalAlignment applies the vertical part of v.alignment, or removes it if top, none or v truncates.
func setVerticalAlignment(v *Label) {
	style := v.JSStyle()
	justify := ""
	if v.wrap != ztextinfo.WrapTailTruncate && v.alignment&zgeo.Top == 0 {
		if v.alignment&zgeo.Bottom != 0 {
			justify = "flex-end"
		} else if v.alignment&zgeo.VertCenter != 0 {
			justify = "center"
		}
	}
	if justify == "" {
		style.Set("display", "")
		style.Set("flexDirection", "")
		style.Set("justifyContent", "")
		return
	}
	style.Set("display", "flex")
	style.Set("flexDirection", "column") // so justifyContent is vertical, and the text stretches across for textAlign
	style.Set("justifyContent", justify)
}

func (v *Label) SetMargin(m zgeo.Rect) {
	v.margin = m
	setPadding(v)
}

func (v *Label) SetDropShadow(shadow ...zgeo.DropShadow) {
	var parts []string
	for _, s := range shadow {
		str := fmt.Sprintf("%dpx %dpx %dpx %s ", int(s.Delta.W), int(s.Delta.H), int(s.Blur), zdom.MakeRGBAString(s.Color))
		parts = append(parts, str)
	}
	v.SetJSStyle("textShadow", strings.Join(parts, ", "))
}

func (v *Label) OutsideDropStroke(delta float64, col zgeo.Color) {
	var drops []zgeo.DropShadow
	for x := -delta; x <= delta; x++ {
		for y := -delta; y <= delta; y++ {
			drop := zgeo.MakeDropShadow(x, y, 0, col)
			drops = append(drops, drop)
		}
	}
	v.SetDropShadow(drops...)
}
