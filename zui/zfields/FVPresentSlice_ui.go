//go:build zui

package zfields

import (
	"reflect"
	"strings"

	"github.com/torlangballe/zed/zui/zalert"
	"github.com/torlangballe/zed/zui/zcheckbox"
	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zpresent"
	"github.com/torlangballe/zed/zui/zstyle"
	"github.com/torlangballe/zed/zui/ztext"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zutil/zbool"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zreflect"
	"github.com/torlangballe/zed/zutil/zslices"
	"github.com/torlangballe/zed/zutil/zstr"
)

func accumulateSlice(accSlice, fromSlice reflect.Value) {
	for i := 0; i < fromSlice.Len(); i++ {
		var has bool
		av := fromSlice.Index(i).Interface()
		for j := 0; j < accSlice.Len(); j++ {
			if reflect.DeepEqual(av, accSlice.Index(j).Interface()) {
				has = true
				break
			}
		}
		if !has {
			zslices.AddAtEnd(accSlice.Addr().Interface(), av)
		}
	}
}

// reduceLocalEnumField removes all enum key/vals in enumField that are not in fromVal.
// It is run on local enum fields for each slice value om enumField, except first, which is editStructPtr.
func reduceLocalEnumField(editStructPtr any, enumField reflect.Value, index int, fromStruct reflect.Value, f *Field) {
	ei, findex := FindLocalFieldWithFieldName(editStructPtr, f.LocalEnum)
	if zlog.ErrorIf(findex == -1, f.Name, f.LocalEnum) {
		return
	}
	zslices.CopyTo(ei.Addr().Interface(), ei.Interface())
	zlog.Assert(ei.Kind() == reflect.Slice)
	field := zreflect.FieldForIndex(fromStruct.Interface(), FlattenIfAnonymousOrZUITag, findex)
	fromVal := field.ReflectValue
	// zlog.Info("reduceLocalEnumField", f.Name, findex, ei.Len(), ei.Type(), fromStruct.Type(), fromStruct.Kind())
	for i := 0; i < ei.Len(); {
		eval := ei.Index(i)
		var has bool
		for j := 0; j < fromVal.Len(); j++ {
			if reflect.DeepEqual(eval.Interface(), fromVal.Index(j).Interface()) {
				has = true
				break
			}
		}
		if has {
			i++
		} else {
			zslices.RemoveAt(ei.Addr().Interface(), i)
		}
	}
}

func reduceSliceField(reduceSlice, fromSlice reflect.Value) {
	var reduced bool
	for i := 0; i < reduceSlice.Len(); {
		rval := reduceSlice.Index(i).Interface()
		var has bool
		for j := 0; j < fromSlice.Len(); j++ {
			fval := fromSlice.Index(j).Interface()
			if reflect.DeepEqual(rval, fval) {
				has = true
				break
			}
		}
		if has {
			i++
		} else {
			zslices.RemoveAt(reduceSlice.Addr().Interface(), i)
			reduced = true
		}
	}
	if reduced {
		zslices.AddEmptyElementAtEnd(reduceSlice.Addr().Interface())
	}
}

func EditStructAnySlice(structSlicePtr any, params FieldViewParameters, title string, att zpresent.Attributes, done func(ok bool) (close bool)) {
	EditOrViewStructAnySlice(structSlicePtr, false, params, title, att, done)
}

func ViewStructAnySlice(structSlicePtr any, params FieldViewParameters, title string, att zpresent.Attributes, done func(ok bool) (close bool)) {
	EditOrViewStructAnySlice(structSlicePtr, true, params, title, att, done)
}

func EditOrViewStructAnySlice(structSlicePtr any, isReadOnly bool, params FieldViewParameters, title string, att zpresent.Attributes, done func(ok bool) (close bool)) {
	sliceVal := reflect.ValueOf(structSlicePtr)
	if sliceVal.Kind() == reflect.Pointer {
		sliceVal = sliceVal.Elem()
	}
	editStructRVal := zslices.MakeAnElementOfSliceRValType(sliceVal)
	editStructRVal.Set(sliceVal.Index(0)) // we make a copy, not just first
	editStruct := editStructRVal.Addr().Interface()
	sliceLength := sliceVal.Len()
	unknownBoolViewIDs := map[string]bool{}

	ve := EditingSpecialName
	if isReadOnly {
		ve = ViewingSpecialName
	}
	zslices.Add(&params.FieldParameters.UseInValues, DialogUseInSpecialName, ve)
	if params.IsEditOnNewStruct {
		zslices.Add(&params.FieldParameters.UseInValues, FirstEditSpecialName)
	}

	params.MultiSliceEditInProgress = (sliceLength > 1)
	wasAllNotZero := map[string]bool{}

	ForEachField(editStruct, params.FieldParameters, nil, func(each FieldInfo) bool {
		var notEqual bool
		var notZero bool
		for i := 0; i < sliceLength; i++ {
			finfo := zreflect.FieldForIndex(sliceVal.Index(i).Interface(), FlattenIfAnonymousOrZUITag, each.FieldIndex) // (fieldRefVal reflect.Value, sf reflect.StructField) {
			sliceField := finfo.ReflectValue

			if !sliceField.CanInterface() || !each.ReflectValue.CanInterface() {
				continue
			}
			setupWidgeter(each.Field)
			if each.Field.LocalEnum != "" {
				if i != 0 {
					reduceLocalEnumField(editStruct, each.ReflectValue, each.FieldIndex, sliceVal.Index(i), each.Field)
				}
				continue
			}
			if each.ReflectValue.Kind() == reflect.Slice {
				if i != 0 {
					reduceSliceField(each.ReflectValue, sliceField)
				}
				continue
			} else if !each.ReflectValue.IsZero() {
				notZero = true
			}
			if !reflect.DeepEqual(sliceField.Interface(), each.ReflectValue.Interface()) {
				if each.Field.IsStatic() {
					if each.ReflectValue.Kind() == reflect.Slice {
						// zlog.Info("IsStatEq set:", each.StructField.Name, sliceField.Interface(), each.ReflectValue.Interface())
						accumulateSlice(each.ReflectValue, sliceField)
					} else {
						// zlog.Info("IsStatEq clear:", each.StructField.Name, sliceField.Interface(), each.ReflectValue.Interface())
						each.ReflectValue.Set(reflect.Zero(each.ReflectValue.Type()))
					}
				} else {
					each.ReflectValue.Set(reflect.Zero(each.ReflectValue.Type()))
				}
				notEqual = true
				break
			}
		}
		// zlog.Info("ForEach2:", each.Field.Name, each.ReflectValue.Type(), each.ReflectValue.Interface(), notEqual, each.Field.Enum)
		if notEqual {
			if each.ReflectValue.Kind() == reflect.Bool {
				unknownBoolViewIDs[each.StructField.Name] = true
				// zslices.AddEmptyElementAtEnd(val.Addr().Interface())
			}
		} else if notZero {
			wasAllNotZero[each.StructField.Name] = true
		}
		return true
	})

	fview := FieldViewNew("OkCancel", editStruct, params)
	fview.SetCanTabFocus(true) // we need view to have focus to avoid things below modal still having focus
	update := true
	fview.Build(update)
	for bid := range unknownBoolViewIDs {
		view, _, _ := fview.FindNamedViewOrInLabelized(bid, nil)
		check, _ := view.(*zcheckbox.CheckBox)
		if check != nil {
			check.SetValue(zbool.Unknown)
		}
	}

	var wildCards zview.View
	if sliceLength > 1 {
		wild := zlabel.New("Use *x*->*y* to replace x in each item with y,\nreplacing wildcards with their matches")
		wild.SetMaxLines(2)
		wildCards = wild // We need to
		wild.SetCanTabFocus(false)
		wild.SetTextAlignment(zgeo.TopCenter)
		wild.SetFont(zgeo.FontNice(zgeo.FontDefaultSize, zgeo.FontStyleNormal))
		wild.SetColor(zgeo.ColorGray)
		wild.SetPressedDownHandler("", 0, func() bool { // fills in the pattern in an empty text field being edited
			tv := getFocusedEmptyTextView(&fview.NativeView)
			if tv != nil {
				tv.SetText("*x*->*y*")
			}
			return true
		})
	}
	// originalStruct := zreflect.CopyAny(editStruct)
	if isReadOnly { // popped up without buttons, it closes on Escape or a press outside it
		root := zcontainer.StackViewVert("view")
		root.SetSpacing(0)
		root.SetBGColor(zstyle.DefaultBGColor())
		root.SetDropShadow(zstyle.DropShadowDefault())
		if zstyle.Dark {
			root.SetStroke(1, zgeo.ColorDarkGray, false)
		}
		if title != "" || att.DocumentationIconPath != "" {
			root.Add(zpresent.MakeTitleBar(title, att.DocumentationIconPath), zgeo.TopCenter|zgeo.HorExpand)
		}
		root.Add(fview, zgeo.TopCenter|zgeo.Expand)
		align := zgeo.TopLeft
		if att.PlaceOverView == nil { // PopupOver uses the window's top view
			align = zgeo.Center
		}
		zcontainer.PopupOver(root, att.PlaceOverView, fview, align, zgeo.Rect{}, nil)
		return
	}
	var barViews []zview.View
	if wildCards != nil {
		barViews = append(barViews, wildCards)
	}
	// zlog.Info("EDIT Struct:", zlog.Full(originalStruct))
	zalert.PopupOKCanceledView(fview, att.PlaceOverView, title, att.DocumentationIconPath, att.CustomFlags, barViews, func(ok bool) (close bool) { // over the window if PlaceOverView is nil
		return structSliceEditOKCanceled(ok, fview, params, sliceVal, wasAllNotZero, done)
	})
}

// structSliceEditOKCanceled is called when OK or Cancel is pressed in the editor fview made by EditOrViewStructAnySlice.
// On OK, it checks required fields, and sets the edited fields in each item of sliceVal, replacing wildcards if several.
// It returns false to keep the editor open, otherwise what done returns.
func structSliceEditOKCanceled(ok bool, fview *FieldView, params FieldViewParameters, sliceVal reflect.Value, wasAllNotZero map[string]bool, done func(ok bool) (close bool)) (close bool) {
	sliceLength := sliceVal.Len()
	var doClose = new(zbool.BoolInd)
	if ok {
		err := fview.ToData(true)
		if err != nil {
			return false
		}
		hasRequiredGroups := map[string][]string{}
		ForEachField(fview.Data(), params.FieldParameters, nil, func(each FieldInfo) bool {
			// zlog.Info("origFieldReflectValue1:", each.Field.Name, each.ReflectValue.Interface(), each.Field.Flags, each.Field.IsStatic(), FlagIsButton, FlagIsStatic)
			if each.StructField.Tag.Get("zui") == "-" {
				zlog.Info("SHOULD THIS HAPPEN?")
				return true // skip to next
			}
			if !params.MultiSliceEditInProgress && each.Field.Required != "" {
				zero := each.ReflectValue.IsZero()
				if each.Field.Required == RequiredSingleValue {
					if zero {
						zalert.Show("Field '" + each.Field.TitleOrName() + "' can't be empty")
						doClose.FromBool(false)
						return false
					}
				} else {
					if zero {
						g, has := hasRequiredGroups[each.Field.Required]
						// zlog.Info("Has:", has, g, each.Field.Required, each.StructField.Name)
						if !has || len(g) > 0 {
							hasRequiredGroups[each.Field.Required] = append(hasRequiredGroups[each.Field.Required], each.Field.TitleOrName())
						}
					} else {
						hasRequiredGroups[each.Field.Required] = []string{}
					}
				}

			}
			bid := each.StructField.Name
			view, _, _ := fview.FindNamedViewOrInLabelized(bid, each.Field)
			check, _ := view.(*zcheckbox.CheckBox)
			isCheck := (check != nil)
			if isCheck && check.Value().IsUnknown() {
				return true // skip to next
			}
			f := findFieldWithIndex(&fview.Fields, each.FieldIndex)
			if f.IsStatic() {
				return true // means continue
			}
			//! finfo, _ := zreflect.FieldForName(originalStruct, FlattenIfAnonymousOrZUITag, each.StructField.Name)
			//! origFieldReflectValue := finfo.ReflectValue
			// zlog.Info("origFieldReflectValue:", each.Field.Name, origFieldReflectValue.Interface())
			if params.MultiSliceEditInProgress && each.ReflectValue.Kind() == reflect.Slice {
				if f.Enum == "" && f.StringSep == "" { // todo: let it through if its a UISetStringer
					// zlog.Info("Skip non-enum slice in multi-edit:", each.StructField.Name)
					return true // skip to next
				}
			}
			var wildTransformer *zstr.WildCardTransformer
			var wildFrom, wildTo string
			if sliceLength > 1 && each.ReflectValue.Kind() == reflect.String { // !origFieldReflectValue.IsZero() &&
				if zstr.SplitN(each.ReflectValue.String(), "->", &wildFrom, &wildTo) && strings.Contains(wildFrom, "*") && strings.Contains(wildTo, "*") {
					tv, _ := view.(*ztext.TextView)
					if tv != nil {
						wildTransformer, err = zstr.NewWildCardTransformer(wildFrom, wildTo)
						if err != nil {
							zalert.ShowError(err)
						}
					}
				}
			}
			if wildTransformer != nil {
				for i := 0; i < sliceLength; i++ {
					finfo := zreflect.FieldForIndex(sliceVal.Index(i).Addr().Interface(), FlattenIfAnonymousOrZUITag, each.FieldIndex) // (fieldRefVal reflect.Value, sf reflect.StructField) {
					sliceField := finfo.ReflectValue
					replaced, err := wildTransformer.Transform(sliceField.String())
					if err != nil {
						zlog.Error("transform", err)
					} else {
						sliceField.SetString(replaced)
					}
				}
				return true
			}
			if (!each.ReflectValue.IsZero() || wasAllNotZero[each.StructField.Name]) || sliceLength == 1 || isCheck {
				for i := 0; i < sliceLength; i++ {
					itemRVal := sliceVal.Index(i)
					if itemRVal.Kind() != reflect.Pointer {
						itemRVal = itemRVal.Addr()
					}
					finfo := zreflect.FieldForIndex(itemRVal.Interface(), FlattenIfAnonymousOrZUITag, each.FieldIndex) // (fieldRefVal reflect.Value, sf reflect.StructField) {
					sliceField := finfo.ReflectValue
					sliceField.Set(each.ReflectValue)
				}
			}
			return true
		})
		for _, fields := range hasRequiredGroups {
			if len(fields) > 0 {
				doClose.FromBool(false)
				zalert.Show("All of fields:", strings.Join(fields, "/"), "can't be empty")
				break
			}
		}
	}
	if ok && !doClose.IsUnknown() {
		return doClose.IsTrue()
	}
	return done(ok)
}

func EditStructSlice[S any](structSlicePtr *[]S, params FieldViewParameters, title string, att zpresent.Attributes, done func(ok bool) (close bool)) {
	EditOrViewStructSlice(structSlicePtr, false, params, title, att, done)
}

func ViewStructSlice[S any](structSlicePtr *[]S, params FieldViewParameters, title string, att zpresent.Attributes, done func(ok bool) (close bool)) {
	EditOrViewStructSlice(structSlicePtr, true, params, title, att, done)
}

func EditOrViewStructSlice[S any](structSlicePtr *[]S, isReadOnly bool, params FieldViewParameters, title string, att zpresent.Attributes, done func(ok bool) (close bool)) {
	EditOrViewStructAnySlice(structSlicePtr, isReadOnly, params, title, att, done)
}

// Edit/View Struct functions are in FieldView_ui.go

func getFocusedEmptyTextView(parent *zview.NativeView) *ztext.TextView {
	tv, _ := parent.GetFocusedChildView(false).(*ztext.TextView)
	if tv != nil && tv.Text() == "" {
		return tv
	}
	return nil
}
