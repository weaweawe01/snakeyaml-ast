package resolver

import (
	"regexp"

	"github.com/weaweawe01/snakeyaml-ast/internal/node"
)

// resolverTuple stores a tag pattern.
type resolverTuple struct {
	tag    string
	regexp *regexp.Regexp
	limit  int
}

// Resolver resolves implicit tags for scalar values.
type Resolver struct {
	implicitResolvers map[rune][]resolverTuple
}

// compiled patterns matching Java SnakeYAML exactly
var (
	boolPattern      = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	intPattern       = regexp.MustCompile(`^(?:[-+]?0b[0-1_]+|[-+]?0[0-7_]+|[-+]?(?:0|[1-9][0-9_]*)|[-+]?0x[0-9a-fA-F_]+|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	floatPattern     = regexp.MustCompile(`^(?:[-+]?(?:[0-9][0-9_]*)?\.[0-9_]*(?:[eE][-+]?[0-9]+)?|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	mergePattern     = regexp.MustCompile(`^<<$`)
	nullPattern      = regexp.MustCompile(`^(?:~|null|Null|NULL| )$`)
	emptyPattern     = regexp.MustCompile(`^$`)
	timestampPattern = regexp.MustCompile(`^(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?(?:[Tt]|[ \t]+)[0-9][0-9]?:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)$`)
	yamlPattern      = regexp.MustCompile(`^(?:!|&|\*)$`)
)

// NewResolver creates a Resolver with default implicit resolvers.
func NewResolver() *Resolver {
	r := &Resolver{
		implicitResolvers: make(map[rune][]resolverTuple),
	}
	r.addImplicitResolver(node.TagBool, boolPattern, "yYnNtTfFoO", 10)
	r.addImplicitResolver(node.TagInt, intPattern, "-+0123456789", 1024)
	r.addImplicitResolver(node.TagFloat, floatPattern, "-+0123456789.", 1024)
	r.addImplicitResolver(node.TagMerge, mergePattern, "<", 10)
	r.addImplicitResolver(node.TagNull, nullPattern, "~nN\x00", 10)
	r.addImplicitResolverForNull(node.TagNull, emptyPattern, 10) // null key (any first char)
	r.addImplicitResolver(node.TagTimestamp, timestampPattern, "0123456789", 50)
	r.addImplicitResolver(node.TagYAML, yamlPattern, "!&*", 10)
	return r
}

func (r *Resolver) addImplicitResolver(tag string, re *regexp.Regexp, first string, limit int) {
	tuple := resolverTuple{tag: tag, regexp: re, limit: limit}
	for _, c := range first {
		r.implicitResolvers[c] = append(r.implicitResolvers[c], tuple)
	}
}

// addImplicitResolverForNull adds a resolver with null key (matches any first char).
func (r *Resolver) addImplicitResolverForNull(tag string, re *regexp.Regexp, limit int) {
	tuple := resolverTuple{tag: tag, regexp: re, limit: limit}
	r.implicitResolvers[0] = append(r.implicitResolvers[0], tuple) // 0 as null key
}

// Resolve resolves the tag for a given node type and value.
func (r *Resolver) Resolve(kind node.NodeID, value string, implicit bool) string {
	if kind == node.ScalarNodeID && implicit {
		var resolvers []resolverTuple
		if value == "" {
			resolvers = r.implicitResolvers[0] // null key
		} else {
			first := rune(value[0])
			resolvers = r.implicitResolvers[first]
		}
		for _, rt := range resolvers {
			if len(value) <= rt.limit {
				if rt.regexp.MatchString(value) {
					return rt.tag
				}
			}
		}
		// try null key resolvers as fallback
		if value != "" {
			for _, rt := range r.implicitResolvers[0] {
				if len(value) <= rt.limit {
					if rt.regexp.MatchString(value) {
						return rt.tag
					}
				}
			}
		}
	}
	// default tags
	switch kind {
	case node.ScalarNodeID:
		return node.TagStr
	case node.SequenceNodeID:
		return node.TagSeq
	case node.MappingNodeID:
		return node.TagMap
	}
	return node.TagStr
}
