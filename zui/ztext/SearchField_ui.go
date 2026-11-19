//go:build zui

package ztext

import (
	"fmt"

	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zutil/zgeo"
)

type SearchField struct {
	zcontainer.StackView
	TextView *TextView
}

func NewSearchField(style Style, chars int, isFilter bool) *SearchField {
	s := &SearchField{}
	s.StackView.Init(s, false, "search-stack")
	s.SetCorner(11)
	// s.SetMargin(zgeo.RectFromXY2(-2, -2, 0, 12))
	// s.SetMinSize(zgeo.SizeD(0, 34))
	style.Type = Search
	tv := NewView("", style, chars, 1)
	tv.SetColor(zstyle.DefaultFGColor())
	tv.JSSet("className", "rounded")
	s.TextView = tv
	tv.SetCorner(11)
	tv.SetObjectName("search")
	// tv.SetMargin(zgeo.RectFromXY2(0, 3, -24, -10))
	// tv.SetMargin(zgeo.RectFromXY2(0, 3, -24, -10))
	tv.SetNativePadding(zgeo.RectFromXY2(18, 4, -4, -2))
	tv.JSSet("inputmode", "search")
	tv.UpdateSecs = 0.2
	icon := "magnifier"
	if isFilter {
		icon = "filter"
	}
	path := fmt.Sprintf("images/zcore/%s.png", icon)
	iv := zimageview.XNew("icon", path, zgeo.SizeD(12, 12))
	iv.SetDefaultLightenAmountForMode()
	iv.SetAlpha(0.4)
	s.Add(tv, zgeo.CenterRight|zgeo.Expand, zgeo.SizeD(16, 0))
	s.Add(iv, zgeo.CenterLeft, zgeo.SizeD(6, 0)).Free = true
	tv.SetValueHandler("zsearch.ShowMag", func(edited bool) {
		iv.Show(tv.Text() == "")
		// zlog.Info("Show:", t.Text() == "")
	})
	return s
}

func (v *SearchField) CalculatedSize(total zgeo.Size) (s, max zgeo.Size) {
	s, max = v.StackView.CalculatedSize(total)
	return s, max
}

func (v *SearchField) SetValueHandler(id string, handler func(edited bool)) {
	v.TextView.SetValueHandler(id, handler)
}

func (v *SearchField) Text() string {
	return v.TextView.Text()
}

func (v *SearchField) SetText(str string) {
	v.TextView.SetText(str)
}
