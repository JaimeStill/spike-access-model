package output

import (
	"bytes"
	"encoding/json"
	"io"
)

// JSON writes body to w, indented and ending in a newline, with every member
// as the service sent it.
func JSON(w io.Writer, body json.RawMessage) error {
	var out bytes.Buffer
	if err := json.Indent(&out, bytes.TrimSpace(body), "", "  "); err != nil {
		return err
	}
	out.WriteByte('\n')
	_, err := out.WriteTo(w)
	return err
}

// Event writes one event to w on one line: its cursor, a space, and its
// data, a JSON document, compacted.
func Event(w io.Writer, cursor string, data []byte) error {
	var out bytes.Buffer
	out.WriteString(cursor)
	out.WriteByte(' ')
	if err := json.Compact(&out, data); err != nil {
		return err
	}
	out.WriteByte('\n')
	_, err := out.WriteTo(w)
	return err
}
