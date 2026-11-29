//go:build zui

package zwidgets

import (
	"time"

	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/ztime"
	"github.com/torlangballe/zed/zutil/ztimer"
)

type ActivityView struct {
	zimageview.XImageView
	rotationSecs  float64
	AlwaysVisible bool
	repeater      *ztimer.Repeater
	start         time.Time
}

func NewActivityView(size zgeo.Size) *ActivityView {
	if size.IsNull() {
		size = zgeo.SizeD(16, 14)
	}
	path := "images/zcore/activity.png"
	v := &ActivityView{}
	v.Init(v, "activity", path, size)
	v.rotationSecs = 1.5
	v.repeater = ztimer.NewRepeater()
	v.SetInteractive(false)
	v.SetDefaultLightenAmountForMode()
	v.SetAlpha(0)
	return v
}

func (v *ActivityView) StopOrStart(start bool) {
	if start {
		v.Start()
	} else {
		v.Stop()
	}
}

func (v *ActivityView) Start() {
	if !v.start.IsZero() {
		return
	}
	v.start = time.Now()
	v.repeater.Set(0.1, false, func() bool {
		v.SetAlpha(1)
		t := ztime.Since(v.start)
		deg := 360 * (t / v.rotationSecs)
		v.Rotate(deg)
		return true
	})
}

func (v *ActivityView) Stop() {
	v.start = time.Time{}
	v.repeater.Stop()
	if !v.AlwaysVisible {
		v.SetAlpha(0)
	}
}

func (v *ActivityView) IsStopped() bool {
	return v.repeater.IsStopped()
}

func (v *ActivityView) SetValueWithAny(val any) {
	on := val.(bool)
	// zlog.Info("ActivityView.SetValueWithAny", on)
	if on {
		v.Start()
	} else {
		v.Stop()
	}
}
