package schema

import (
	"slices"
	"strings"
	"time"

	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/optional"
)

func TextInput(path string) *Field { return newField("text_input", path) }

func Textarea(path string) *Field { return newField("textarea", path) }

func HiddenField(path string) *Field { return newField("hidden", path) }

func Slider(path string) *Field { return newField("slider", path) }

func ColorPicker(path string) *Field { return newField("color_picker", path) }

func CodeEditor(path string) *Field { return newField("code_editor", path) }

func Select(path string) *Field { return newField("select", path) }

func Checkbox(path string) *Field { return newField("checkbox", path) }

func CheckboxList(path string) *Field { return newField("checkbox_list", path) }

func Toggle(path string) *Field { return newField("toggle", path) }

func ToggleButtons(path string) *Field { return newField("toggle_buttons", path) }

func Radio(path string) *Field { return newField("radio", path) }

func DateTimePicker(path string) *Field { return newField("datetime_picker", path) }

func DatePicker(path string) *Field { return newField("date_picker", path) }

func TimePicker(path string) *Field { return newField("time_picker", path) }

func MarkdownEditor(path string) *Field { return newField("markdown_editor", path) }

// TableSelect renders a searchable tabular option picker (single or multiple) backed by Options or Relationship.
func TableSelect(path string) *Field { return newField("table_select", path).Searchable() }

// ModalTableSelect renders a modal-based searchable tabular option picker backed by Options or Relationship.
func ModalTableSelect(path string) *Field { return newField("modal_table_select", path).Searchable() }

// CustomField renders a custom React component registered in createFilagoReactApp.
func CustomField(path, component string) *Field {
	return newField("custom_field", path).Prop("component", component)
}

// ViewField is a Filament-compatible alias for CustomField rendering a registered custom component.
func ViewField(path, component string) *Field {
	return CustomField(path, component)
}

// FileUpload creates a file upload field. Configure its destination with Disk
// and Directory; the resource lifecycle commits staged tokens before dehydration.
func FileUpload(path string) *Field { return newField("file_upload", path) }

func TagsInput(path string) *Field { return newField("tags_input", path) }

func KeyValue(path string) *Field { return newField("key_value", path) }

// RichEditor creates a rich HTML editor field with automatic server-side HTML sanitization.
func RichEditor(path string) *Field {
	f := newField("rich_editor", path)
	f.sanitizeHTML = true
	return f
}

func (f *Field) Email() *Field {
	f.props["input_type"] = "email"
	return f.Rules(Email())
}

func (f *Field) Password(revealable ...bool) *Field {
	f.props["input_type"] = "password"
	f.props["revealable"] = len(revealable) > 0 && revealable[0]
	return f
}

func (f *Field) Numeric() *Field {
	f.props["input_type"] = "number"
	return f.Rules(Numeric())
}

func (f *Field) Tel() *Field {
	f.props["input_type"] = "tel"
	return f
}

func (f *Field) URL() *Field {
	f.props["input_type"] = "url"
	return f.Rules(URL())
}

func (f *Field) Mask(mask string) *Field {
	f.props["mask"] = mask
	return f
}

// MoneyMask formats the TextInput as a localized currency mask on the frontend.
func (f *Field) MoneyMask(currency string, decimals ...int) *Field {
	dec := 2
	if len(decimals) > 0 && decimals[0] >= 0 {
		dec = decimals[0]
	}
	f.props["mask"] = "money"
	f.props["money_currency"] = currency
	f.props["money_decimals"] = dec
	if _, hasPrefix := f.props["prefix"]; !hasPrefix && currency != "" {
		f.props["prefix"] = currency
	}
	return f
}

func (f *Field) MinLength(n int) *Field {
	f.props["min_length"] = n
	return f.Rules(MinLength(n))
}

func (f *Field) MaxLength(n int) *Field {
	f.props["max_length"] = n
	return f.Rules(MaxLength(n))
}

func (f *Field) MinValue(n float64) *Field {
	f.props["min"] = n
	return f.Rules(Min(n))
}

func (f *Field) MaxValue(n float64) *Field {
	f.props["max"] = n
	return f.Rules(Max(n))
}

func (f *Field) Step(step float64) *Field {
	f.props["step"] = step
	return f
}

func (f *Field) ColumnsCount(n int) *Field {
	f.props["columns"] = n
	return f
}

func (f *Field) Inline(enabled ...bool) *Field {
	f.props["inline"] = optional.Bool(enabled)
	return f
}

func (f *Field) Grouped(enabled ...bool) *Field {
	f.props["grouped"] = optional.Bool(enabled)
	return f
}

func (f *Field) Rows(n int) *Field {
	f.props["rows"] = n
	return f
}

// Autosize configures a Textarea to automatically grow vertically as the user types.
func (f *Field) Autosize(enabled ...bool) *Field {
	f.props["autosize"] = optional.Bool(enabled)
	return f
}

func (f *Field) Language(lang string) *Field {
	f.props["language"] = lang
	return f
}

func (f *Field) Timezone(tz string) *Field {
	f.props["timezone"] = tz
	return f
}

func (f *Field) DisplayFormat(layout string) *Field {
	f.props["display_format"] = layout
	return f
}

func (f *Field) Seconds(enabled ...bool) *Field {
	f.props["seconds"] = optional.Bool(enabled)
	return f
}

func (f *Field) MinDate(date string) *Field {
	f.props["min_date"] = date
	return f.Rules(AfterOrEqual(date))
}

func (f *Field) MaxDate(date string) *Field {
	f.props["max_date"] = date
	return f.Rules(BeforeOrEqual(date))
}

// evaluateDateLimits replaces a limit such as "today", or the path of another field, with the
// date that the calendar of the client needs. It removes a limit that has no date.
func (f *Field) evaluateDateLimits(ec *EvalContext, props map[string]any) {
	if f.kind != "date_picker" && f.kind != "datetime_picker" {
		return
	}
	for _, name := range []string{"min_date", "max_date"} {
		target, ok := props[name].(string)
		if !ok {
			continue
		}
		if limit, _, ok := ec.referenceDate(target); ok {
			props[name] = limit.Format("2006-01-02T15:04:05")
		} else {
			delete(props, name)
		}
	}
}

// DisabledDates sets the dates that the user cannot select, as "2006-01-02".
func (f *Field) DisabledDates(dates ...string) *Field {
	disabled := slices.Clone(dates)
	f.props["disabled_dates"] = disabled
	return f.Rules(optionalRule(func(ec *EvalContext, label string, value any) string {
		date := strings.TrimSpace(convert.Display(value))
		if t, ok := convert.Time(value); ok {
			date = t.Format(time.DateOnly)
		}
		if slices.Contains(disabled, date) {
			return ec.invalid("validation.disabled_date", "The selected :attribute date is unavailable.", label, nil)
		}
		return ""
	}))
}

func (f *Field) CustomBlocks(blocks ...string) *Field {
	f.props["custom_blocks"] = slices.Clone(blocks)
	return f
}

func (f *Field) MergeTags(tags ...string) *Field {
	f.props["merge_tags"] = slices.Clone(tags)
	return f
}

func (f *Field) ToolbarButtons(buttons ...string) *Field {
	f.props["toolbar_buttons"] = slices.Clone(buttons)
	return f
}

func (f *Field) DisableToolbarButtons(buttons ...string) *Field {
	f.props["disable_toolbar_buttons"] = slices.Clone(buttons)
	return f
}

func (f *Field) Separator(sep string) *Field {
	f.props["separator"] = sep
	return f
}

func (f *Field) Suggestions(items ...string) *Field {
	f.props["suggestions"] = slices.Clone(items)
	return f
}

func (f *Field) SplitKeys(keys ...string) *Field {
	f.props["split_keys"] = slices.Clone(keys)
	return f
}

func (f *Field) KeyLabel(label string) *Field {
	f.props["key_label"] = label
	return f
}

func (f *Field) ValueLabel(label string) *Field {
	f.props["value_label"] = label
	return f
}

func (f *Field) EditableKeys(enabled ...bool) *Field {
	f.props["editable_keys"] = optional.Bool(enabled)
	return f
}

func (f *Field) EditableValues(enabled ...bool) *Field {
	f.props["editable_values"] = optional.Bool(enabled)
	return f
}

func (f *Field) Range(min, max float64) *Field {
	f.props["min"] = min
	f.props["max"] = max
	f.props["range"] = true
	return f
}

func (f *Field) Pips(enabled ...bool) *Field {
	f.props["pips"] = optional.Bool(enabled)
	return f
}

func (f *Field) RGB() *Field {
	f.props["format"] = "rgb"
	return f
}

func (f *Field) HSL() *Field {
	f.props["format"] = "hsl"
	return f
}

func (f *Field) RGBA() *Field {
	f.props["format"] = "rgba"
	return f
}
