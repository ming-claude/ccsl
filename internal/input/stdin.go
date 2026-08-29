package input

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	gojson "github.com/goccy/go-json"
)

const maxStdinSize = 256 * 1024

// ReadFrom reads and parses stdin JSON from the given reader.
// Returns the parsed data and the raw bytes for debug logging.
//
// The reader is always drained to EOF: Claude Code writes the payload and then
// closes the pipe, and a reader that stops early would hand it an EPIPE, which
// it reports as a failed run and renders as a blank status line.
func ReadFrom(r io.Reader) (*StdinData, []byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxStdinSize))
	if err != nil {
		return nil, nil, fmt.Errorf("reading stdin: %w", err)
	}
	if len(data) == 0 {
		return nil, nil, fmt.Errorf("empty stdin")
	}
	var stdin StdinData
	if err := gojson.Unmarshal(data, &stdin); err != nil {
		return nil, nil, fmt.Errorf("parsing stdin JSON: %w", err)
	}
	sanitizeStrings(reflect.ValueOf(&stdin))
	return &stdin, data, nil
}

// ReadStdin reads from os.Stdin when piped. Returns nil, nil, nil for TTY.
func ReadStdin() (*StdinData, []byte, error) {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return nil, nil, err
	}
	if (stat.Mode() & os.ModeCharDevice) != 0 {
		return nil, nil, nil
	}
	return ReadFrom(os.Stdin)
}

// sanitizeStrings strips control characters from every string reachable from v.
//
// Payload strings are not trustworthy: a model display name, a branch name or
// an origin remote can carry an ESC or a newline, and both reach the terminal
// verbatim. A newline splits one status row into two mid-background-block, and
// an ESC desynchronises the width budget. Stripping at the parse boundary means
// no downstream segment has to remember to do it.
//
// This walks by reflection rather than field by field so that fields added to
// the payload later are covered without anyone remembering to extend a list.
func sanitizeStrings(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			sanitizeStrings(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			sanitizeStrings(v.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			sanitizeStrings(v.Index(i))
		}
	case reflect.String:
		if v.CanSet() {
			if clean := StripControl(v.String()); clean != v.String() {
				v.SetString(clean)
			}
		}
	}
}

// StripControl removes C0 control characters and DEL from s. Tab is removed
// along with the rest: it would be re-expanded by the terminal at a width the
// layout cannot predict.
func StripControl(s string) string {
	if !strings.ContainsFunc(s, isControl) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isControl(r) {
			return -1
		}
		return r
	}, s)
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }
