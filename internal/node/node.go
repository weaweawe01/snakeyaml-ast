package node

import (
	"github.com/weaweawe01/snakeyaml-ast/internal/event"
	"github.com/weaweawe01/snakeyaml-ast/internal/reader"
	"github.com/weaweawe01/snakeyaml-ast/internal/token"
)

// NodeID identifies the type of a node.
type NodeID int

const (
	ScalarNodeID NodeID = iota
	SequenceNodeID
	MappingNodeID
	AnchorNodeID
)

// Tag constants matching Java Tag class.
const (
	TagPrefix    = "tag:yaml.org,2002:"
	TagYAML      = TagPrefix + "yaml"
	TagMerge     = TagPrefix + "merge"
	TagSet       = TagPrefix + "set"
	TagPairs     = TagPrefix + "pairs"
	TagOmap      = TagPrefix + "omap"
	TagBinary    = TagPrefix + "binary"
	TagInt       = TagPrefix + "int"
	TagFloat     = TagPrefix + "float"
	TagTimestamp = TagPrefix + "timestamp"
	TagBool      = TagPrefix + "bool"
	TagNull      = TagPrefix + "null"
	TagStr       = TagPrefix + "str"
	TagSeq       = TagPrefix + "seq"
	TagMap       = TagPrefix + "map"
)

// Node represents a YAML node in the AST.
type Node struct {
	NodeID    NodeID
	Tag       string
	StartMark reader.Mark
	EndMark   reader.Mark
	Anchor    string
	Resolved  bool

	// ScalarNode fields
	Value string
	Style token.ScalarStyle

	// CollectionNode fields
	FlowStyle event.FlowStyle

	// SequenceNode: children
	Values []*Node

	// MappingNode: key-value pairs
	Tuples []NodeTuple
}

// NodeTuple is a key-value pair in a mapping node.
type NodeTuple struct {
	KeyNode   *Node
	ValueNode *Node
}

// NewScalarNode creates a scalar node.
func NewScalarNode(tag string, resolved bool, value string, start, end reader.Mark, style token.ScalarStyle) *Node {
	return &Node{
		NodeID:    ScalarNodeID,
		Tag:       tag,
		Resolved:  resolved,
		Value:     value,
		StartMark: start,
		EndMark:   end,
		Style:     style,
	}
}

// NewSequenceNode creates a sequence node.
func NewSequenceNode(tag string, resolved bool, value []*Node, start, end reader.Mark, flowStyle event.FlowStyle) *Node {
	return &Node{
		NodeID:    SequenceNodeID,
		Tag:       tag,
		Resolved:  resolved,
		Values:    value,
		StartMark: start,
		EndMark:   end,
		FlowStyle: flowStyle,
	}
}

// NewMappingNode creates a mapping node.
func NewMappingNode(tag string, resolved bool, value []NodeTuple, start, end reader.Mark, flowStyle event.FlowStyle) *Node {
	return &Node{
		NodeID:    MappingNodeID,
		Tag:       tag,
		Resolved:  resolved,
		Tuples:    value,
		StartMark: start,
		EndMark:   end,
		FlowStyle: flowStyle,
	}
}
