package token

import "github.com/weaweawe01/snakeyaml-ast/internal/reader"

// ID represents the token type.
type ID int

const (
	StreamStartID ID = iota
	StreamEndID
	DirectiveID
	DocumentStartID
	DocumentEndID
	BlockSequenceStartID
	BlockMappingStartID
	BlockEndID
	BlockEntryID
	FlowSequenceStartID
	FlowSequenceEndID
	FlowMappingStartID
	FlowMappingEndID
	FlowEntryID
	KeyID
	ValueID
	ScalarID
	AnchorID
	AliasID
	TagID
	CommentID
)

var idNames = map[ID]string{
	StreamStartID:        "StreamStart",
	StreamEndID:          "StreamEnd",
	DirectiveID:          "Directive",
	DocumentStartID:      "DocumentStart",
	DocumentEndID:        "DocumentEnd",
	BlockSequenceStartID: "BlockSequenceStart",
	BlockMappingStartID:  "BlockMappingStart",
	BlockEndID:           "BlockEnd",
	BlockEntryID:         "BlockEntry",
	FlowSequenceStartID:  "FlowSequenceStart",
	FlowSequenceEndID:    "FlowSequenceEnd",
	FlowMappingStartID:   "FlowMappingStart",
	FlowMappingEndID:     "FlowMappingEnd",
	FlowEntryID:          "FlowEntry",
	KeyID:                "Key",
	ValueID:              "Value",
	ScalarID:             "Scalar",
	AnchorID:             "Anchor",
	AliasID:              "Alias",
	TagID:                "Tag",
	CommentID:            "Comment",
}

func (id ID) String() string {
	if s, ok := idNames[id]; ok {
		return s
	}
	return "Unknown"
}

// ScalarStyle represents how a scalar was written.
type ScalarStyle byte

const (
	PlainStyle        ScalarStyle = 0
	SingleQuotedStyle ScalarStyle = '\''
	DoubleQuotedStyle ScalarStyle = '"'
	LiteralStyle      ScalarStyle = '|'
	FoldedStyle       ScalarStyle = '>'
)

func (s ScalarStyle) String() string {
	switch s {
	case PlainStyle:
		return ""
	case SingleQuotedStyle:
		return "'"
	case DoubleQuotedStyle:
		return "\""
	case LiteralStyle:
		return "|"
	case FoldedStyle:
		return ">"
	}
	return "?"
}

// CreateScalarStyle maps a char to its scalar style.
func CreateScalarStyle(c byte) ScalarStyle {
	switch c {
	case '\'':
		return SingleQuotedStyle
	case '"':
		return DoubleQuotedStyle
	case '|':
		return LiteralStyle
	case '>':
		return FoldedStyle
	default:
		return PlainStyle
	}
}

// CommentType represents the kind of comment.
type CommentType int

const (
	BlockComment CommentType = iota
	InLineComment
	BlankLineComment
)

// TagTuple holds a tag handle and suffix.
type TagTuple struct {
	Handle string
	Suffix string
}

// Token is the base structure for all tokens.
type Token struct {
	ID        ID
	StartMark reader.Mark
	EndMark   reader.Mark
	// Scalar fields
	Value string
	Plain bool
	Style ScalarStyle
	// Directive fields
	DirectiveName  string
	DirectiveValue interface{} // []int for YAML, []string for TAG
	// Tag fields
	Tag TagTuple
	// Comment fields
	CommentType CommentType
}

// GetTokenId returns the token's type ID.
func (t *Token) GetTokenId() ID {
	return t.ID
}

// Helper constructors

func StreamStart(start, end reader.Mark) *Token {
	return &Token{ID: StreamStartID, StartMark: start, EndMark: end}
}

func StreamEnd(start, end reader.Mark) *Token {
	return &Token{ID: StreamEndID, StartMark: start, EndMark: end}
}

func DocumentStart(start, end reader.Mark) *Token {
	return &Token{ID: DocumentStartID, StartMark: start, EndMark: end}
}

func DocumentEnd(start, end reader.Mark) *Token {
	return &Token{ID: DocumentEndID, StartMark: start, EndMark: end}
}

func BlockSequenceStart(start, end reader.Mark) *Token {
	return &Token{ID: BlockSequenceStartID, StartMark: start, EndMark: end}
}

func BlockMappingStart(start, end reader.Mark) *Token {
	return &Token{ID: BlockMappingStartID, StartMark: start, EndMark: end}
}

func BlockEnd(start, end reader.Mark) *Token {
	return &Token{ID: BlockEndID, StartMark: start, EndMark: end}
}

func BlockEntry(start, end reader.Mark) *Token {
	return &Token{ID: BlockEntryID, StartMark: start, EndMark: end}
}

func FlowSequenceStart(start, end reader.Mark) *Token {
	return &Token{ID: FlowSequenceStartID, StartMark: start, EndMark: end}
}

func FlowSequenceEnd(start, end reader.Mark) *Token {
	return &Token{ID: FlowSequenceEndID, StartMark: start, EndMark: end}
}

func FlowMappingStart(start, end reader.Mark) *Token {
	return &Token{ID: FlowMappingStartID, StartMark: start, EndMark: end}
}

func FlowMappingEnd(start, end reader.Mark) *Token {
	return &Token{ID: FlowMappingEndID, StartMark: start, EndMark: end}
}

func FlowEntry(start, end reader.Mark) *Token {
	return &Token{ID: FlowEntryID, StartMark: start, EndMark: end}
}

func Key(start, end reader.Mark) *Token {
	return &Token{ID: KeyID, StartMark: start, EndMark: end}
}

func Value(start, end reader.Mark) *Token {
	return &Token{ID: ValueID, StartMark: start, EndMark: end}
}

func Scalar(value string, plain bool, start, end reader.Mark, style ScalarStyle) *Token {
	return &Token{ID: ScalarID, Value: value, Plain: plain, StartMark: start, EndMark: end, Style: style}
}

func Anchor(value string, start, end reader.Mark) *Token {
	return &Token{ID: AnchorID, Value: value, StartMark: start, EndMark: end}
}

func Alias(value string, start, end reader.Mark) *Token {
	return &Token{ID: AliasID, Value: value, StartMark: start, EndMark: end}
}

func TagToken(tag TagTuple, start, end reader.Mark) *Token {
	return &Token{ID: TagID, Tag: tag, StartMark: start, EndMark: end}
}

func Directive(name string, value interface{}, start, end reader.Mark) *Token {
	return &Token{ID: DirectiveID, DirectiveName: name, DirectiveValue: value, StartMark: start, EndMark: end}
}

func Comment(ct CommentType, value string, start, end reader.Mark) *Token {
	return &Token{ID: CommentID, CommentType: ct, Value: value, StartMark: start, EndMark: end}
}
