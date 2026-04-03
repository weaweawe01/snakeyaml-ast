// Package snakeyaml provides a YAML parser that produces an Abstract Syntax Tree (AST)
// 100% compatible with Java SnakeYAML's token and AST output.
//
// Usage:
//
//	// Parse a single YAML document into an AST node tree.
//	root, err := snakeyaml.Parse("name: Alice\nage: 30")
//
//	// Parse multiple YAML documents.
//	nodes, err := snakeyaml.ParseAll("---\na: 1\n---\nb: 2")
//
//	// Walk the AST.
//	snakeyaml.Walk(root, func(path string, n *snakeyaml.Node) {
//	    fmt.Printf("%s => %s tag=%s\n", path, n.Kind, n.Tag)
//	})
package snakeyaml

import (
	"strconv"

	"github.com/weaweawe01/snakeyaml-ast/internal/composer"
	"github.com/weaweawe01/snakeyaml-ast/internal/event"
	"github.com/weaweawe01/snakeyaml-ast/internal/node"
	"github.com/weaweawe01/snakeyaml-ast/internal/parser"
	"github.com/weaweawe01/snakeyaml-ast/internal/reader"
	"github.com/weaweawe01/snakeyaml-ast/internal/resolver"
	"github.com/weaweawe01/snakeyaml-ast/internal/scanner"
	"github.com/weaweawe01/snakeyaml-ast/internal/token"
)

// NodeKind identifies the type of a YAML AST node.
type NodeKind int

const (
	ScalarNode   NodeKind = iota // A scalar value (string, number, bool, etc.)
	SequenceNode                 // A YAML sequence (list)
	MappingNode                  // A YAML mapping (dictionary)
)

// String returns the name of the node kind.
func (k NodeKind) String() string {
	switch k {
	case ScalarNode:
		return "scalar"
	case SequenceNode:
		return "sequence"
	case MappingNode:
		return "mapping"
	}
	return "unknown"
}

// ScalarStyle describes how a scalar value was quoted in the source.
type ScalarStyle int

const (
	PlainStyle        ScalarStyle = iota // Unquoted
	SingleQuotedStyle                    // 'single quoted'
	DoubleQuotedStyle                    // "double quoted"
	LiteralStyle                         // | literal block
	FoldedStyle                          // > folded block
)

// FlowStyle describes whether a collection used flow or block style.
type FlowStyle int

const (
	FlowAuto  FlowStyle = iota // Auto (block)
	FlowBlock                  // Block style
	FlowFlow                   // Flow style (inline)
)

// Mark represents a position in the YAML source.
type Mark struct {
	Line   int // 0-indexed line number
	Column int // 0-indexed column number
	Index  int // Absolute character offset
}

// Node represents a node in the YAML Abstract Syntax Tree.
type Node struct {
	Kind      NodeKind
	Tag       string
	Value     string      // Non-empty for ScalarNode
	Anchor    string      // Anchor name, if present (e.g. &anchor)
	Style     ScalarStyle // For ScalarNode only
	FlowStyle FlowStyle   // For SequenceNode and MappingNode
	StartPos  Mark
	EndPos    Mark

	// Children contains the child nodes for SequenceNode.
	Children []*Node

	// Mappings contains key-value pairs for MappingNode.
	Mappings []KeyValue
}

// KeyValue is a key-value pair in a YAML mapping.
type KeyValue struct {
	Key   *Node
	Value *Node
}

// Tag constants matching YAML 1.1 types.
const (
	TagPrefix    = "tag:yaml.org,2002:"
	TagStr       = TagPrefix + "str"
	TagInt       = TagPrefix + "int"
	TagFloat     = TagPrefix + "float"
	TagBool      = TagPrefix + "bool"
	TagNull      = TagPrefix + "null"
	TagSeq       = TagPrefix + "seq"
	TagMap       = TagPrefix + "map"
	TagSet       = TagPrefix + "set"
	TagMerge     = TagPrefix + "merge"
	TagTimestamp = TagPrefix + "timestamp"
	TagBinary    = TagPrefix + "binary"
	TagOmap      = TagPrefix + "omap"
	TagPairs     = TagPrefix + "pairs"
	TagYAML      = TagPrefix + "yaml"
)

// Parse parses a YAML string and returns the AST root node of the first document.
// Returns an error if the YAML is invalid or contains no documents.
func Parse(yaml string) (*Node, error) {
	nodes, err := ParseAll(yaml)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return nil, &Error{Message: "no YAML documents found"}
	}
	return nodes[0], nil
}

// ParseAll parses a YAML string that may contain multiple documents (separated by ---)
// and returns a slice of AST root nodes, one per document.
func ParseAll(yaml string) (nodes []*Node, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &Error{Message: "parse error: " + stringify(r)}
		}
	}()

	r := reader.NewStreamReader(yaml)
	sc := scanner.NewScanner(r)
	p := parser.NewParser(sc)
	res := resolver.NewResolver()
	comp := composer.NewComposer(p, res)

	for comp.CheckNode() {
		n := comp.GetNode()
		nodes = append(nodes, convertNode(n))
	}
	return nodes, nil
}

// Walk traverses the AST depth-first, calling fn for each node.
// The path describes the location in the tree (e.g. "root", "root[0]", "root{0}.key").
func Walk(n *Node, fn func(path string, n *Node)) {
	walkNode(n, "root", fn)
}

func walkNode(n *Node, path string, fn func(string, *Node)) {
	fn(path, n)
	switch n.Kind {
	case SequenceNode:
		for i, child := range n.Children {
			walkNode(child, path+"["+strconv.Itoa(i)+"]", fn)
		}
	case MappingNode:
		for i, kv := range n.Mappings {
			base := path + "{" + strconv.Itoa(i) + "}"
			walkNode(kv.Key, base+".key", fn)
			walkNode(kv.Value, base+".value", fn)
		}
	}
}

// Error represents a YAML parsing error.
type Error struct {
	Message string
}

func (e *Error) Error() string {
	return e.Message
}

// --- internal conversion ---

func convertNode(n *node.Node) *Node {
	out := &Node{
		Kind:   convertNodeKind(n.NodeID),
		Tag:    n.Tag,
		Anchor: n.Anchor,
		StartPos: Mark{
			Line:   n.StartMark.Line,
			Column: n.StartMark.Column,
			Index:  n.StartMark.Index,
		},
		EndPos: Mark{
			Line:   n.EndMark.Line,
			Column: n.EndMark.Column,
			Index:  n.EndMark.Index,
		},
	}

	switch n.NodeID {
	case node.ScalarNodeID:
		out.Value = n.Value
		out.Style = convertScalarStyle(n.Style)
	case node.SequenceNodeID:
		out.FlowStyle = convertFlowStyle(n.FlowStyle)
		out.Children = make([]*Node, len(n.Values))
		for i, child := range n.Values {
			out.Children[i] = convertNode(child)
		}
	case node.MappingNodeID:
		out.FlowStyle = convertFlowStyle(n.FlowStyle)
		out.Mappings = make([]KeyValue, len(n.Tuples))
		for i, t := range n.Tuples {
			out.Mappings[i] = KeyValue{
				Key:   convertNode(t.KeyNode),
				Value: convertNode(t.ValueNode),
			}
		}
	}
	return out
}

func convertNodeKind(id node.NodeID) NodeKind {
	switch id {
	case node.ScalarNodeID:
		return ScalarNode
	case node.SequenceNodeID:
		return SequenceNode
	case node.MappingNodeID:
		return MappingNode
	}
	return ScalarNode
}

func convertScalarStyle(s token.ScalarStyle) ScalarStyle {
	switch s {
	case token.SingleQuotedStyle:
		return SingleQuotedStyle
	case token.DoubleQuotedStyle:
		return DoubleQuotedStyle
	case token.LiteralStyle:
		return LiteralStyle
	case token.FoldedStyle:
		return FoldedStyle
	}
	return PlainStyle
}

func convertFlowStyle(f event.FlowStyle) FlowStyle {
	switch f {
	case event.FlowBlock:
		return FlowBlock
	case event.FlowFlow:
		return FlowFlow
	}
	return FlowAuto
}

func stringify(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case error:
		return val.Error()
	default:
		return "unknown error"
	}
}
