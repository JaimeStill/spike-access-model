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
