package reader

import (
	"fmt"
	"unicode/utf8"
)

// Mark represents a position in the input stream.
// Line and Column are 0-indexed (matching Java SnakeYAML internal representation).
type Mark struct {
	Name    string
	Index   int // absolute position in code points
	Line    int // 0-indexed
	Column  int // 0-indexed
	Buffer  []rune
	Pointer int
}

// String returns a display string with 1-indexed line/column (matching Java output).
func (m Mark) String() string {
	return fmt.Sprintf(" in %s, line %d, column %d", m.Name, m.Line+1, m.Column+1)
}

// ReaderException represents an invalid character in the input.
type ReaderException struct {
	Name      string
	Position  int
	CodePoint int
	Message   string
}

func (e *ReaderException) Error() string {
	return fmt.Sprintf("unacceptable code point '%c' (0x%x) %s\n in %s, position %d",
		rune(e.CodePoint), e.CodePoint, e.Message, e.Name, e.Position)
}

// StreamReader reads code points from a string, normalizes line breaks,
// validates printability, and tracks position.
type StreamReader struct {
	name       string
	data       []rune
	dataLength int
	pointer    int
	eof        bool
	index      int // in code points
	docIndex   int // document-level position
	line       int
	column     int
}

// NewStreamReader creates a StreamReader from a string.
func NewStreamReader(input string) *StreamReader {
	runes := []rune(input)
	sr := &StreamReader{
		name:       "'string'",
		data:       runes,
		dataLength: len(runes),
		eof:        true,
	}
	// validate all code points
	for i, r := range runes {
		if !IsPrintable(r) {
			panic(&ReaderException{
				Name:      sr.name,
				Position:  i,
				CodePoint: int(r),
				Message:   "special characters are not allowed",
			})
		}
	}
	return sr
}

// IsPrintable returns true if the code point is allowed in YAML.
func IsPrintable(c rune) bool {
	return (c >= 0x20 && c <= 0x7E) || c == 0x9 || c == 0xA || c == 0xD || c == 0x85 ||
		(c >= 0xA0 && c <= 0xD7FF) || (c >= 0xE000 && c <= 0xFFFD) ||
		(c >= 0x10000 && c <= 0x10FFFF)
}

// IsPrintableString checks if all code points in s are printable.
func IsPrintableString(s string) bool {
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if !IsPrintable(r) {
			return false
		}
		s = s[size:]
	}
	return true
}

// GetMark returns the current position as a Mark.
func (sr *StreamReader) GetMark() Mark {
	return Mark{
		Name:    sr.name,
		Index:   sr.index,
		Line:    sr.line,
		Column:  sr.column,
		Buffer:  sr.data,
		Pointer: sr.pointer,
	}
}

// Peek returns the code point at the current position without advancing.
func (sr *StreamReader) Peek() rune {
	return sr.PeekN(0)
}

// PeekN returns the code point at offset from the current position.
func (sr *StreamReader) PeekN(offset int) rune {
	pos := sr.pointer + offset
	if pos < sr.dataLength {
		return sr.data[pos]
	}
	return 0 // '\0' at end
}

// Prefix returns the next `length` code points as a string.
func (sr *StreamReader) Prefix(length int) string {
	if length == 0 {
		return ""
	}
	end := sr.pointer + length
	if end > sr.dataLength {
		end = sr.dataLength
	}
	return string(sr.data[sr.pointer:end])
}

// PrefixForward returns the next `length` code points as string and advances.
// The prefix never contains newline characters, so column is simply incremented.
func (sr *StreamReader) PrefixForward(length int) string {
	prefix := sr.Prefix(length)
	sr.pointer += length
	sr.index += length
	sr.docIndex += length
	sr.column += length
	return prefix
}

// Forward advances the reader position by `length` code points.
func (sr *StreamReader) Forward(length int) {
	for i := 0; i < length; i++ {
		if sr.pointer >= sr.dataLength {
			return
		}
		c := sr.data[sr.pointer]
		sr.pointer++
		sr.index++
		sr.docIndex++

		if isLineBreak(c) || (c == '\r' && (sr.pointer >= sr.dataLength || sr.data[sr.pointer] != '\n')) {
			sr.line++
			sr.column = 0
		} else if c != 0xFEFF {
			sr.column++
		}
	}
}

// ForwardOne advances by exactly 1 character.
func (sr *StreamReader) ForwardOne() {
	sr.Forward(1)
}

func isLineBreak(c rune) bool {
	return c == '\n' || c == '\u0085' || c == '\u2028' || c == '\u2029'
}

// GetIndex returns the absolute position.
func (sr *StreamReader) GetIndex() int { return sr.index }

// GetLine returns the current 0-indexed line.
func (sr *StreamReader) GetLine() int { return sr.line }

// GetColumn returns the current 0-indexed column.
func (sr *StreamReader) GetColumn() int { return sr.column }

// GetDocumentIndex returns position within current document.
func (sr *StreamReader) GetDocumentIndex() int { return sr.docIndex }

// ResetDocumentIndex resets document-level position counter.
func (sr *StreamReader) ResetDocumentIndex() { sr.docIndex = 0 }
