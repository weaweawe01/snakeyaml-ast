package scanner

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/weaweawe01/snakeyaml-ast/internal/reader"
	"github.com/weaweawe01/snakeyaml-ast/internal/token"
)

// ScannerException represents a scanning error.
type ScannerException struct {
	Context     string
	ContextMark *reader.Mark
	Problem     string
	ProblemMark reader.Mark
}

func (e *ScannerException) Error() string {
	var sb strings.Builder
	if e.Context != "" {
		sb.WriteString(e.Context)
		if e.ContextMark != nil {
			sb.WriteString(e.ContextMark.String())
		}
		sb.WriteString("\n")
	}
	sb.WriteString(e.Problem)
	sb.WriteString(e.ProblemMark.String())
	return sb.String()
}

// simpleKey tracks a potential simple key position.
type simpleKey struct {
	tokenNumber int
	required    bool
	index       int
	line        int
	column      int
	mark        reader.Mark
}

// Escape replacement maps matching Java SnakeYAML.
var escapeReplacements = map[rune]string{
	'0':  "\x00",
	'a':  "\x07",
	'b':  "\x08",
	't':  "\x09",
	'n':  "\n",
	'v':  "\x0B",
	'f':  "\x0C",
	'r':  "\r",
	'e':  "\x1B",
	' ':  " ",
	'"':  "\"",
	'\\': "\\",
	'N':  "\u0085",
	'_':  "\u00A0",
	'L':  "\u2028",
	'P':  "\u2029",
}

var escapeCodes = map[rune]int{
	'x': 2,
	'u': 4,
	'U': 8,
}

// Scanner produces tokens from a StreamReader.
type Scanner struct {
	reader             *reader.StreamReader
	done               bool
	flowLevel          int
	tokens             []*token.Token
	lastToken          *token.Token
	taken              int
	indent             int
	indents            []int
	allowSimpleKey     bool
	possibleSimpleKeys map[int]*simpleKey
	parseComments      bool
}

// NewScanner creates a new Scanner from a StreamReader.
func NewScanner(r *reader.StreamReader) *Scanner {
	s := &Scanner{
		reader:             r,
		tokens:             make([]*token.Token, 0, 100),
		indents:            make([]int, 0, 10),
		indent:             -1,
		allowSimpleKey:     true,
		possibleSimpleKeys: make(map[int]*simpleKey),
	}
	s.fetchStreamStart()
	return s
}

// CheckToken checks if the next token has the specified ID.
func (s *Scanner) CheckToken(ids ...token.ID) bool {
	for s.needMoreTokens() {
		s.fetchMoreTokens()
	}
	if len(s.tokens) == 0 {
		return false
	}
	if len(ids) == 0 {
		return true
	}
	first := s.tokens[0].ID
	for _, id := range ids {
		if first == id {
			return true
		}
	}
	return false
}

// PeekToken returns the next token without removing it.
func (s *Scanner) PeekToken() *token.Token {
	for s.needMoreTokens() {
		s.fetchMoreTokens()
	}
	if len(s.tokens) == 0 {
		return nil
	}
	return s.tokens[0]
}

// GetToken returns and removes the next token.
func (s *Scanner) GetToken() *token.Token {
	for s.needMoreTokens() {
		s.fetchMoreTokens()
	}
	s.taken++
	t := s.tokens[0]
	s.tokens = s.tokens[1:]
	return t
}

// ResetDocumentIndex resets the reader's document index.
func (s *Scanner) ResetDocumentIndex() {
	s.reader.ResetDocumentIndex()
}

func (s *Scanner) addToken(t *token.Token) {
	s.lastToken = t
	s.tokens = append(s.tokens, t)
}

func (s *Scanner) addTokenAt(index int, t *token.Token) {
	if index == len(s.tokens) {
		s.lastToken = t
	}
	// insert at index
	s.tokens = append(s.tokens, nil)
	copy(s.tokens[index+1:], s.tokens[index:])
	s.tokens[index] = t
}

func (s *Scanner) addAllTokens(toks []*token.Token) {
	for _, t := range toks {
		s.addToken(t)
	}
}

func (s *Scanner) needMoreTokens() bool {
	if s.done {
		return false
	}
	if len(s.tokens) == 0 {
		return true
	}
	s.stalePossibleSimpleKeys()
	return s.nextPossibleSimpleKey() == s.taken
}

func (s *Scanner) nextPossibleSimpleKey() int {
	// possibleSimpleKeys is not ordered in Go, find minimum
	minKey := -1
	for _, sk := range s.possibleSimpleKeys {
		if minKey == -1 || sk.tokenNumber < minKey {
			minKey = sk.tokenNumber
		}
	}
	return minKey
}

func (s *Scanner) stalePossibleSimpleKeys() {
	for level, key := range s.possibleSimpleKeys {
		if key.line != s.reader.GetLine() || s.reader.GetIndex()-key.index > 1024 {
			if key.required {
				panic(&ScannerException{
					Context:     "while scanning a simple key",
					ContextMark: &key.mark,
					Problem:     "could not find expected ':'",
					ProblemMark: s.reader.GetMark(),
				})
			}
			delete(s.possibleSimpleKeys, level)
		}
	}
}

func (s *Scanner) savePossibleSimpleKey() {
	required := s.flowLevel == 0 && s.indent == s.reader.GetColumn()
	if s.allowSimpleKey {
		s.removePossibleSimpleKey()
		tokenNumber := s.taken + len(s.tokens)
		mark := s.reader.GetMark()
		s.possibleSimpleKeys[s.flowLevel] = &simpleKey{
			tokenNumber: tokenNumber,
			required:    required,
			index:       s.reader.GetIndex(),
			line:        s.reader.GetLine(),
			column:      s.reader.GetColumn(),
			mark:        mark,
		}
	}
}

func (s *Scanner) removePossibleSimpleKey() {
	if key, ok := s.possibleSimpleKeys[s.flowLevel]; ok {
		if key.required {
			panic(&ScannerException{
				Context:     "while scanning a simple key",
				ContextMark: &key.mark,
				Problem:     "could not find expected ':'",
				ProblemMark: s.reader.GetMark(),
			})
		}
		delete(s.possibleSimpleKeys, s.flowLevel)
	}
}

func (s *Scanner) unwindIndent(col int) {
	if s.flowLevel != 0 {
		return
	}
	for s.indent > col {
		mark := s.reader.GetMark()
		s.indent = s.indents[len(s.indents)-1]
		s.indents = s.indents[:len(s.indents)-1]
		s.addToken(token.BlockEnd(mark, mark))
	}
}

func (s *Scanner) addIndent(column int) bool {
	if s.indent < column {
		s.indents = append(s.indents, s.indent)
		s.indent = column
		return true
	}
	return false
}

// fetchMoreTokens is the main dispatch method.
func (s *Scanner) fetchMoreTokens() {
	s.scanToNextToken()
	s.stalePossibleSimpleKeys()
	s.unwindIndent(s.reader.GetColumn())

	c := s.reader.Peek()

	switch c {
	case 0:
		s.fetchStreamEnd()
		return
	case '%':
		if s.checkDirective() {
			s.fetchDirective()
			return
		}
	case '-':
		if s.checkDocumentStart() {
			s.fetchDocumentStart()
			return
		} else if s.checkBlockEntry() {
			s.fetchBlockEntry()
			return
		}
	case '.':
		if s.checkDocumentEnd() {
			s.fetchDocumentEnd()
			return
		}
	case '[':
		s.fetchFlowSequenceStart()
		return
	case '{':
		s.fetchFlowMappingStart()
		return
	case ']':
		s.fetchFlowSequenceEnd()
		return
	case '}':
		s.fetchFlowMappingEnd()
		return
	case ',':
		s.fetchFlowEntry()
		return
	case '?':
		if s.checkKey() {
			s.fetchKey()
			return
		}
	case ':':
		if s.checkValue() {
			s.fetchValue()
			return
		}
	case '*':
		s.fetchAlias()
		return
	case '&':
		s.fetchAnchor()
		return
	case '!':
		s.fetchTag()
		return
	case '|':
		if s.flowLevel == 0 {
			s.fetchLiteral()
			return
		}
	case '>':
		if s.flowLevel == 0 {
			s.fetchFolded()
			return
		}
	case '\'':
		s.fetchSingle()
		return
	case '"':
		s.fetchDouble()
		return
	}

	if s.checkPlain() {
		s.fetchPlain()
		return
	}

	chRep := string([]rune{c})
	if c == '\t' {
		chRep += "(TAB)"
	}
	panic(&ScannerException{
		Context: "while scanning for the next token",
		Problem: fmt.Sprintf(
			"found character '%s' that cannot start any token. (Do not use %s for indentation)",
			chRep, chRep),
		ProblemMark: s.reader.GetMark(),
	})
}

// --- Check methods ---

func (s *Scanner) checkDirective() bool {
	return s.reader.GetColumn() == 0
}

func (s *Scanner) checkDocumentStart() bool {
	if s.reader.GetColumn() == 0 {
		return s.reader.Prefix(3) == "---" && NULL_BL_T_LINEBR.Has(s.reader.PeekN(3))
	}
	return false
}

func (s *Scanner) checkDocumentEnd() bool {
	if s.reader.GetColumn() == 0 {
		return s.reader.Prefix(3) == "..." && NULL_BL_T_LINEBR.Has(s.reader.PeekN(3))
	}
	return false
}

func (s *Scanner) checkBlockEntry() bool {
	return NULL_BL_T_LINEBR.Has(s.reader.PeekN(1))
}

func (s *Scanner) checkKey() bool {
	if s.flowLevel != 0 {
		return true
	}
	return NULL_BL_T_LINEBR.Has(s.reader.PeekN(1))
}

func (s *Scanner) checkValue() bool {
	if s.flowLevel != 0 {
		return true
	}
	return NULL_BL_T_LINEBR.Has(s.reader.PeekN(1))
}

func (s *Scanner) checkPlain() bool {
	c := s.reader.Peek()
	return NULL_BL_T_LINEBR.HasNoWithAdditional(c, "-?:,[]{}#&*!|>'\"%@`") ||
		(NULL_BL_T_LINEBR.HasNo(s.reader.PeekN(1)) &&
			(c == '-' || (s.flowLevel == 0 && (c == '?' || c == ':'))))
}

// --- Fetch methods ---

func (s *Scanner) fetchStreamStart() {
	mark := s.reader.GetMark()
	s.addToken(token.StreamStart(mark, mark))
}

func (s *Scanner) fetchStreamEnd() {
	s.unwindIndent(-1)
	s.removePossibleSimpleKey()
	s.allowSimpleKey = false
	s.possibleSimpleKeys = make(map[int]*simpleKey)
	mark := s.reader.GetMark()
	s.addToken(token.StreamEnd(mark, mark))
	s.done = true
}

func (s *Scanner) fetchDirective() {
	s.unwindIndent(-1)
	s.removePossibleSimpleKey()
	s.allowSimpleKey = false
	toks := s.scanDirective()
	s.addAllTokens(toks)
}

func (s *Scanner) fetchDocumentStart() {
	s.fetchDocumentIndicator(true)
}

func (s *Scanner) fetchDocumentEnd() {
	s.fetchDocumentIndicator(false)
}

func (s *Scanner) fetchDocumentIndicator(isDocumentStart bool) {
	s.unwindIndent(-1)
	s.removePossibleSimpleKey()
	s.allowSimpleKey = false
	startMark := s.reader.GetMark()
	s.reader.Forward(3)
	endMark := s.reader.GetMark()
	if isDocumentStart {
		s.addToken(token.DocumentStart(startMark, endMark))
	} else {
		s.addToken(token.DocumentEnd(startMark, endMark))
	}
}

func (s *Scanner) fetchFlowSequenceStart() {
	s.fetchFlowCollectionStart(false)
}

func (s *Scanner) fetchFlowMappingStart() {
	s.fetchFlowCollectionStart(true)
}

func (s *Scanner) fetchFlowCollectionStart(isMapping bool) {
	s.savePossibleSimpleKey()
	s.flowLevel++
	s.allowSimpleKey = true
	startMark := s.reader.GetMark()
	s.reader.Forward(1)
	endMark := s.reader.GetMark()
	if isMapping {
		s.addToken(token.FlowMappingStart(startMark, endMark))
	} else {
		s.addToken(token.FlowSequenceStart(startMark, endMark))
	}
}

func (s *Scanner) fetchFlowSequenceEnd() {
	s.fetchFlowCollectionEnd(false)
}

func (s *Scanner) fetchFlowMappingEnd() {
	s.fetchFlowCollectionEnd(true)
}

func (s *Scanner) fetchFlowCollectionEnd(isMapping bool) {
	s.removePossibleSimpleKey()
	s.flowLevel--
	s.allowSimpleKey = false
	startMark := s.reader.GetMark()
	s.reader.Forward(1)
	endMark := s.reader.GetMark()
	if isMapping {
		s.addToken(token.FlowMappingEnd(startMark, endMark))
	} else {
		s.addToken(token.FlowSequenceEnd(startMark, endMark))
	}
}

func (s *Scanner) fetchFlowEntry() {
	s.allowSimpleKey = true
	s.removePossibleSimpleKey()
	startMark := s.reader.GetMark()
	s.reader.Forward(1)
	endMark := s.reader.GetMark()
	s.addToken(token.FlowEntry(startMark, endMark))
}

func (s *Scanner) fetchBlockEntry() {
	if s.flowLevel == 0 {
		if !s.allowSimpleKey {
			panic(&ScannerException{
				Problem:     "sequence entries are not allowed here",
				ProblemMark: s.reader.GetMark(),
			})
		}
		if s.addIndent(s.reader.GetColumn()) {
			mark := s.reader.GetMark()
			s.addToken(token.BlockSequenceStart(mark, mark))
		}
	}
	s.allowSimpleKey = true
	s.removePossibleSimpleKey()
	startMark := s.reader.GetMark()
	s.reader.Forward(1)
	endMark := s.reader.GetMark()
	s.addToken(token.BlockEntry(startMark, endMark))
}

func (s *Scanner) fetchKey() {
	if s.flowLevel == 0 {
		if !s.allowSimpleKey {
			panic(&ScannerException{
				Problem:     "mapping keys are not allowed here",
				ProblemMark: s.reader.GetMark(),
			})
		}
		if s.addIndent(s.reader.GetColumn()) {
			mark := s.reader.GetMark()
			s.addToken(token.BlockMappingStart(mark, mark))
		}
	}
	s.allowSimpleKey = s.flowLevel == 0
	s.removePossibleSimpleKey()
	startMark := s.reader.GetMark()
	s.reader.Forward(1)
	endMark := s.reader.GetMark()
	s.addToken(token.Key(startMark, endMark))
}

func (s *Scanner) fetchValue() {
	key, hasKey := s.possibleSimpleKeys[s.flowLevel]
	if hasKey {
		delete(s.possibleSimpleKeys, s.flowLevel)
		s.addTokenAt(key.tokenNumber-s.taken, token.Key(key.mark, key.mark))
		if s.flowLevel == 0 {
			if s.addIndent(key.column) {
				s.addTokenAt(key.tokenNumber-s.taken, token.BlockMappingStart(key.mark, key.mark))
			}
		}
		s.allowSimpleKey = false
	} else {
		if s.flowLevel == 0 {
			if !s.allowSimpleKey {
				panic(&ScannerException{
					Problem:     "mapping values are not allowed here",
					ProblemMark: s.reader.GetMark(),
				})
			}
		}
		if s.flowLevel == 0 {
			if s.addIndent(s.reader.GetColumn()) {
				mark := s.reader.GetMark()
				s.addToken(token.BlockMappingStart(mark, mark))
			}
		}
		s.allowSimpleKey = s.flowLevel == 0
		s.removePossibleSimpleKey()
	}
	startMark := s.reader.GetMark()
	s.reader.Forward(1)
	endMark := s.reader.GetMark()
	s.addToken(token.Value(startMark, endMark))
}

func (s *Scanner) fetchAlias() {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	tok := s.scanAnchor(false)
	s.addToken(tok)
}

func (s *Scanner) fetchAnchor() {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	tok := s.scanAnchor(true)
	s.addToken(tok)
}

func (s *Scanner) fetchTag() {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	tok := s.scanTag()
	s.addToken(tok)
}

func (s *Scanner) fetchLiteral() {
	s.fetchBlockScalar('|')
}

func (s *Scanner) fetchFolded() {
	s.fetchBlockScalar('>')
}

func (s *Scanner) fetchBlockScalar(style byte) {
	s.allowSimpleKey = true
	s.removePossibleSimpleKey()
	toks := s.scanBlockScalar(style)
	s.addAllTokens(toks)
}

func (s *Scanner) fetchSingle() {
	s.fetchFlowScalar('\'')
}

func (s *Scanner) fetchDouble() {
	s.fetchFlowScalar('"')
}

func (s *Scanner) fetchFlowScalar(style byte) {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	tok := s.scanFlowScalar(style)
	s.addToken(tok)
}

func (s *Scanner) fetchPlain() {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	tok := s.scanPlain()
	s.addToken(tok)
}

// --- Scan methods ---

func (s *Scanner) scanToNextToken() {
	if s.reader.GetIndex() == 0 && s.reader.Peek() == 0xFEFF {
		s.reader.Forward(1)
	}
	found := false
	for !found {
		ff := 0
		for s.reader.PeekN(ff) == ' ' {
			ff++
		}
		for s.reader.PeekN(ff) == '\t' && s.flowLevel > 0 {
			ff++
		}
		if ff > 0 {
			s.reader.Forward(ff)
		}
		if s.reader.Peek() == '#' {
			s.scanComment(token.BlockComment) // discard; parseComments is false
		}
		breaks := s.scanLineBreak()
		if breaks != "" {
			if s.flowLevel == 0 {
				s.allowSimpleKey = true
			}
		} else {
			found = true
		}
	}
}

func (s *Scanner) scanComment(ct token.CommentType) *token.Token {
	startMark := s.reader.GetMark()
	s.reader.Forward(1) // skip '#'
	length := 0
	for NULL_OR_LINEBR.HasNo(s.reader.PeekN(length)) {
		length++
	}
	value := s.reader.PrefixForward(length)
	endMark := s.reader.GetMark()
	return token.Comment(ct, value, startMark, endMark)
}

func (s *Scanner) scanDirective() []*token.Token {
	startMark := s.reader.GetMark()
	s.reader.Forward(1) // skip '%'
	name := s.scanDirectiveName(startMark)
	var value interface{}
	var endMark reader.Mark
	if name == "YAML" {
		value = s.scanYamlDirectiveValue(startMark)
		endMark = s.reader.GetMark()
	} else if name == "TAG" {
		value = s.scanTagDirectiveValue(startMark)
		endMark = s.reader.GetMark()
	} else {
		endMark = s.reader.GetMark()
		ff := 0
		for NULL_OR_LINEBR.HasNo(s.reader.PeekN(ff)) {
			ff++
		}
		if ff > 0 {
			s.reader.Forward(ff)
		}
	}
	s.scanDirectiveIgnoredLine(startMark)
	return []*token.Token{token.Directive(name, value, startMark, endMark)}
}

func (s *Scanner) scanDirectiveName(startMark reader.Mark) string {
	length := 0
	c := s.reader.PeekN(length)
	for ALPHA.Has(c) {
		length++
		c = s.reader.PeekN(length)
	}
	if length == 0 {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected alphabetic or numeric character, but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	value := s.reader.PrefixForward(length)
	c = s.reader.Peek()
	if NULL_BL_LINEBR.HasNo(c) {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected alphabetic or numeric character, but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	return value
}

func (s *Scanner) scanYamlDirectiveValue(startMark reader.Mark) []int {
	for s.reader.Peek() == ' ' {
		s.reader.Forward(1)
	}
	major := s.scanYamlDirectiveNumber(startMark)
	c := s.reader.Peek()
	if c != '.' {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected a digit or '.', but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	s.reader.Forward(1)
	minor := s.scanYamlDirectiveNumber(startMark)
	c = s.reader.Peek()
	if NULL_BL_LINEBR.HasNo(c) {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected a digit or ' ', but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	return []int{major, minor}
}

func (s *Scanner) scanYamlDirectiveNumber(startMark reader.Mark) int {
	c := s.reader.Peek()
	if !unicode.IsDigit(c) {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected a digit, but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	length := 0
	for unicode.IsDigit(s.reader.PeekN(length)) {
		length++
	}
	number := s.reader.PrefixForward(length)
	if length > 3 {
		panic(&ScannerException{
			Context:     "while scanning a YAML directive",
			ContextMark: &startMark,
			Problem:     "found a number which cannot represent a valid version: " + number,
			ProblemMark: s.reader.GetMark(),
		})
	}
	v, _ := strconv.Atoi(number)
	return v
}

func (s *Scanner) scanTagDirectiveValue(startMark reader.Mark) []string {
	for s.reader.Peek() == ' ' {
		s.reader.Forward(1)
	}
	handle := s.scanTagDirectiveHandle(startMark)
	for s.reader.Peek() == ' ' {
		s.reader.Forward(1)
	}
	prefix := s.scanTagDirectivePrefix(startMark)
	return []string{handle, prefix}
}

func (s *Scanner) scanTagDirectiveHandle(startMark reader.Mark) string {
	value := s.scanTagHandle("directive", startMark)
	c := s.reader.Peek()
	if c != ' ' {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected ' ', but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	return value
}

func (s *Scanner) scanTagDirectivePrefix(startMark reader.Mark) string {
	value := s.scanTagUri("directive", startMark)
	c := s.reader.Peek()
	if NULL_BL_LINEBR.HasNo(c) {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected ' ', but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	return value
}

func (s *Scanner) scanDirectiveIgnoredLine(startMark reader.Mark) {
	for s.reader.Peek() == ' ' {
		s.reader.Forward(1)
	}
	if s.reader.Peek() == '#' {
		s.scanComment(token.InLineComment) // discard
	}
	c := s.reader.Peek()
	lineBreak := s.scanLineBreak()
	if lineBreak == "" && c != 0 {
		panic(&ScannerException{
			Context:     "while scanning a directive",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected a comment or a line break, but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
}

func (s *Scanner) scanAnchor(isAnchor bool) *token.Token {
	startMark := s.reader.GetMark()
	name := "alias"
	if isAnchor {
		name = "anchor"
	}
	s.reader.Forward(1) // skip & or *
	length := 0
	c := s.reader.PeekN(length)
	for NULL_BL_T_LINEBR.HasNoWithAdditional(c, ":,[]{}/.*&") {
		length++
		c = s.reader.PeekN(length)
	}
	if length == 0 {
		panic(&ScannerException{
			Context:     "while scanning an " + name,
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("unexpected character found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	value := s.reader.PrefixForward(length)
	c = s.reader.Peek()
	if NULL_BL_T_LINEBR.HasNoWithAdditional(c, "?:,]}%@`") {
		panic(&ScannerException{
			Context:     "while scanning an " + name,
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("unexpected character found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	endMark := s.reader.GetMark()
	if isAnchor {
		return token.Anchor(value, startMark, endMark)
	}
	return token.Alias(value, startMark, endMark)
}

func (s *Scanner) scanTag() *token.Token {
	startMark := s.reader.GetMark()
	c := s.reader.PeekN(1)
	var handle, suffix string

	if c == '<' {
		s.reader.Forward(2)
		suffix = s.scanTagUri("tag", startMark)
		c = s.reader.Peek()
		if c != '>' {
			panic(&ScannerException{
				Context:     "while scanning a tag",
				ContextMark: &startMark,
				Problem:     fmt.Sprintf("expected '>', but found '%s' (%d)", string([]rune{c}), c),
				ProblemMark: s.reader.GetMark(),
			})
		}
		s.reader.Forward(1)
	} else if NULL_BL_T_LINEBR.Has(c) {
		suffix = "!"
		s.reader.Forward(1)
	} else {
		length := 1
		useHandle := false
		for NULL_BL_LINEBR.HasNo(c) {
			if c == '!' {
				useHandle = true
				break
			}
			length++
			c = s.reader.PeekN(length)
		}
		if useHandle {
			handle = s.scanTagHandle("tag", startMark)
		} else {
			handle = "!"
			s.reader.Forward(1)
		}
		suffix = s.scanTagUri("tag", startMark)
	}
	c = s.reader.Peek()
	if NULL_BL_LINEBR.HasNo(c) {
		panic(&ScannerException{
			Context:     "while scanning a tag",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected ' ', but found '%s' (%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	endMark := s.reader.GetMark()
	return token.TagToken(token.TagTuple{Handle: handle, Suffix: suffix}, startMark, endMark)
}

func (s *Scanner) scanBlockScalar(style byte) []*token.Token {
	folded := style == '>'
	var chunks strings.Builder
	startMark := s.reader.GetMark()
	s.reader.Forward(1)
	chomping, increment := s.scanBlockScalarIndicators(startMark)
	s.scanBlockScalarIgnoredLine(startMark)

	minIndent := s.indent + 1
	if minIndent < 1 {
		minIndent = 1
	}

	var breaks string
	var endMark reader.Mark
	var indent int

	if increment == -1 {
		breaks2, maxIndent, em := s.scanBlockScalarIndentation()
		breaks = breaks2
		endMark = em
		indent = minIndent
		if maxIndent > indent {
			indent = maxIndent
		}
	} else {
		indent = minIndent + increment - 1
		breaks2, em := s.scanBlockScalarBreaks(indent)
		breaks = breaks2
		endMark = em
	}

	lineBreak := ""
	for s.reader.GetColumn() == indent && s.reader.Peek() != 0 {
		chunks.WriteString(breaks)
		leadingNonSpace := strings.IndexByte(" \t", byte(s.reader.Peek())) == -1
		length := 0
		for NULL_OR_LINEBR.HasNo(s.reader.PeekN(length)) {
			length++
		}
		chunks.WriteString(s.reader.PrefixForward(length))
		lineBreak = s.scanLineBreak()
		breaks2, em := s.scanBlockScalarBreaks(indent)
		breaks = breaks2
		endMark = em
		if s.reader.GetColumn() == indent && s.reader.Peek() != 0 {
			if folded && lineBreak == "\n" && leadingNonSpace && strings.IndexByte(" \t", byte(s.reader.Peek())) == -1 {
				if breaks == "" {
					chunks.WriteByte(' ')
				}
			} else {
				chunks.WriteString(lineBreak)
			}
		} else {
			break
		}
	}
	// Chomp tail
	if chomping == nil || *chomping {
		chunks.WriteString(lineBreak)
	}
	if chomping != nil && *chomping {
		chunks.WriteString(breaks)
	}

	scalarStyle := token.LiteralStyle
	if folded {
		scalarStyle = token.FoldedStyle
	}
	return []*token.Token{token.Scalar(chunks.String(), false, startMark, endMark, scalarStyle)}
}

// scanBlockScalarIndicators returns (chomping *bool, increment int)
// chomping: nil=clip, true=keep, false=strip
func (s *Scanner) scanBlockScalarIndicators(startMark reader.Mark) (*bool, int) {
	var chomping *bool
	increment := -1
	c := s.reader.Peek()

	if c == '-' || c == '+' {
		b := c == '+'
		chomping = &b
		s.reader.Forward(1)
		c = s.reader.Peek()
		if unicode.IsDigit(c) {
			increment = int(c - '0')
			if increment == 0 {
				panic(&ScannerException{
					Context:     "while scanning a block scalar",
					ContextMark: &startMark,
					Problem:     "expected indentation indicator in the range 1-9, but found 0",
					ProblemMark: s.reader.GetMark(),
				})
			}
			s.reader.Forward(1)
		}
	} else if unicode.IsDigit(c) {
		increment = int(c - '0')
		if increment == 0 {
			panic(&ScannerException{
				Context:     "while scanning a block scalar",
				ContextMark: &startMark,
				Problem:     "expected indentation indicator in the range 1-9, but found 0",
				ProblemMark: s.reader.GetMark(),
			})
		}
		s.reader.Forward(1)
		c = s.reader.Peek()
		if c == '-' || c == '+' {
			b := c == '+'
			chomping = &b
			s.reader.Forward(1)
		}
	}
	c = s.reader.Peek()
	if NULL_BL_LINEBR.HasNo(c) {
		panic(&ScannerException{
			Context:     "while scanning a block scalar",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected chomping or indentation indicators, but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	return chomping, increment
}

func (s *Scanner) scanBlockScalarIgnoredLine(startMark reader.Mark) {
	for s.reader.Peek() == ' ' {
		s.reader.Forward(1)
	}
	if s.reader.Peek() == '#' {
		s.scanComment(token.InLineComment) // discard
	}
	c := s.reader.Peek()
	lineBreak := s.scanLineBreak()
	if lineBreak == "" && c != 0 {
		panic(&ScannerException{
			Context:     "while scanning a block scalar",
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected a comment or a line break, but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
}

func (s *Scanner) scanBlockScalarIndentation() (string, int, reader.Mark) {
	var chunks strings.Builder
	maxIndent := 0
	endMark := s.reader.GetMark()
	for LINEBR.HasWithAdditional(s.reader.Peek(), " \r") {
		if s.reader.Peek() != ' ' {
			chunks.WriteString(s.scanLineBreak())
			endMark = s.reader.GetMark()
		} else {
			s.reader.Forward(1)
			if s.reader.GetColumn() > maxIndent {
				maxIndent = s.reader.GetColumn()
			}
		}
	}
	return chunks.String(), maxIndent, endMark
}

func (s *Scanner) scanBlockScalarBreaks(indent int) (string, reader.Mark) {
	var chunks strings.Builder
	endMark := s.reader.GetMark()
	col := s.reader.GetColumn()
	for col < indent && s.reader.Peek() == ' ' {
		s.reader.Forward(1)
		col++
	}
	for {
		lineBreak := s.scanLineBreak()
		if lineBreak == "" {
			break
		}
		chunks.WriteString(lineBreak)
		endMark = s.reader.GetMark()
		col = s.reader.GetColumn()
		for col < indent && s.reader.Peek() == ' ' {
			s.reader.Forward(1)
			col++
		}
	}
	return chunks.String(), endMark
}

func (s *Scanner) scanFlowScalar(style byte) *token.Token {
	doubleQuoted := style == '"'
	var chunks strings.Builder
	startMark := s.reader.GetMark()
	quote := s.reader.Peek()
	s.reader.Forward(1)
	s.scanFlowScalarNonSpaces(doubleQuoted, startMark, &chunks)
	for s.reader.Peek() != quote {
		s.scanFlowScalarSpaces(startMark, &chunks)
		s.scanFlowScalarNonSpaces(doubleQuoted, startMark, &chunks)
	}
	s.reader.Forward(1)
	endMark := s.reader.GetMark()
	return token.Scalar(chunks.String(), false, startMark, endMark, token.CreateScalarStyle(style))
}

func (s *Scanner) scanFlowScalarNonSpaces(doubleQuoted bool, startMark reader.Mark, chunks *strings.Builder) {
	for {
		length := 0
		for NULL_BL_T_LINEBR.HasNoWithAdditional(s.reader.PeekN(length), "'\"\\") {
			length++
		}
		if length != 0 {
			chunks.WriteString(s.reader.PrefixForward(length))
		}
		c := s.reader.Peek()
		if !doubleQuoted && c == '\'' && s.reader.PeekN(1) == '\'' {
			chunks.WriteByte('\'')
			s.reader.Forward(2)
		} else if (doubleQuoted && c == '\'') || (!doubleQuoted && (c == '"' || c == '\\')) {
			chunks.WriteRune(c)
			s.reader.Forward(1)
		} else if doubleQuoted && c == '\\' {
			s.reader.Forward(1)
			c = s.reader.Peek()
			if rep, ok := escapeReplacements[c]; ok {
				chunks.WriteString(rep)
				s.reader.Forward(1)
			} else if codeLen, ok := escapeCodes[c]; ok {
				s.reader.Forward(1)
				hex := s.reader.Prefix(codeLen)
				if !isHexString(hex) || len(hex) != codeLen {
					panic(&ScannerException{
						Context:     "while scanning a double-quoted scalar",
						ContextMark: &startMark,
						Problem:     fmt.Sprintf("expected escape sequence of %d hexadecimal numbers, but found: %s", codeLen, hex),
						ProblemMark: s.reader.GetMark(),
					})
				}
				decimal, _ := strconv.ParseInt(hex, 16, 64)
				chunks.WriteRune(rune(decimal))
				s.reader.Forward(codeLen)
			} else if lb := s.scanLineBreak(); lb != "" {
				chunks.WriteString(s.scanFlowScalarBreaks(startMark))
			} else {
				panic(&ScannerException{
					Context:     "while scanning a double-quoted scalar",
					ContextMark: &startMark,
					Problem:     fmt.Sprintf("found unknown escape character %s(%d)", string([]rune{c}), c),
					ProblemMark: s.reader.GetMark(),
				})
			}
		} else {
			return
		}
	}
}

func isHexString(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (s *Scanner) scanFlowScalarSpaces(startMark reader.Mark, chunks *strings.Builder) {
	length := 0
	for s.reader.PeekN(length) == ' ' || s.reader.PeekN(length) == '\t' {
		length++
	}
	whitespaces := s.reader.PrefixForward(length)
	c := s.reader.Peek()
	if c == 0 {
		panic(&ScannerException{
			Context:     "while scanning a quoted scalar",
			ContextMark: &startMark,
			Problem:     "found unexpected end of stream",
			ProblemMark: s.reader.GetMark(),
		})
	}
	lineBreak := s.scanLineBreak()
	if lineBreak != "" {
		breaks := s.scanFlowScalarBreaks(startMark)
		if lineBreak != "\n" {
			chunks.WriteString(lineBreak)
		} else if breaks == "" {
			chunks.WriteByte(' ')
		}
		chunks.WriteString(breaks)
	} else {
		chunks.WriteString(whitespaces)
	}
}

func (s *Scanner) scanFlowScalarBreaks(startMark reader.Mark) string {
	var chunks strings.Builder
	for {
		prefix := s.reader.Prefix(3)
		if (prefix == "---" || prefix == "...") && NULL_BL_T_LINEBR.Has(s.reader.PeekN(3)) {
			panic(&ScannerException{
				Context:     "while scanning a quoted scalar",
				ContextMark: &startMark,
				Problem:     "found unexpected document separator",
				ProblemMark: s.reader.GetMark(),
			})
		}
		for s.reader.Peek() == ' ' || s.reader.Peek() == '\t' {
			s.reader.Forward(1)
		}
		lineBreak := s.scanLineBreak()
		if lineBreak != "" {
			chunks.WriteString(lineBreak)
		} else {
			return chunks.String()
		}
	}
}

func (s *Scanner) scanPlain() *token.Token {
	var chunks strings.Builder
	startMark := s.reader.GetMark()
	endMark := startMark
	indent := s.indent + 1
	spaces := ""

	for {
		if s.reader.Peek() == '#' {
			break
		}
		length := 0
		for {
			c := s.reader.PeekN(length)
			if NULL_BL_T_LINEBR.Has(c) ||
				(c == ':' && NULL_BL_T_LINEBR.HasWithAdditional(s.reader.PeekN(length+1), func() string {
					if s.flowLevel != 0 {
						return ",[]{}"
					}
					return ""
				}())) ||
				(s.flowLevel != 0 && strings.ContainsRune(",?[]{}", c)) {
				break
			}
			length++
		}
		if length == 0 {
			break
		}
		s.allowSimpleKey = false
		chunks.WriteString(spaces)
		chunks.WriteString(s.reader.PrefixForward(length))
		endMark = s.reader.GetMark()
		spaces = s.scanPlainSpaces()
		if spaces == "" || s.reader.Peek() == '#' ||
			(s.flowLevel == 0 && s.reader.GetColumn() < indent) {
			break
		}
	}
	return token.Scalar(chunks.String(), true, startMark, endMark, token.PlainStyle)
}

func (s *Scanner) scanPlainSpaces() string {
	length := 0
	for s.reader.PeekN(length) == ' ' || s.reader.PeekN(length) == '\t' {
		length++
	}
	whitespaces := s.reader.PrefixForward(length)
	lineBreak := s.scanLineBreak()
	if lineBreak != "" {
		s.allowSimpleKey = true
		prefix := s.reader.Prefix(3)
		if prefix == "---" || (prefix == "..." && NULL_BL_T_LINEBR.Has(s.reader.PeekN(3))) {
			return ""
		}
		var breaks strings.Builder
		for {
			if s.reader.Peek() == ' ' {
				s.reader.Forward(1)
			} else {
				lb := s.scanLineBreak()
				if lb != "" {
					breaks.WriteString(lb)
					prefix = s.reader.Prefix(3)
					if prefix == "---" || (prefix == "..." && NULL_BL_T_LINEBR.Has(s.reader.PeekN(3))) {
						return ""
					}
				} else {
					break
				}
			}
		}
		if lineBreak != "\n" {
			return lineBreak + breaks.String()
		} else if breaks.Len() == 0 {
			return " "
		}
		return breaks.String()
	}
	return whitespaces
}

func (s *Scanner) scanTagHandle(name string, startMark reader.Mark) string {
	c := s.reader.Peek()
	if c != '!' {
		panic(&ScannerException{
			Context:     "while scanning a " + name,
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected '!', but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	length := 1
	c = s.reader.PeekN(length)
	if c != ' ' {
		for ALPHA.Has(c) {
			length++
			c = s.reader.PeekN(length)
		}
		if c != '!' {
			s.reader.Forward(length)
			panic(&ScannerException{
				Context:     "while scanning a " + name,
				ContextMark: &startMark,
				Problem:     fmt.Sprintf("expected '!', but found %s(%d)", string([]rune{c}), c),
				ProblemMark: s.reader.GetMark(),
			})
		}
		length++
	}
	value := s.reader.PrefixForward(length)
	return value
}

func (s *Scanner) scanTagUri(name string, startMark reader.Mark) string {
	var chunks strings.Builder
	length := 0
	c := s.reader.PeekN(length)
	for URI_CHARS.Has(c) {
		if c == '%' {
			chunks.WriteString(s.reader.PrefixForward(length))
			length = 0
			chunks.WriteString(s.scanUriEscapes(name, startMark))
		} else {
			length++
		}
		c = s.reader.PeekN(length)
	}
	if length != 0 {
		chunks.WriteString(s.reader.PrefixForward(length))
	}
	if chunks.Len() == 0 {
		panic(&ScannerException{
			Context:     "while scanning a " + name,
			ContextMark: &startMark,
			Problem:     fmt.Sprintf("expected URI, but found %s(%d)", string([]rune{c}), c),
			ProblemMark: s.reader.GetMark(),
		})
	}
	return chunks.String()
}

func (s *Scanner) scanUriEscapes(name string, startMark reader.Mark) string {
	numBytes := 1
	for s.reader.PeekN(numBytes*3) == '%' {
		numBytes++
	}
	bytes := make([]byte, 0, numBytes)
	for s.reader.Peek() == '%' {
		s.reader.Forward(1)
		hex := s.reader.Prefix(2)
		val, err := strconv.ParseUint(hex, 16, 8)
		if err != nil {
			panic(&ScannerException{
				Context:     "while scanning a " + name,
				ContextMark: &startMark,
				Problem:     fmt.Sprintf("expected URI escape sequence of 2 hexadecimal numbers, but found %s", hex),
				ProblemMark: s.reader.GetMark(),
			})
		}
		bytes = append(bytes, byte(val))
		s.reader.Forward(2)
	}
	return string(bytes) // UTF-8 decoded
}

func (s *Scanner) scanLineBreak() string {
	c := s.reader.Peek()
	if c == '\r' || c == '\n' || c == '\u0085' {
		if c == '\r' && s.reader.PeekN(1) == '\n' {
			s.reader.Forward(2)
		} else {
			s.reader.Forward(1)
		}
		return "\n"
	} else if c == '\u2028' || c == '\u2029' {
		s.reader.Forward(1)
		return string([]rune{c})
	}
	return ""
}
