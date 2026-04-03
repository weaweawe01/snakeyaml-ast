package event

import (
	"github.com/weaweawe01/snakeyaml-ast/internal/reader"
	"github.com/weaweawe01/snakeyaml-ast/internal/token"
)

// ID identifies the type of an event.
type ID int

const (
	AliasID ID = iota
	CommentID
	DocumentEndID
	DocumentStartID
	MappingEndID
	MappingStartID
	ScalarID
	SequenceEndID
	SequenceStartID
	StreamEndID
	StreamStartID
)

// FlowStyle matches Java DumperOptions.FlowStyle.
type FlowStyle int

const (
	FlowAuto FlowStyle = iota
	FlowBlock
	FlowFlow
)

// ImplicitTuple matches Java ImplicitTuple.
type ImplicitTuple struct {
	Plain    bool
	NonPlain bool
}

func (it ImplicitTuple) BothFalse() bool {
	return !it.Plain && !it.NonPlain
}

// Event represents a YAML parsing event.
type Event struct {
	ID        ID
	StartMark reader.Mark
	EndMark   reader.Mark
	// For NodeEvents (Alias, Scalar, CollectionStart)
	Anchor string
	// For Scalar and CollectionStart
	Tag string
	// ScalarEvent
	Value    string
	Implicit ImplicitTuple
	Style    token.ScalarStyle
	// CollectionStart
	CollectionImplicit bool
	FlowStyle          FlowStyle
	// DocumentStart/End
	Explicit bool
	Version  *[2]int // major, minor
	Tags     map[string]string
	// Comment
	CommentType token.CommentType
}

// --- Constructors ---

func StreamStart(start, end reader.Mark) *Event {
	return &Event{ID: StreamStartID, StartMark: start, EndMark: end}
}

func StreamEnd(start, end reader.Mark) *Event {
	return &Event{ID: StreamEndID, StartMark: start, EndMark: end}
}

func DocumentStart(start, end reader.Mark, explicit bool, version *[2]int, tags map[string]string) *Event {
	return &Event{
		ID: DocumentStartID, StartMark: start, EndMark: end,
		Explicit: explicit, Version: version, Tags: tags,
	}
}

func DocumentEnd(start, end reader.Mark, explicit bool) *Event {
	return &Event{ID: DocumentEndID, StartMark: start, EndMark: end, Explicit: explicit}
}

func Alias(anchor string, start, end reader.Mark) *Event {
	return &Event{ID: AliasID, StartMark: start, EndMark: end, Anchor: anchor}
}

func Scalar(anchor, tag string, implicit ImplicitTuple, value string, start, end reader.Mark, style token.ScalarStyle) *Event {
	return &Event{
		ID: ScalarID, StartMark: start, EndMark: end,
		Anchor: anchor, Tag: tag, Implicit: implicit,
		Value: value, Style: style,
	}
}

func SequenceStart(anchor, tag string, implicit bool, start, end reader.Mark, flowStyle FlowStyle) *Event {
	return &Event{
		ID: SequenceStartID, StartMark: start, EndMark: end,
		Anchor: anchor, Tag: tag, CollectionImplicit: implicit, FlowStyle: flowStyle,
	}
}

func SequenceEnd(start, end reader.Mark) *Event {
	return &Event{ID: SequenceEndID, StartMark: start, EndMark: end}
}

func MappingStart(anchor, tag string, implicit bool, start, end reader.Mark, flowStyle FlowStyle) *Event {
	return &Event{
		ID: MappingStartID, StartMark: start, EndMark: end,
		Anchor: anchor, Tag: tag, CollectionImplicit: implicit, FlowStyle: flowStyle,
	}
}

func MappingEnd(start, end reader.Mark) *Event {
	return &Event{ID: MappingEndID, StartMark: start, EndMark: end}
}

func Comment(ct token.CommentType, value string, start, end reader.Mark) *Event {
	return &Event{ID: CommentID, StartMark: start, EndMark: end, CommentType: ct, Value: value}
}
