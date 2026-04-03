package parser

import (
	"fmt"

	"github.com/weaweawe01/snakeyaml-ast/internal/event"
	"github.com/weaweawe01/snakeyaml-ast/internal/reader"
	"github.com/weaweawe01/snakeyaml-ast/internal/scanner"
	"github.com/weaweawe01/snakeyaml-ast/internal/token"
)

// ParserException is a parsing error.
type ParserException struct {
	Context     string
	ContextMark *reader.Mark
	Problem     string
	ProblemMark reader.Mark
}

func (e *ParserException) Error() string {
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

var defaultTags = map[string]string{
	"!":  "!",
	"!!": "tag:yaml.org,2002:",
}

// production is a state function that produces an event.
type production func() *event.Event

// versionTagsTuple holds parsed directives.
type versionTagsTuple struct {
	version *[2]int
	tags    map[string]string
}

// Parser produces events from a Scanner.
type Parser struct {
	scanner      *scanner.Scanner
	currentEvent *event.Event
	state        production
	states       []production
	marks        []reader.Mark
	directives   versionTagsTuple
}

// NewParser creates a Parser from a Scanner.
func NewParser(sc *scanner.Scanner) *Parser {
	p := &Parser{
		scanner: sc,
		directives: versionTagsTuple{
			tags: copyMap(defaultTags),
		},
		states: make([]production, 0, 100),
		marks:  make([]reader.Mark, 0, 10),
	}
	p.state = p.parseStreamStart
	return p
}

func copyMap(m map[string]string) map[string]string {
	c := make(map[string]string, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

// CheckEvent checks if the next event has any of the given IDs.
func (p *Parser) CheckEvent(ids ...event.ID) bool {
	p.PeekEvent()
	if p.currentEvent == nil {
		return false
	}
	if len(ids) == 0 {
		return true
	}
	for _, id := range ids {
		if p.currentEvent.ID == id {
			return true
		}
	}
	return false
}

// PeekEvent returns the next event without consuming it.
func (p *Parser) PeekEvent() *event.Event {
	if p.currentEvent == nil && p.state != nil {
		p.currentEvent = p.state()
	}
	return p.currentEvent
}

// GetEvent returns the next event and consumes it.
func (p *Parser) GetEvent() *event.Event {
	p.PeekEvent()
	e := p.currentEvent
	p.currentEvent = nil
	return e
}

func (p *Parser) pushState(s production) {
	p.states = append(p.states, s)
}

func (p *Parser) popState() production {
	n := len(p.states) - 1
	s := p.states[n]
	p.states = p.states[:n]
	return s
}

func (p *Parser) pushMark(m reader.Mark) {
	p.marks = append(p.marks, m)
}

func (p *Parser) popMark() reader.Mark {
	n := len(p.marks) - 1
	m := p.marks[n]
	p.marks = p.marks[:n]
	return m
}

// --- Productions ---

func (p *Parser) parseStreamStart() *event.Event {
	tok := p.scanner.GetToken()
	e := event.StreamStart(tok.StartMark, tok.EndMark)
	p.state = p.parseImplicitDocumentStart
	return e
}

func (p *Parser) parseImplicitDocumentStart() *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = p.parseImplicitDocumentStart
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if !p.scanner.CheckToken(token.DirectiveID, token.DocumentStartID, token.StreamEndID) {
		tok := p.scanner.PeekToken()
		startMark := tok.StartMark
		e := event.DocumentStart(startMark, startMark, false, nil, nil)
		p.pushState(p.parseDocumentEnd)
		p.state = p.parseBlockNode
		return e
	}
	return p.parseDocumentStart()
}

func (p *Parser) parseDocumentStart() *event.Event {
	for p.scanner.CheckToken(token.DocumentEndID) {
		p.scanner.GetToken()
	}
	if !p.scanner.CheckToken(token.StreamEndID) {
		p.scanner.ResetDocumentIndex()
		tok := p.scanner.PeekToken()
		startMark := tok.StartMark
		tuple := p.processDirectives()
		for p.scanner.CheckToken(token.CommentID) {
			p.scanner.GetToken()
		}
		if !p.scanner.CheckToken(token.StreamEndID) {
			if !p.scanner.CheckToken(token.DocumentStartID) {
				t := p.scanner.PeekToken()
				panic(&ParserException{
					Problem:     fmt.Sprintf("expected '<document start>', but found '%s'", tokenIDName(t.ID)),
					ProblemMark: t.StartMark,
				})
			}
			tok = p.scanner.GetToken()
			endMark := tok.EndMark
			e := event.DocumentStart(startMark, endMark, true, tuple.version, tuple.tags)
			p.pushState(p.parseDocumentEnd)
			p.state = p.parseDocumentContent
			return e
		}
	}
	tok := p.scanner.GetToken()
	e := event.StreamEnd(tok.StartMark, tok.EndMark)
	if len(p.states) != 0 {
		panic("Unexpected end of stream. States left.")
	}
	if len(p.marks) != 0 {
		panic("Unexpected end of stream. Marks left.")
	}
	p.state = nil
	return e
}

func (p *Parser) parseDocumentEnd() *event.Event {
	tok := p.scanner.PeekToken()
	startMark := tok.StartMark
	endMark := startMark
	explicit := false
	if p.scanner.CheckToken(token.DocumentEndID) {
		tok = p.scanner.GetToken()
		endMark = tok.EndMark
		explicit = true
	}
	e := event.DocumentEnd(startMark, endMark, explicit)
	p.state = p.parseDocumentStart
	return e
}

func (p *Parser) parseDocumentContent() *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = p.parseDocumentContent
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if p.scanner.CheckToken(token.DirectiveID, token.DocumentStartID, token.DocumentEndID, token.StreamEndID) {
		e := p.processEmptyScalar(p.scanner.PeekToken().StartMark)
		p.state = p.popState()
		return e
	}
	return p.parseBlockNode()
}

func (p *Parser) parseBlockNode() *event.Event {
	return p.parseNode(true, false)
}

func (p *Parser) parseFlowNode() *event.Event {
	return p.parseNode(false, false)
}

func (p *Parser) parseBlockNodeOrIndentlessSequence() *event.Event {
	return p.parseNode(true, true)
}

func (p *Parser) parseNode(block, indentlessSequence bool) *event.Event {
	var e *event.Event
	var startMark, endMark *reader.Mark
	var tagMark *reader.Mark

	if p.scanner.CheckToken(token.AliasID) {
		tok := p.scanner.GetToken()
		e = event.Alias(tok.Value, tok.StartMark, tok.EndMark)
		p.state = p.popState()
		return e
	}

	var anchor string
	var tagTokenTag *token.TagTuple

	if p.scanner.CheckToken(token.AnchorID) {
		tok := p.scanner.GetToken()
		sm := tok.StartMark
		em := tok.EndMark
		startMark = &sm
		endMark = &em
		anchor = tok.Value
		if p.scanner.CheckToken(token.TagID) {
			tagTok := p.scanner.GetToken()
			tm := tagTok.StartMark
			tagMark = &tm
			em2 := tagTok.EndMark
			endMark = &em2
			tagTokenTag = &tagTok.Tag
		}
	} else if p.scanner.CheckToken(token.TagID) {
		tagTok := p.scanner.GetToken()
		sm := tagTok.StartMark
		startMark = &sm
		tagMark = startMark
		em := tagTok.EndMark
		endMark = &em
		tagTokenTag = &tagTok.Tag
		if p.scanner.CheckToken(token.AnchorID) {
			tok := p.scanner.GetToken()
			em2 := tok.EndMark
			endMark = &em2
			anchor = tok.Value
		}
	}

	var tag string
	if tagTokenTag != nil {
		handle := tagTokenTag.Handle
		suffix := tagTokenTag.Suffix
		if handle != "" {
			prefix, ok := p.directives.tags[handle]
			if !ok {
				panic(&ParserException{
					Context:     "while parsing a node",
					ContextMark: startMark,
					Problem:     "found undefined tag handle " + handle,
					ProblemMark: *tagMark,
				})
			}
			tag = prefix + suffix
		} else {
			tag = suffix
		}
	}

	if startMark == nil {
		tok := p.scanner.PeekToken()
		sm := tok.StartMark
		startMark = &sm
		endMark = startMark
	}

	implicit := tag == "" || tag == "!"

	if indentlessSequence && p.scanner.CheckToken(token.BlockEntryID) {
		em := p.scanner.PeekToken().EndMark
		endMark = &em
		e = event.SequenceStart(anchor, tag, implicit, *startMark, *endMark, event.FlowBlock)
		p.state = p.parseIndentlessSequenceEntryKey
		return e
	}

	if p.scanner.CheckToken(token.ScalarID) {
		tok := p.scanner.GetToken()
		em := tok.EndMark
		endMark = &em
		var implicitValues event.ImplicitTuple
		if (tok.Plain && tag == "") || tag == "!" {
			implicitValues = event.ImplicitTuple{Plain: true, NonPlain: false}
		} else if tag == "" {
			implicitValues = event.ImplicitTuple{Plain: false, NonPlain: true}
		} else {
			implicitValues = event.ImplicitTuple{Plain: false, NonPlain: false}
		}
		e = event.Scalar(anchor, tag, implicitValues, tok.Value, *startMark, *endMark, tok.Style)
		p.state = p.popState()
		return e
	}

	if p.scanner.CheckToken(token.FlowSequenceStartID) {
		em := p.scanner.PeekToken().EndMark
		endMark = &em
		e = event.SequenceStart(anchor, tag, implicit, *startMark, *endMark, event.FlowFlow)
		p.state = p.parseFlowSequenceFirstEntry
		return e
	}

	if p.scanner.CheckToken(token.FlowMappingStartID) {
		em := p.scanner.PeekToken().EndMark
		endMark = &em
		e = event.MappingStart(anchor, tag, implicit, *startMark, *endMark, event.FlowFlow)
		p.state = p.parseFlowMappingFirstKey
		return e
	}

	if block && p.scanner.CheckToken(token.BlockSequenceStartID) {
		sm := p.scanner.PeekToken().StartMark
		endMark = &sm
		e = event.SequenceStart(anchor, tag, implicit, *startMark, *endMark, event.FlowBlock)
		p.state = p.parseBlockSequenceFirstEntry
		return e
	}

	if block && p.scanner.CheckToken(token.BlockMappingStartID) {
		sm := p.scanner.PeekToken().StartMark
		endMark = &sm
		e = event.MappingStart(anchor, tag, implicit, *startMark, *endMark, event.FlowBlock)
		p.state = p.parseBlockMappingFirstKey
		return e
	}

	if anchor != "" || tag != "" {
		e = event.Scalar(anchor, tag, event.ImplicitTuple{Plain: implicit, NonPlain: false}, "", *startMark, *endMark, token.PlainStyle)
		p.state = p.popState()
		return e
	}

	tok := p.scanner.PeekToken()
	nodeType := "block"
	if !block {
		nodeType = "flow"
	}
	panic(&ParserException{
		Context:     "while parsing a " + nodeType + " node",
		ContextMark: startMark,
		Problem:     fmt.Sprintf("expected the node content, but found '%s'", tokenIDName(tok.ID)),
		ProblemMark: tok.StartMark,
	})
}

// --- Block Sequence ---

func (p *Parser) parseBlockSequenceFirstEntry() *event.Event {
	tok := p.scanner.GetToken()
	p.pushMark(tok.StartMark)
	return p.parseBlockSequenceEntryKey()
}

func (p *Parser) parseBlockSequenceEntryKey() *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = p.parseBlockSequenceEntryKey
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if p.scanner.CheckToken(token.BlockEntryID) {
		tok := p.scanner.GetToken()
		return p.parseBlockSequenceEntryValue(tok)
	}
	if !p.scanner.CheckToken(token.BlockEndID) {
		tok := p.scanner.PeekToken()
		panic(&ParserException{
			Context:     "while parsing a block collection",
			ContextMark: p.peekMark(),
			Problem:     fmt.Sprintf("expected <block end>, but found '%s'", tokenIDName(tok.ID)),
			ProblemMark: tok.StartMark,
		})
	}
	tok := p.scanner.GetToken()
	e := event.SequenceEnd(tok.StartMark, tok.EndMark)
	p.state = p.popState()
	p.popMark()
	return e
}

func (p *Parser) parseBlockSequenceEntryValue(entryToken *token.Token) *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = func() *event.Event {
			return p.parseBlockSequenceEntryValue(entryToken)
		}
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if !p.scanner.CheckToken(token.BlockEntryID, token.BlockEndID) {
		p.pushState(p.parseBlockSequenceEntryKey)
		return p.parseBlockNode()
	}
	p.state = p.parseBlockSequenceEntryKey
	return p.processEmptyScalar(entryToken.EndMark)
}

// --- Indentless Sequence ---

func (p *Parser) parseIndentlessSequenceEntryKey() *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = p.parseIndentlessSequenceEntryKey
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if p.scanner.CheckToken(token.BlockEntryID) {
		tok := p.scanner.GetToken()
		return p.parseIndentlessSequenceEntryValue(tok)
	}
	tok := p.scanner.PeekToken()
	e := event.SequenceEnd(tok.StartMark, tok.EndMark)
	p.state = p.popState()
	return e
}

func (p *Parser) parseIndentlessSequenceEntryValue(entryToken *token.Token) *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = func() *event.Event {
			return p.parseIndentlessSequenceEntryValue(entryToken)
		}
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if !p.scanner.CheckToken(token.BlockEntryID, token.KeyID, token.ValueID, token.BlockEndID) {
		p.pushState(p.parseIndentlessSequenceEntryKey)
		return p.parseBlockNode()
	}
	p.state = p.parseIndentlessSequenceEntryKey
	return p.processEmptyScalar(entryToken.EndMark)
}

// --- Block Mapping ---

func (p *Parser) parseBlockMappingFirstKey() *event.Event {
	tok := p.scanner.GetToken()
	p.pushMark(tok.StartMark)
	return p.parseBlockMappingKey()
}

func (p *Parser) parseBlockMappingKey() *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = p.parseBlockMappingKey
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if p.scanner.CheckToken(token.KeyID) {
		tok := p.scanner.GetToken()
		if !p.scanner.CheckToken(token.KeyID, token.ValueID, token.BlockEndID) {
			p.pushState(p.parseBlockMappingValue)
			return p.parseBlockNodeOrIndentlessSequence()
		}
		p.state = p.parseBlockMappingValue
		return p.processEmptyScalar(tok.EndMark)
	}
	if !p.scanner.CheckToken(token.BlockEndID) {
		tok := p.scanner.PeekToken()
		panic(&ParserException{
			Context:     "while parsing a block mapping",
			ContextMark: p.peekMark(),
			Problem:     fmt.Sprintf("expected <block end>, but found '%s'", tokenIDName(tok.ID)),
			ProblemMark: tok.StartMark,
		})
	}
	tok := p.scanner.GetToken()
	e := event.MappingEnd(tok.StartMark, tok.EndMark)
	p.state = p.popState()
	p.popMark()
	return e
}

func (p *Parser) parseBlockMappingValue() *event.Event {
	if p.scanner.CheckToken(token.ValueID) {
		tok := p.scanner.GetToken()
		if p.scanner.CheckToken(token.CommentID) {
			p.state = p.makeParseBlockMappingValueComment(nil)
			return p.state()
		} else if !p.scanner.CheckToken(token.KeyID, token.ValueID, token.BlockEndID) {
			p.pushState(p.parseBlockMappingKey)
			return p.parseBlockNodeOrIndentlessSequence()
		}
		p.state = p.parseBlockMappingKey
		return p.processEmptyScalar(tok.EndMark)
	} else if p.scanner.CheckToken(token.ScalarID) {
		p.pushState(p.parseBlockMappingKey)
		return p.parseBlockNodeOrIndentlessSequence()
	}
	p.state = p.parseBlockMappingKey
	tok := p.scanner.PeekToken()
	return p.processEmptyScalar(tok.StartMark)
}

func (p *Parser) makeParseBlockMappingValueComment(tokens []*token.Token) production {
	return func() *event.Event {
		if p.scanner.CheckToken(token.CommentID) {
			ct := p.scanner.GetToken()
			return p.makeParseBlockMappingValueComment(append(tokens, ct))()
		} else if !p.scanner.CheckToken(token.KeyID, token.ValueID, token.BlockEndID) {
			if len(tokens) > 0 {
				t := tokens[0]
				p.state = p.makeParseBlockMappingValueComment(tokens[1:])
				return p.produceCommentEvent(t)
			}
			p.pushState(p.parseBlockMappingKey)
			return p.parseBlockNodeOrIndentlessSequence()
		}
		p.state = p.makeParseBlockMappingValueCommentList(tokens)
		return p.processEmptyScalar(p.scanner.PeekToken().StartMark)
	}
}

func (p *Parser) makeParseBlockMappingValueCommentList(tokens []*token.Token) production {
	return func() *event.Event {
		if len(tokens) > 0 {
			t := tokens[0]
			p.state = p.makeParseBlockMappingValueCommentList(tokens[1:])
			return p.produceCommentEvent(t)
		}
		return p.parseBlockMappingKey()
	}
}

// --- Flow Sequence ---

func (p *Parser) parseFlowSequenceFirstEntry() *event.Event {
	tok := p.scanner.GetToken()
	p.pushMark(tok.StartMark)
	return p.parseFlowSequenceEntry(true)
}

func (p *Parser) parseFlowSequenceEntry(first bool) *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = func() *event.Event { return p.parseFlowSequenceEntry(first) }
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if !p.scanner.CheckToken(token.FlowSequenceEndID) {
		if !first {
			if p.scanner.CheckToken(token.FlowEntryID) {
				p.scanner.GetToken()
				if p.scanner.CheckToken(token.CommentID) {
					p.state = func() *event.Event { return p.parseFlowSequenceEntry(true) }
					return p.produceCommentEvent(p.scanner.GetToken())
				}
			} else {
				tok := p.scanner.PeekToken()
				panic(&ParserException{
					Context:     "while parsing a flow sequence",
					ContextMark: p.peekMark(),
					Problem:     fmt.Sprintf("expected ',' or ']', but got %s", tokenIDName(tok.ID)),
					ProblemMark: tok.StartMark,
				})
			}
		}
		if p.scanner.CheckToken(token.KeyID) {
			tok := p.scanner.PeekToken()
			e := event.MappingStart("", "", true, tok.StartMark, tok.EndMark, event.FlowFlow)
			p.state = p.parseFlowSequenceEntryMappingKey
			return e
		} else if !p.scanner.CheckToken(token.FlowSequenceEndID) {
			p.pushState(func() *event.Event { return p.parseFlowSequenceEntry(false) })
			return p.parseFlowNode()
		}
	}
	tok := p.scanner.GetToken()
	e := event.SequenceEnd(tok.StartMark, tok.EndMark)
	if !p.scanner.CheckToken(token.CommentID) {
		p.state = p.popState()
	} else {
		p.state = p.parseFlowEndComment
	}
	p.popMark()
	return e
}

func (p *Parser) parseFlowEndComment() *event.Event {
	e := p.produceCommentEvent(p.scanner.GetToken())
	if !p.scanner.CheckToken(token.CommentID) {
		p.state = p.popState()
	}
	return e
}

func (p *Parser) parseFlowSequenceEntryMappingKey() *event.Event {
	tok := p.scanner.GetToken()
	if !p.scanner.CheckToken(token.ValueID, token.FlowEntryID, token.FlowSequenceEndID) {
		p.pushState(p.parseFlowSequenceEntryMappingValue)
		return p.parseFlowNode()
	}
	p.state = p.parseFlowSequenceEntryMappingValue
	return p.processEmptyScalar(tok.EndMark)
}

func (p *Parser) parseFlowSequenceEntryMappingValue() *event.Event {
	if p.scanner.CheckToken(token.ValueID) {
		tok := p.scanner.GetToken()
		if !p.scanner.CheckToken(token.FlowEntryID, token.FlowSequenceEndID) {
			p.pushState(p.parseFlowSequenceEntryMappingEnd)
			return p.parseFlowNode()
		}
		p.state = p.parseFlowSequenceEntryMappingEnd
		return p.processEmptyScalar(tok.EndMark)
	}
	p.state = p.parseFlowSequenceEntryMappingEnd
	tok := p.scanner.PeekToken()
	return p.processEmptyScalar(tok.StartMark)
}

func (p *Parser) parseFlowSequenceEntryMappingEnd() *event.Event {
	p.state = func() *event.Event { return p.parseFlowSequenceEntry(false) }
	tok := p.scanner.PeekToken()
	return event.MappingEnd(tok.StartMark, tok.EndMark)
}

// --- Flow Mapping ---

func (p *Parser) parseFlowMappingFirstKey() *event.Event {
	tok := p.scanner.GetToken()
	p.pushMark(tok.StartMark)
	return p.parseFlowMappingKey(true)
}

func (p *Parser) parseFlowMappingKey(first bool) *event.Event {
	if p.scanner.CheckToken(token.CommentID) {
		p.state = func() *event.Event { return p.parseFlowMappingKey(first) }
		return p.produceCommentEvent(p.scanner.GetToken())
	}
	if !p.scanner.CheckToken(token.FlowMappingEndID) {
		if !first {
			if p.scanner.CheckToken(token.FlowEntryID) {
				p.scanner.GetToken()
				if p.scanner.CheckToken(token.CommentID) {
					p.state = func() *event.Event { return p.parseFlowMappingKey(true) }
					return p.produceCommentEvent(p.scanner.GetToken())
				}
			} else {
				tok := p.scanner.PeekToken()
				panic(&ParserException{
					Context:     "while parsing a flow mapping",
					ContextMark: p.peekMark(),
					Problem:     fmt.Sprintf("expected ',' or '}', but got %s", tokenIDName(tok.ID)),
					ProblemMark: tok.StartMark,
				})
			}
		}
		if p.scanner.CheckToken(token.KeyID) {
			tok := p.scanner.GetToken()
			if !p.scanner.CheckToken(token.ValueID, token.FlowEntryID, token.FlowMappingEndID) {
				p.pushState(p.parseFlowMappingValue)
				return p.parseFlowNode()
			}
			p.state = p.parseFlowMappingValue
			return p.processEmptyScalar(tok.EndMark)
		} else if !p.scanner.CheckToken(token.FlowMappingEndID) {
			p.pushState(p.parseFlowMappingEmptyValue)
			return p.parseFlowNode()
		}
	}
	tok := p.scanner.GetToken()
	e := event.MappingEnd(tok.StartMark, tok.EndMark)
	p.popMark()
	if !p.scanner.CheckToken(token.CommentID) {
		p.state = p.popState()
	} else {
		p.state = p.parseFlowEndComment
	}
	return e
}

func (p *Parser) parseFlowMappingValue() *event.Event {
	if p.scanner.CheckToken(token.ValueID) {
		tok := p.scanner.GetToken()
		if !p.scanner.CheckToken(token.FlowEntryID, token.FlowMappingEndID) {
			p.pushState(func() *event.Event { return p.parseFlowMappingKey(false) })
			return p.parseFlowNode()
		}
		p.state = func() *event.Event { return p.parseFlowMappingKey(false) }
		return p.processEmptyScalar(tok.EndMark)
	}
	p.state = func() *event.Event { return p.parseFlowMappingKey(false) }
	tok := p.scanner.PeekToken()
	return p.processEmptyScalar(tok.StartMark)
}

func (p *Parser) parseFlowMappingEmptyValue() *event.Event {
	p.state = func() *event.Event { return p.parseFlowMappingKey(false) }
	return p.processEmptyScalar(p.scanner.PeekToken().StartMark)
}

// --- Directives ---

func (p *Parser) processDirectives() versionTagsTuple {
	tagHandles := make(map[string]string)
	for k, v := range p.directives.tags {
		tagHandles[k] = v
	}
	for k := range defaultTags {
		delete(tagHandles, k)
	}
	p.directives = versionTagsTuple{tags: tagHandles}

	for p.scanner.CheckToken(token.DirectiveID) {
		tok := p.scanner.GetToken()
		if tok.DirectiveName == "YAML" {
			if p.directives.version != nil {
				panic(&ParserException{
					Problem:     "found duplicate YAML directive",
					ProblemMark: tok.StartMark,
				})
			}
			vals := tok.DirectiveValue.([]int)
			major := vals[0]
			if major != 1 {
				panic(&ParserException{
					Problem:     "found incompatible YAML document (version 1.* is required)",
					ProblemMark: tok.StartMark,
				})
			}
			minor := vals[1]
			var v [2]int
			if minor == 0 {
				v = [2]int{1, 0}
			} else {
				v = [2]int{1, 1}
			}
			p.directives.version = &v
		} else if tok.DirectiveName == "TAG" {
			vals := tok.DirectiveValue.([]string)
			handle := vals[0]
			prefix := vals[1]
			if _, ok := tagHandles[handle]; ok {
				panic(&ParserException{
					Problem:     "duplicate tag handle " + handle,
					ProblemMark: tok.StartMark,
				})
			}
			tagHandles[handle] = prefix
		}
	}
	detectedTagHandles := make(map[string]string)
	for k, v := range tagHandles {
		detectedTagHandles[k] = v
	}
	for k, v := range defaultTags {
		if _, exists := tagHandles[k]; !exists {
			tagHandles[k] = v
		}
	}
	p.directives.tags = tagHandles
	return versionTagsTuple{version: p.directives.version, tags: detectedTagHandles}
}

// --- Helpers ---

func (p *Parser) processEmptyScalar(mark reader.Mark) *event.Event {
	return event.Scalar("", "", event.ImplicitTuple{Plain: true, NonPlain: false}, "", mark, mark, token.PlainStyle)
}

func (p *Parser) produceCommentEvent(tok *token.Token) *event.Event {
	return event.Comment(tok.CommentType, tok.Value, tok.StartMark, tok.EndMark)
}

func (p *Parser) peekMark() *reader.Mark {
	if len(p.marks) == 0 {
		return nil
	}
	m := p.marks[len(p.marks)-1]
	return &m
}

func tokenIDName(id token.ID) string {
	switch id {
	case token.StreamStartID:
		return "<stream start>"
	case token.StreamEndID:
		return "<stream end>"
	case token.DirectiveID:
		return "Directive"
	case token.DocumentStartID:
		return "DocumentStart"
	case token.DocumentEndID:
		return "DocumentEnd"
	case token.BlockSequenceStartID:
		return "BlockSequenceStart"
	case token.BlockMappingStartID:
		return "BlockMappingStart"
	case token.BlockEndID:
		return "BlockEnd"
	case token.FlowSequenceStartID:
		return "FlowSequenceStart"
	case token.FlowSequenceEndID:
		return "FlowSequenceEnd"
	case token.FlowMappingStartID:
		return "FlowMappingStart"
	case token.FlowMappingEndID:
		return "FlowMappingEnd"
	case token.FlowEntryID:
		return "FlowEntry"
	case token.BlockEntryID:
		return "BlockEntry"
	case token.KeyID:
		return "Key"
	case token.ValueID:
		return "Value"
	case token.AliasID:
		return "Alias"
	case token.AnchorID:
		return "Anchor"
	case token.TagID:
		return "Tag"
	case token.ScalarID:
		return "Scalar"
	case token.CommentID:
		return "Comment"
	}
	return "unknown"
}
