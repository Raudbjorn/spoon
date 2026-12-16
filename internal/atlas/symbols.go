package atlas

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/python"
)

func addedPythonNames(patch string) []string {
	var b strings.Builder
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			b.WriteString(strings.TrimPrefix(line, "+"))
			b.WriteByte('\n')
		}
	}
	return PythonFunctions([]byte(b.String()))
}

// PythonFunctions returns function names in src. A parse failure returns nil
// so the caller can keep the header-anchor slice. Other languages are not
// parsed here.
func PythonFunctions(src []byte) []string {
	parser := sitter.NewParser()
	parser.SetLanguage(python.GetLanguage())
	defer parser.Close()
	tree, err := parser.ParseCtx(context.Background(), nil, src)
	if err != nil || tree == nil {
		return nil
	}
	defer tree.Close()
	var names []string
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		if n.Type() == "function_definition" {
			if name := n.ChildByFieldName("name"); name != nil {
				names = append(names, name.Content(src))
			}
		}
		for i := 0; i < int(n.ChildCount()); i++ {
			walk(n.Child(i))
		}
	}
	walk(tree.RootNode())
	return names
}
