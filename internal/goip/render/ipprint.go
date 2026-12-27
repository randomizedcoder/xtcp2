package render

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/jsonw"
)

// PrintKind is json_print.c's enum output_type: which of the two outputs a
// print_* call writes to.
type PrintKind int

const (
	// PrintFP is PRINT_FP: the text alone.
	PrintFP PrintKind = iota
	// PrintJSON is PRINT_JSON: the JSON member alone.
	PrintJSON
	// PrintAny is PRINT_ANY: whichever the printer is producing.
	PrintAny
)

// Printer is iproute2's json_print.c over one buffer, for the renders that
// are a sequence of print_* calls rather than a struct: under -j the
// PrintJSON and PrintAny calls build json_writer's document, and
// otherwise the PrintFP and PrintAny calls write their format. The text
// formats are Go's, transcribed from the C ones.
type Printer struct {
	json bool
	// oneline is -o, under which NL writes a backslash.
	oneline bool
	b       []byte
	// layout is json_writer's state, for -j.
	layout jsonw.Layout
	// units is -h and -iec, for print_num's counters.
	units Units
}

// NewPrinter is a printer for -j when json is true.
func NewPrinter(json bool) *Printer { return &Printer{json: json} }

// SetOneline is -o.
func (p *Printer) SetOneline(on bool) { p.oneline = on }

// SetPretty is -p, which only -j reads.
func (p *Printer) SetPretty(on bool) { p.layout.Pretty = on }

// SetUnits is -h and -iec, which only the text reads.
func (p *Printer) SetUnits(u Units) { p.units = u }

// JSON is is_json_context.
func (p *Printer) JSON() bool { return p.json }

// Bytes is everything printed so far.
func (p *Printer) Bytes() []byte { return p.b }

// NewObj is new_json_obj: under -j the outer array.
func (p *Printer) NewObj() {
	if p.json {
		p.b = p.layout.StartArray(p.b)
	}
}

// DeleteObj is delete_json_obj: the outer array's end and jsonw_destroy's
// newline.
func (p *Printer) DeleteObj() {
	if p.json {
		p.b = p.layout.EndArray(p.b)
		p.b = append(p.b, '\n')
	}
}

// NL is print_nl: _SL_ in text, nothing in JSON.
func (p *Printer) NL() {
	if !p.json {
		p.b = append(p.b, p.sl("\n")...)
	}
}

// sl is text whose every newline is _SL_.
func (p *Printer) sl(text string) string {
	if p.oneline {
		return OnelineAll(text)
	}
	return text
}

// OpenObject is open_json_object: a member named name, or an array
// element for "".
func (p *Printer) OpenObject(name string) {
	if p.json {
		p.name(name)
		p.b = p.layout.StartObject(p.b)
	}
}

// CloseObject is close_json_object.
func (p *Printer) CloseObject() {
	if p.json {
		p.b = p.layout.EndObject(p.b)
	}
}

// OpenArray is open_json_array(PRINT_JSON, name).
func (p *Printer) OpenArray(name string) {
	if p.json {
		p.name(name)
		p.b = p.layout.StartArray(p.b)
	}
}

// CloseArray is close_json_array(PRINT_JSON, …).
func (p *Printer) CloseArray() {
	if p.json {
		p.b = p.layout.EndArray(p.b)
	}
}

// FPf is print_string(PRINT_FP, NULL, format, …): text only.
func (p *Printer) FPf(format string, a ...any) {
	if !p.json {
		p.b = fmt.Appendf(p.b, format, a...)
	}
}

// Raw is a bare printf or fputc to stdout: written as it is in both
// modes, so under -j it lands between the document's tokens, as ip's own
// does (ip/tunnel.c's stats block and per-tunnel newline).
func (p *Printer) Raw(s string) {
	p.b = append(p.b, s...)
}

// U64 is print_u64 and its unsigned siblings.
func (p *Printer) U64(kind PrintKind, key, format string, v uint64) {
	p.value(kind, key, format, strconv.FormatUint(v, 10), v)
}

// Int is print_int.
func (p *Printer) Int(kind PrintKind, key, format string, v int64) {
	p.value(kind, key, format, strconv.FormatInt(v, 10), v)
}

// String is print_string, a JSON string; an array element when key is "".
func (p *Printer) String(kind PrintKind, key, format, v string) {
	p.value(kind, key, format, string(jsonw.Append(nil, v)), v)
}

// OnOff is print_on_off: a JSON boolean, "on" or "off" in text.
func (p *Printer) OnOff(kind PrintKind, key, format string, v bool) {
	p.value(kind, key, format, strconv.FormatBool(v), onOff(v))
}

// Bool is print_bool: a JSON boolean, and in text the format with "true" or
// "false". ip's formats for it mostly have no verb (`"key "`), and printf
// ignores the unused argument, so such a format is written as it is.
func (p *Printer) Bool(kind PrintKind, key, format string, v bool) {
	if !p.json && !strings.Contains(format, "%") {
		if kind != PrintJSON {
			p.b = append(p.b, format...)
		}
		return
	}
	p.value(kind, key, format, strconv.FormatBool(v), strconv.FormatBool(v))
}

// Null is print_null(kind, key, text, NULL): JSON's null, or the text as
// it is.
func (p *Printer) Null(kind PrintKind, key, text string) {
	p.value(kind, key, "%s", "null", text)
}

// value writes one print_* call: the JSON member, or the text through format.
func (p *Printer) value(kind PrintKind, key, format, js string, text any) {
	if p.json {
		if kind == PrintFP {
			return
		}
		p.name(key)
		p.b = p.layout.Value(p.b, js)
		return
	}
	if kind != PrintJSON && format != "" {
		p.b = fmt.Appendf(p.b, format, text)
	}
}

// name is jsonw_name for a member, and nothing for an array's element.
func (p *Printer) name(key string) {
	if key != "" {
		p.b = p.layout.Name(p.b, key)
	}
}
