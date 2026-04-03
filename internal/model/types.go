package model

// Mark represents an absolute source position.
type Mark struct {
	Line   int `json:"line"`
	Column int `json:"column"`
	Index  int `json:"index"`
}

// TokenSnapshot is the normalized token format used for golden files.
type TokenSnapshot struct {
	Seq    int               `json:"seq"`
	ID     string            `json:"id"`
	Type   string            `json:"type"`
	Start  Mark              `json:"start"`
	End    Mark              `json:"end"`
	Fields map[string]string `json:"fields,omitempty"`
}

// NodeSnapshot is the normalized AST format used for golden files.
type NodeSnapshot struct {
	Path   string         `json:"path"`
	NodeID string         `json:"nodeId"`
	Tag    string         `json:"tag"`
	Anchor string         `json:"anchor,omitempty"`
	Style  string         `json:"style,omitempty"`
	Value  string         `json:"value,omitempty"`
	Nodes  []NodeSnapshot `json:"nodes,omitempty"`
}

// ErrorSnapshot is the normalized error format used for golden files.
type ErrorSnapshot struct {
	Phase     string `json:"phase"`
	ErrorType string `json:"errorType"`
	Message   string `json:"message"`
	Line      int    `json:"line,omitempty"`
	Column    int    `json:"column,omitempty"`
	Snippet   string `json:"snippet,omitempty"`
}
