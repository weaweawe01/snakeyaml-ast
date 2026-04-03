package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/weaweawe01/snakeyaml-ast/internal/composer"
	"github.com/weaweawe01/snakeyaml-ast/internal/node"
	"github.com/weaweawe01/snakeyaml-ast/internal/parser"
	"github.com/weaweawe01/snakeyaml-ast/internal/reader"
	"github.com/weaweawe01/snakeyaml-ast/internal/resolver"
	"github.com/weaweawe01/snakeyaml-ast/internal/scanner"
	"github.com/weaweawe01/snakeyaml-ast/internal/token"
)

func main() {
	mode := flag.String("mode", "ast", "dump mode: token|ast")
	input := flag.String("input", "", "input yaml file path, empty means stdin")
	output := flag.String("output", "", "output file path, empty means stdout")
	flag.Parse()

	content, err := readInput(*input)
	if err != nil {
		fatal(err)
	}

	var result string
	switch *mode {
	case "token":
		result = dumpTokens(content)
	case "ast":
		result = dumpAST(content)
	default:
		fatal(fmt.Errorf("invalid mode %q, expected token|ast", *mode))
	}

	if *output == "" {
		fmt.Print(result)
	} else {
		if err := os.WriteFile(*output, []byte(result), 0644); err != nil {
			fatal(err)
		}
	}
}

func dumpTokens(yaml string) string {
	r := reader.NewStreamReader(yaml)
	sc := scanner.NewScanner(r)

	var sb strings.Builder
	index := 0
	for sc.CheckToken() {
		tok := sc.GetToken()
		sb.WriteString(formatToken(index, tok))
		sb.WriteString("\n")
		if tok.ID == token.StreamEndID {
			break
		}
		index++
	}
	return sb.String()
}

func formatToken(index int, tok *token.Token) string {
	startLine := tok.StartMark.Line + 1
	startCol := tok.StartMark.Column + 1
	endLine := tok.EndMark.Line + 1
	endCol := tok.EndMark.Column + 1

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[%02d] %-16s", index, tokenIDStr(tok.ID)))
	sb.WriteString(" ")
	sb.WriteString(tokenClassName(tok.ID))
	sb.WriteString(fmt.Sprintf(" @ %d:%d -> %d:%d", startLine, startCol, endLine, endCol))

	if tok.ID == token.ScalarID {
		sb.WriteString(" value=")
		sb.WriteString(tok.Value)
	} else if tok.ID == token.TagID {
		handle := tok.Tag.Handle
		if handle == "" {
			handle = "null"
		}
		sb.WriteString(" handle=")
		sb.WriteString(handle)
		sb.WriteString(" suffix=")
		sb.WriteString(tok.Tag.Suffix)
	} else if tok.ID == token.AnchorID {
		sb.WriteString(" value=")
		sb.WriteString(tok.Value)
	}
	return sb.String()
}

func dumpAST(yaml string) string {
	r := reader.NewStreamReader(yaml)
	sc := scanner.NewScanner(r)
	p := parser.NewParser(sc)
	res := resolver.NewResolver()
	comp := composer.NewComposer(p, res)

	var lines []string
	for comp.CheckNode() {
		root := comp.GetNode()
		dumpNode(root, "root", &lines)
	}
	return strings.Join(lines, "\n") + "\n"
}

func dumpNode(n *node.Node, path string, lines *[]string) {
	*lines = append(*lines, fmt.Sprintf("%s => %s tag=%s", path, nodeIDStr(n.NodeID), n.Tag))

	switch n.NodeID {
	case node.ScalarNodeID:
		*lines = append(*lines, fmt.Sprintf("%s.value=%s", path, n.Value))
	case node.SequenceNodeID:
		for i, child := range n.Values {
			dumpNode(child, fmt.Sprintf("%s[%d]", path, i), lines)
		}
	case node.MappingNodeID:
		for i, tuple := range n.Tuples {
			base := fmt.Sprintf("%s{%d}", path, i)
			dumpNode(tuple.KeyNode, base+".key", lines)
			dumpNode(tuple.ValueNode, base+".value", lines)
		}
	}
}

func readInput(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		bytes, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", err
		}
		if len(bytes) == 0 {
			return "", errors.New("empty stdin input")
		}
		return string(bytes), nil
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func tokenIDStr(id token.ID) string {
	switch id {
	case token.StreamStartID:
		return "<stream start>"
	case token.StreamEndID:
		return "<stream end>"
	case token.DirectiveID:
		return "<directive>"
	case token.DocumentStartID:
		return "<document start>"
	case token.DocumentEndID:
		return "<document end>"
	case token.BlockSequenceStartID:
		return "<block sequence start>"
	case token.BlockMappingStartID:
		return "<block mapping start>"
	case token.BlockEndID:
		return "<block end>"
	case token.FlowSequenceStartID:
		return "["
	case token.FlowSequenceEndID:
		return "]"
	case token.FlowMappingStartID:
		return "{"
	case token.FlowMappingEndID:
		return "}"
	case token.FlowEntryID:
		return ","
	case token.BlockEntryID:
		return "-"
	case token.KeyID:
		return "?"
	case token.ValueID:
		return ":"
	case token.AliasID:
		return "<alias>"
	case token.AnchorID:
		return "<anchor>"
	case token.TagID:
		return "<tag>"
	case token.ScalarID:
		return "<scalar>"
	case token.CommentID:
		return "#"
	}
	return "Unknown"
}

func tokenClassName(id token.ID) string {
	switch id {
	case token.StreamStartID:
		return "StreamStartToken"
	case token.StreamEndID:
		return "StreamEndToken"
	case token.DirectiveID:
		return "DirectiveToken"
	case token.DocumentStartID:
		return "DocumentStartToken"
	case token.DocumentEndID:
		return "DocumentEndToken"
	case token.BlockSequenceStartID:
		return "BlockSequenceStartToken"
	case token.BlockMappingStartID:
		return "BlockMappingStartToken"
	case token.BlockEndID:
		return "BlockEndToken"
	case token.FlowSequenceStartID:
		return "FlowSequenceStartToken"
	case token.FlowSequenceEndID:
		return "FlowSequenceEndToken"
	case token.FlowMappingStartID:
		return "FlowMappingStartToken"
	case token.FlowMappingEndID:
		return "FlowMappingEndToken"
	case token.FlowEntryID:
		return "FlowEntryToken"
	case token.BlockEntryID:
		return "BlockEntryToken"
	case token.KeyID:
		return "KeyToken"
	case token.ValueID:
		return "ValueToken"
	case token.AliasID:
		return "AliasToken"
	case token.AnchorID:
		return "AnchorToken"
	case token.TagID:
		return "TagToken"
	case token.ScalarID:
		return "ScalarToken"
	case token.CommentID:
		return "CommentToken"
	}
	return "UnknownToken"
}

func nodeIDStr(id node.NodeID) string {
	switch id {
	case node.ScalarNodeID:
		return "scalar"
	case node.SequenceNodeID:
		return "sequence"
	case node.MappingNodeID:
		return "mapping"
	}
	return "unknown"
}
