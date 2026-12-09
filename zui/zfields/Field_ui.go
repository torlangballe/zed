//go:build zui

package zfields

import (
	"context"
	"reflect"
	"strings"

	"github.com/torlangballe/zed/zui/ztext"
	"github.com/torlangballe/zed/zui/zuiparts"
	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zstr"
)

// Widgeter is an interface to make a type create its own view when built with zfields package.
// It is registered with the RegisterWidgeter function, and specified with the zui:"widget:xxx" tag.
type Widgeter interface {
	Create(fv *FieldView, f *Field) zview.View
	// SetValue(view zview.View, val any)
}

// SetupWidgeter is a Widgeter that also can setup its field before creation
type SetupWidgeter interface {
	SetupField(f *Field)
}

type FieldsTransformer interface { // Used on a struct shown with FieldView right before converting a struct to gui, to transform any fields. Not done at ForEach level
	Transformations() map[string]reflect.Value
}

var (
	widgeters      = map[string]Widgeter{}
	creators       = map[string]func(in *FieldView, f *Field, val any) zview.View{}
	DarkModeWhiten = zgeo.ColorNewGray(0.9, 1)
)

func init() {
	callSetupWidgeter = setupWidgeter
}

func RegisterWidgeter(name string, w Widgeter) {
	widgeters[name] = w
}

func RegisterCreator(typeName string, create func(in *FieldView, f *Field, val any) zview.View) {
	creators[typeName] = create
}

func (f *Field) SetFont(view zview.View, from *zgeo.Font) {
	to := view.(ztext.TextOwner)
	size := f.Styling.Font.Size
	if size <= 0 {
		if from != nil {
			size = from.Size
		} else {
			size = zgeo.FontDefaultSize
		}
	}
	style := f.Styling.Font.Style
	if from != nil {
		style = from.Style
	}
	if style == zgeo.FontStyleUndef {
		style = zgeo.FontStyleNormal
	}
	var font *zgeo.Font
	if f.Styling.Font.Name != "" {
		font = zgeo.FontNew(f.Styling.Font.Name, size, style)
	} else if from != nil {
		font = new(zgeo.Font)
		*font = *from
	} else {
		font = zgeo.FontNice(size, style)
	}
	// zlog.Info("Field SetFont:", view.Native().Hierarchy(), *font)
	to.SetFont(font)
}

func setupWidgeter(f *Field) {
	w := widgeters[f.WidgetName]
	if w != nil {
		sw, _ := w.(SetupWidgeter)
		if sw != nil {
			sw.SetupField(f)
		}
	}
}

func AddPlatonicFieldSearchItem(ctx context.Context, parent *zuiparts.SearchItem, searchText string, finfo FieldInfo) {
	ptype := zuiparts.EditableField
	if finfo.Field.IsStatic() {
		ptype = zuiparts.NormalField
	}
	var desc string
	if finfo.Field.Tooltip != "" && !strings.HasPrefix(finfo.Field.Tooltip, ".") {
		desc = finfo.Field.Tooltip
	} else {
		desc = finfo.Field.Description
	}
	title := finfo.Field.TitleOrName()
	si := parent.MakeChild(searchText, ptype, title, finfo.Field.FieldName, "", finfo.StructField.Type, desc, false)
	if finfo.Field.Enum != "" {
		for _, item := range GetEnum(finfo.Field.Enum) {
			si.AddChild(searchText, zuiparts.NormalField, item.Name, item.Name, "", reflect.TypeOf(item.Value), "")
		}
	}
	parent.AddIfMatch(si)
}

func AddSearchItemsForInfoWithValue(ctx context.Context, structure any, params FieldParameters, fields []Field, parent *zuiparts.SearchItem, searchText string) {
	transformations := map[string]reflect.Value{}
	sft, _ := structure.(FieldsTransformer)
	if sft != nil {
		transformations = sft.Transformations()
	}
	zstr.AddToSet(&params.UseInValues, "$fullrow")
	ForEachField(structure, params, fields, func(each FieldInfo) bool {
		if each.Field.HasFlag(FlagIsNotGUISearchable) {
			return true
		}
		labelTitle := each.Field.TitleOrName()
		ptype := zuiparts.NormalField
		if each.Field.IsStatic() {
			ptype = zuiparts.EditableField
		}
		rval, got := transformations[each.Field.FieldName]
		if !got {
			rval = each.ReflectValue
		}
		var text string
		uis, stringer := rval.Interface().(UIStringer)
		if each.Field.Enum != "" || each.Field.LocalEnum != "" {
			si := parent.MakeChild(searchText, ptype, "!"+labelTitle, each.Field.FieldName, "", rval.Type(), "", false)
			_, selected := GetEnumFromNameOrGetter(each.Field, each.Field.Enum, structure, rval)
			for _, item := range selected {
				si.AddChild(searchText, zuiparts.NormalField, "!"+item.Name, item.Name, item.Name, reflect.TypeOf(item.Value), "")
			}
			parent.AddIfMatch(si)
			return true
		} else if stringer {
			text = uis.ZUIString(false)
		} else if rval.Kind() == reflect.Slice {
			// TODO: do it!
		} else if rval.Kind() == reflect.Struct {
			si := parent.MakeChild(searchText, ptype, labelTitle, each.Field.FieldName, "", rval.Type(), "", false)
			AddSearchItemsForInfoWithValue(ctx, rval.Interface(), params, nil, si, searchText)
			parent.AddIfMatch(si)
			return true
		} else {
			text = rval.String()
		}
		parent.AddChild(searchText, zuiparts.NormalField, "!"+labelTitle, each.Field.FieldName, text, rval.Type(), "")
		return true
	})
}
