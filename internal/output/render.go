// Success rendering: JSON / pretty / ndjson / table / csv, with optional --jq.
//
// License: AGPL-3.0
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/itchyny/gojq"
)

// Success writes a success envelope to w.
//
// For list-shaped data under table/csv/ndjson the envelope is dropped and the
// records themselves are rendered, so the result stays pipeable. Under json
// and pretty the full {ok,data,meta} envelope is always emitted.
func Success(w io.Writer, format Format, data interface{}, meta *Meta, jq string) error {
	if jq != "" {
		// gojq only operates on JSON generic types; round-trip typed Go
		// values (structs, url.Values, ...) so projection works uniformly.
		generic, err := toGeneric(data)
		if err != nil {
			return err
		}
		var err2 error
		data, err2 = applyJQ(generic, jq)
		if err2 != nil {
			return err2
		}
		// The projection, not the pre-projection input, is what the caller
		// receives; reflect its size when it is a list.
		if meta != nil {
			if rows, ok := data.([]interface{}); ok {
				meta.Count = len(rows)
			}
		}
	}

	switch format {
	case FormatNDJSON, FormatTable, FormatCSV:
		if rows, ok := ExtractList(data); ok {
			return renderRows(w, format, rows)
		}
	case FormatPretty:
		return encodeJSON(w, Envelope{OK: true, Data: data, Meta: meta}, "  ")
	}
	return encodeJSON(w, Envelope{OK: true, Data: data, Meta: meta}, "")
}

// encodeJSON marshals v as one JSON document followed by a newline.
func encodeJSON(w io.Writer, v interface{}, indent string) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if indent != "" {
		enc.SetIndent("", indent)
	}
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return errs.NewInternal(fmt.Sprintf("encode output: %v", err))
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// toGeneric converts any JSON-serialisable value into generic interface{}
// trees (map[string]interface{} / []interface{} / scalars).
func toGeneric(v interface{}) (interface{}, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, errs.NewInternal(fmt.Sprintf("convert for jq: %v", err))
	}
	var out interface{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, errs.NewInternal(fmt.Sprintf("convert for jq: %v", err))
	}
	return out, nil
}

// applyJQ runs a gojq program over data. gojq is a generator: a program such
// as `.[] | select(...)` can yield many values, so every result is collected
// into a slice. A program that yields exactly one value returns that value
// unchanged so `.uid` still gives a scalar.
func applyJQ(data interface{}, program string) (interface{}, error) {
	q, err := gojq.Parse(program)
	if err != nil {
		return nil, errs.NewValidation(errs.SubtypeInvalidArgument, "jq", fmt.Sprintf("invalid jq: %v", err))
	}
	var results []interface{}
	iter := q.Run(data)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if e, isErr := v.(error); isErr {
			return nil, errs.NewAPI(errs.SubtypeDecodingFailed, fmt.Sprintf("jq: %v", e))
		}
		results = append(results, v)
	}
	if len(results) == 0 {
		return nil, errs.NewInternal("jq produced no output")
	}
	if len(results) == 1 {
		return results[0], nil
	}
	return results, nil
}

// renderRows dispatches list-shaped data to ndjson, csv or table rendering.
func renderRows(w io.Writer, format Format, rows []interface{}) error {
	switch format {
	case FormatNDJSON:
		return renderNDJSON(w, rows)
	case FormatCSV, FormatTable:
		return renderDelimited(w, format, rows)
	}
	return errs.NewInternal("unreachable renderRows format")
}

// renderNDJSON emits one compact JSON object per line.
func renderNDJSON(w io.Writer, rows []interface{}) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, r := range rows {
		if err := enc.Encode(r); err != nil {
			return errs.NewInternal(fmt.Sprintf("encode ndjson: %v", err))
		}
	}
	return nil
}

// renderDelimited renders a list of flat objects as CSV or aligned text.
func renderDelimited(w io.Writer, format Format, rows []interface{}) error {
	if len(rows) == 0 {
		_, err := io.WriteString(w, "No data\n")
		return err
	}
	objects := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		m, ok := r.(map[string]interface{})
		if !ok {
			return errs.NewValidation(errs.SubtypeUnsupportedFormat, "format", "table/csv require a list of objects")
		}
		objects = append(objects, m)
	}
	cols := columnOrder(objects)

	if format == FormatCSV {
		var b strings.Builder
		b.WriteString(strings.Join(quoteAll(cols), ",") + "\n")
		for _, m := range objects {
			cells := make([]string, len(cols))
			for i, c := range cols {
				cells[i] = csvQuote(cellString(m[c]))
			}
			b.WriteString(strings.Join(cells, ",") + "\n")
		}
		_, err := io.WriteString(w, b.String())
		return err
	}

	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = len([]rune(c))
	}
	lines := make([][]string, 0, len(objects))
	for _, m := range objects {
		line := make([]string, len(cols))
		for i, c := range cols {
			line[i] = cellString(m[c])
			if n := len([]rune(line[i])); n > widths[i] {
				widths[i] = n
			}
		}
		lines = append(lines, line)
	}
	var b strings.Builder
	for i, c := range cols {
		b.WriteString(pad(c, widths[i]) + "  ")
	}
	b.WriteString("\n")
	for _, line := range lines {
		for i, cell := range line {
			b.WriteString(pad(cell, widths[i]) + "  ")
		}
		b.WriteString("\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// ExtractList returns the record slice when data is a JSON array, a
// StablePageResult (content + totalElements), or a single-key list wrapper.
func ExtractList(data interface{}) ([]interface{}, bool) {
	switch d := data.(type) {
	case []interface{}:
		return d, true
	case map[string]interface{}:
		if c, ok := d["content"].([]interface{}); ok {
			if _, has := d["totalElements"]; has {
				return c, true
			}
		}
		for _, k := range []string{"items", "list", "records"} {
			if l, ok := d[k].([]interface{}); ok && len(d) == 1 {
				return l, true
			}
		}
	}
	return nil, false
}

// columnOrder returns the header columns in a deterministic order: keys of
// the first object sorted alphabetically, followed by any keys that only
// appear in later objects (also sorted). Map iteration is random in Go, so
// sorting is what keeps table/csv output stable across runs.
func columnOrder(objects []map[string]interface{}) []string {
	seen := map[string]bool{}
	var cols []string
	addSorted := func(m map[string]interface{}) {
		var fresh []string
		for k := range m {
			if !seen[k] {
				seen[k] = true
				fresh = append(fresh, k)
			}
		}
		sort.Strings(fresh)
		cols = append(cols, fresh...)
	}
	if len(objects) > 0 {
		addSorted(objects[0])
	}
	for _, m := range objects[1:] {
		addSorted(m)
	}
	if len(cols) == 0 {
		return []string{"value"}
	}
	return cols
}

// cellString renders a scalar, JSON-encodes nested values, and keeps null empty.
func cellString(v interface{}) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(b)
	}
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = csvQuote(s)
	}
	return out
}

func csvQuote(s string) string {
	if strings.ContainsAny(s, ",\"\n\r") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func pad(s string, width int) string {
	if n := len([]rune(s)); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}
