package scanner

import "strings"

// Constant provides fast character set membership testing,
// matching Java SnakeYAML's Constant class.
type constant struct {
	ascii   [128]bool
	unicode string
}

func newConstant(chars string) *constant {
	c := &constant{}
	var sb strings.Builder
	for _, r := range chars {
		if r < 128 {
			c.ascii[r] = true
		} else {
			sb.WriteRune(r)
		}
	}
	c.unicode = sb.String()
	return c
}

func (c *constant) Has(r rune) bool {
	if r < 128 {
		return c.ascii[r]
	}
	return len(c.unicode) > 0 && strings.ContainsRune(c.unicode, r)
}

func (c *constant) HasNo(r rune) bool {
	return !c.Has(r)
}

func (c *constant) HasWithAdditional(r rune, additional string) bool {
	return c.Has(r) || strings.ContainsRune(additional, r)
}

func (c *constant) HasNoWithAdditional(r rune, additional string) bool {
	return !c.HasWithAdditional(r, additional)
}

// Standard character sets matching Java SnakeYAML
var (
	ALPHA_S = "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-_"

	LINEBR_S           = "\n\u0085\u2028\u2029"
	FULL_LINEBR_S      = "\r" + LINEBR_S
	NULL_OR_LINEBR_S   = "\x00" + FULL_LINEBR_S
	NULL_BL_LINEBR_S   = " " + NULL_OR_LINEBR_S
	NULL_BL_T_LINEBR_S = "\t" + NULL_BL_LINEBR_S
	NULL_BL_T_S        = "\x00 \t"
	URI_CHARS_S        = ALPHA_S + "-;/?:@&=+$,_.!~*'()[]%"

	LINEBR           = newConstant(LINEBR_S)
	NULL_OR_LINEBR   = newConstant(NULL_OR_LINEBR_S)
	NULL_BL_LINEBR   = newConstant(NULL_BL_LINEBR_S)
	NULL_BL_T_LINEBR = newConstant(NULL_BL_T_LINEBR_S)
	NULL_BL_T        = newConstant(NULL_BL_T_S)
	URI_CHARS        = newConstant(URI_CHARS_S)
	ALPHA            = newConstant(ALPHA_S)
)
