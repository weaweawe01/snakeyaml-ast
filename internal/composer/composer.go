package composer

import (
	"fmt"

	"github.com/weaweawe01/snakeyaml-ast/internal/event"
	"github.com/weaweawe01/snakeyaml-ast/internal/node"
	"github.com/weaweawe01/snakeyaml-ast/internal/parser"
	"github.com/weaweawe01/snakeyaml-ast/internal/reader"
	"github.com/weaweawe01/snakeyaml-ast/internal/resolver"
)

// ComposerException represents a composition error.
type ComposerException struct {
	Context     string
	ContextMark *reader.Mark
	Problem     string
	ProblemMark reader.Mark
}

func (e *ComposerException) Error() string {
	msg := ""
	if e.Context != "" {
		msg += e.Context
		if e.ContextMark != nil {
			msg += e.ContextMark.String()
		}
		msg += "\n"
	}
	msg += e.Problem
	msg += e.ProblemMark.String()
	return msg
}

// Composer creates a node graph from parser events.
type Composer struct {
	parser         *parser.Parser
	resolver       *resolver.Resolver
	anchors        map[string]*node.Node
	recursiveNodes map[*node.Node]bool
	nestingDepth   int
	nestingLimit   int
}

// NewComposer creates a new Composer.
func NewComposer(p *parser.Parser, r *resolver.Resolver) *Composer {
	return &Composer{
		parser:         p,
		resolver:       r,
		anchors:        make(map[string]*node.Node),
		recursiveNodes: make(map[*node.Node]bool),
		nestingLimit:   50,
	}
}

// CheckNode returns true if there are more documents.
func (c *Composer) CheckNode() bool {
	if c.parser.CheckEvent(event.StreamStartID) {
		c.parser.GetEvent()
	}
	return !c.parser.CheckEvent(event.StreamEndID)
}

// GetNode reads and composes the next document.
func (c *Composer) GetNode() *node.Node {
	if c.parser.CheckEvent(event.StreamEndID) {
		return nil
	}
	// Drop DOCUMENT-START event
	c.parser.GetEvent()
	// Compose the root node
	n := c.composeNode(nil)
	// Drop DOCUMENT-END event
	c.parser.GetEvent()
	c.anchors = make(map[string]*node.Node)
	c.recursiveNodes = make(map[*node.Node]bool)
	return n
}

// GetSingleNode reads a single document.
func (c *Composer) GetSingleNode() *node.Node {
	// Drop STREAM-START event
	c.parser.GetEvent()
	var doc *node.Node
	if !c.parser.CheckEvent(event.StreamEndID) {
		doc = c.GetNode()
	}
	if !c.parser.CheckEvent(event.StreamEndID) {
		e := c.parser.GetEvent()
		var cm *reader.Mark
		if doc != nil {
			sm := doc.StartMark
			cm = &sm
		}
		panic(&ComposerException{
			Context:     "expected a single document in the stream",
			ContextMark: cm,
			Problem:     "but found another document",
			ProblemMark: e.StartMark,
		})
	}
	// Drop STREAM-END event
	c.parser.GetEvent()
	return doc
}

func (c *Composer) composeNode(parent *node.Node) *node.Node {
	if parent != nil {
		c.recursiveNodes[parent] = true
	}
	var n *node.Node
	if c.parser.CheckEvent(event.AliasID) {
		e := c.parser.GetEvent()
		anchor := e.Anchor
		existing, ok := c.anchors[anchor]
		if !ok {
			panic(&ComposerException{
				Problem:     fmt.Sprintf("found undefined alias %s", anchor),
				ProblemMark: e.StartMark,
			})
		}
		n = existing
	} else {
		e := c.parser.PeekEvent()
		anchor := e.Anchor
		c.increaseNestingDepth()
		if c.parser.CheckEvent(event.ScalarID) {
			n = c.composeScalarNode(anchor)
		} else if c.parser.CheckEvent(event.SequenceStartID) {
			n = c.composeSequenceNode(anchor)
		} else {
			n = c.composeMappingNode(anchor)
		}
		c.decreaseNestingDepth()
	}
	delete(c.recursiveNodes, parent)
	return n
}

func (c *Composer) composeScalarNode(anchor string) *node.Node {
	e := c.parser.GetEvent()
	tag := e.Tag
	resolved := false
	if tag == "" || tag == "!" {
		tag = c.resolver.Resolve(node.ScalarNodeID, e.Value, e.Implicit.Plain)
		resolved = true
	}
	n := node.NewScalarNode(tag, resolved, e.Value, e.StartMark, e.EndMark, e.Style)
	if anchor != "" {
		n.Anchor = anchor
		c.anchors[anchor] = n
	}
	return n
}

func (c *Composer) composeSequenceNode(anchor string) *node.Node {
	startEvent := c.parser.GetEvent()
	tag := startEvent.Tag
	resolved := false
	if tag == "" || tag == "!" {
		tag = c.resolver.Resolve(node.SequenceNodeID, "", startEvent.CollectionImplicit)
		resolved = true
	}
	children := make([]*node.Node, 0)
	n := node.NewSequenceNode(tag, resolved, children, startEvent.StartMark, startEvent.EndMark, startEvent.FlowStyle)
	if anchor != "" {
		n.Anchor = anchor
		c.anchors[anchor] = n
	}
	for !c.parser.CheckEvent(event.SequenceEndID) {
		n.Values = append(n.Values, c.composeNode(n))
	}
	endEvent := c.parser.GetEvent()
	n.EndMark = endEvent.EndMark
	return n
}

func (c *Composer) composeMappingNode(anchor string) *node.Node {
	startEvent := c.parser.GetEvent()
	tag := startEvent.Tag
	resolved := false
	if tag == "" || tag == "!" {
		tag = c.resolver.Resolve(node.MappingNodeID, "", startEvent.CollectionImplicit)
		resolved = true
	}
	children := make([]node.NodeTuple, 0)
	n := node.NewMappingNode(tag, resolved, children, startEvent.StartMark, startEvent.EndMark, startEvent.FlowStyle)
	if anchor != "" {
		n.Anchor = anchor
		c.anchors[anchor] = n
	}
	for !c.parser.CheckEvent(event.MappingEndID) {
		keyNode := c.composeNode(n)
		valueNode := c.composeNode(n)
		n.Tuples = append(n.Tuples, node.NodeTuple{KeyNode: keyNode, ValueNode: valueNode})
	}
	endEvent := c.parser.GetEvent()
	n.EndMark = endEvent.EndMark
	return n
}

func (c *Composer) increaseNestingDepth() {
	c.nestingDepth++
	if c.nestingDepth > c.nestingLimit {
		panic(fmt.Sprintf("Nesting Depth exceeded max %d", c.nestingLimit))
	}
}

func (c *Composer) decreaseNestingDepth() {
	if c.nestingDepth > 0 {
		c.nestingDepth--
	}
}
