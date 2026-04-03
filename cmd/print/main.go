package main

import (
	"fmt"

	snakeyaml "github.com/weaweawe01/snakeyaml-ast"
)

func main() {
	str := `
name: Alice
age: 30
hobbies:
  - reading
  - coding
address:
  city: Shanghai
  zip: "200000"
`

	root, err := snakeyaml.Parse(str)
	if err != nil {
		fmt.Println("parse error:", err)
		return
	}

	snakeyaml.Walk(root, func(path string, n *snakeyaml.Node) {
		switch n.Kind {
		case snakeyaml.ScalarNode:
			fmt.Printf("%s => %s tag=%s value=%q\n", path, n.Kind, n.Tag, n.Value)
		default:
			fmt.Printf("%s => %s tag=%s\n", path, n.Kind, n.Tag)
		}
	})
}
