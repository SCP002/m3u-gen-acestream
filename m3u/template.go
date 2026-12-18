package m3u

import (
	"text/template"
	"text/template/parse"
)

// templateUsesContentID reports whether any template tree references the ContentID field.
func templateUsesContentID(templ *template.Template) bool {
	for _, tmpl := range templ.Templates() {
		if tmpl.Tree != nil && tmpl.Root != nil && nodeUsesContentID(tmpl.Root) {
			return true
		}
	}
	return false
}

func nodeUsesContentID(node parse.Node) bool {
	if node == nil {
		return false
	}
	switch n := node.(type) {
	case *parse.ListNode:
		for _, child := range n.Nodes {
			if nodeUsesContentID(child) {
				return true
			}
		}
	case *parse.ActionNode:
		return nodeUsesContentID(n.Pipe)
	case *parse.PipeNode:
		for _, decl := range n.Decl {
			if nodeUsesContentID(decl) {
				return true
			}
		}
		for _, cmd := range n.Cmds {
			if nodeUsesContentID(cmd) {
				return true
			}
		}
	case *parse.CommandNode:
		if len(n.Args) > 1 {
			if ident, ok := n.Args[0].(*parse.IdentifierNode); ok && ident.Ident == "index" {
				for _, arg := range n.Args[1:] {
					if str, ok := arg.(*parse.StringNode); ok && str.Text == "ContentID" {
						return true
					}
				}
			}
		}
		for _, arg := range n.Args {
			if nodeUsesContentID(arg) {
				return true
			}
		}
	case *parse.FieldNode:
		return len(n.Ident) > 0 && n.Ident[0] == "ContentID"
	case *parse.VariableNode:
		for _, ident := range n.Ident[1:] {
			if ident == "ContentID" {
				return true
			}
		}
	case *parse.ChainNode:
		if nodeUsesContentID(n.Node) {
			return true
		}
		for _, field := range n.Field {
			if field == "ContentID" {
				return true
			}
		}
	case *parse.IfNode:
		return nodeUsesContentID(n.Pipe) || nodeUsesContentID(n.List) || nodeUsesContentID(n.ElseList)
	case *parse.RangeNode:
		return nodeUsesContentID(n.Pipe) || nodeUsesContentID(n.List) || nodeUsesContentID(n.ElseList)
	case *parse.WithNode:
		return nodeUsesContentID(n.Pipe) || nodeUsesContentID(n.List) || nodeUsesContentID(n.ElseList)
	case *parse.TemplateNode:
		return nodeUsesContentID(n.Pipe)
	}
	return false
}
