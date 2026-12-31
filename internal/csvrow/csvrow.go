// Package csvrow splits a CSV file into its rows.
package csvrow

import (
	"bytes"
	"strings"
)

// Row is one row of a CSV file.
type Row struct {
	Line       int      // line of the file the row starts on, counting from 1
	Fields     []string // the values of its columns; nil when BadQuoting is true
	BadQuoting bool     // the row's quoting is broken
}

// Reader goes through the rows of a file.
type Reader struct {
	data []byte
	pos  int
	line int // the line number of data[pos], counting from 1
}

// NewReader returns a Reader at the start of data.
func NewReader(data []byte) *Reader {
	return &Reader{data: data, line: 1}
}

// Next returns the next row that is not blank. ok is false, and stays false,
// once there are no more rows.
func (r *Reader) Next() (Row, bool) {
	for r.pos < len(r.data) {
		start, startLine := r.pos, r.line
		lineEnd := r.physicalLineEnd(start)
		if isBlank(r.data[start:lineEnd], lineEnd < len(r.data)) {
			r.pos, r.line = lineEnd+1, startLine+1
			continue
		}
		fields, ok, end := r.parseLine()
		if !ok {
			// Only the line the row starts on is lost; reading resumes on
			// the very next line, however far the open quote seemed to run.
			r.pos, r.line = lineEnd+1, startLine+1
			return Row{Line: startLine, BadQuoting: true}, true
		}
		r.skipLine(end)
		return Row{Line: startLine, Fields: fields}, true
	}
	return Row{}, false
}

// parseLine parses the logical line that starts at r.pos. It returns the
// values of its columns, whether the quoting is sound, and the index of the
// line ending (len(data) at the end of the file). It does not move r.
func (r *Reader) parseLine() (fields []string, ok bool, end int) {
	i := r.pos
	for {
		value, next, fieldOK := parseField(r.data, i)
		if !fieldOK {
			return nil, false, 0
		}
		fields = append(fields, value)
		if next >= len(r.data) || r.data[next] != ',' {
			return fields, true, next
		}
		i = next + 1
	}
}

// skipLine moves r past the line that parseLine ended at, counting the line
// breaks inside a quoted value as lines of their own.
func (r *Reader) skipLine(end int) {
	next := end
	if end < len(r.data) {
		if r.data[end] == '\n' {
			next = end + 1
		} else { // a '\r' of a CRLF ending; parseField only returns it then
			next = end + 2
		}
	}
	r.line += bytes.Count(r.data[r.pos:next], []byte{'\n'})
	r.pos = next
}

// physicalLineEnd returns the index of the line break that ends the physical
// line starting at start, or len(data) if the line runs to the end.
func (r *Reader) physicalLineEnd(start int) int {
	if i := bytes.IndexByte(r.data[start:], '\n'); i >= 0 {
		return start + i
	}
	return len(r.data)
}

// parseField reads the value that starts at i. A value may be quoted; spaces
// outside the quotes are ignored, spaces inside them belong to the value.
// It returns the value and the index where the field ends: at the ',' that
// separates it from the next column, at the line break that ends the row, or
// at the end of the data. ok is false when the quoting is broken.
func parseField(data []byte, i int) (value string, end int, ok bool) {
	for i < len(data) && data[i] == ' ' {
		i++
	}
	if i < len(data) && data[i] == '"' {
		var sb strings.Builder
		i++ // the opening quote
		closed := false
		for i < len(data) {
			if data[i] == '"' {
				if i+1 < len(data) && data[i+1] == '"' {
					sb.WriteByte('"') // a quote written as ""
					i += 2
					continue
				}
				closed = true
				i++
				break
			}
			sb.WriteByte(data[i])
			i++
		}
		if !closed {
			return "", 0, false
		}
		value = sb.String()
		for i < len(data) && data[i] == ' ' {
			i++
		}
		// After the closing quote only spaces may come, then the comma or
		// the end of the line.
		if i < len(data) && data[i] != ',' && data[i] != '\n' && !(data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n') {
			return "", 0, false
		}
		return value, i, true
	}
	// An unquoted value runs to the comma or the end of the line; a quote
	// anywhere in it is broken quoting.
	start := i
	for i < len(data) && data[i] != ',' && data[i] != '\n' {
		if data[i] == '"' {
			return "", 0, false
		}
		i++
	}
	raw := string(data[start:i])
	if i < len(data) && i > start && data[i] == '\n' && raw[len(raw)-1] == '\r' {
		raw = raw[:len(raw)-1] // the '\r' of a CRLF ending
	}
	return strings.Trim(raw, " "), i, true
}

// isBlank reports whether a physical line holds nothing but spaces, after
// excluding the one '\r' that immediately precedes its '\n'.
func isBlank(line []byte, hasLF bool) bool {
	if hasLF && len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	return strings.Trim(string(line), " ") == ""
}
