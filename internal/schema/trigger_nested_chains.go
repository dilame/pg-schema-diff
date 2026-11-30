package schema

import "strings"

// keepNestedChains rewrites a statement pg_get_triggerdef printed so that it parses back into the
// condition it was printed from.
//
// PostgreSQL stores several conditions as a chain of binary ORs or ANDs nested to the left,
// ((x OR y) OR z): a row comparison `ROW(…) IS DISTINCT FROM ROW(…)`, and an IN, NOT IN or row IN
// list whose items read columns. pg_get_triggerdef prints that chain with every parenthesis, and
// the grammar flattens an OR whose first argument is an OR (an AND whose first argument is an AND)
// into one, whatever the parentheses, so the printed text creates a trigger whose condition prints
// differently: the same meaning, another definition. The grammar flattens only an argument that is
// itself an OR (AND) as written; a cast is not one, and a cast to boolean of a boolean is dropped
// when the condition is analyzed. So every first operand of an OR (AND) that is itself an OR (AND)
// is printed with `::boolean`, ((x OR y)::boolean OR z), which PostgreSQL stores as exactly the
// nested chain. Any other text is returned unchanged.
//
// The statement is read only as far as the deparser writes it: parentheses group, string literals
// and quoted identifiers are opaque, every argument of an OR or AND the deparser prints in
// parentheses of its own is a group, and the keywords are upper case while an unquoted identifier
// is lower case.
func keepNestedChains(stmt string) string {
	root, ok := parseDeparsedGroups(stmt)
	if !ok {
		return stmt
	}
	return root.render()
}

// deparsedPart is one piece of deparsed text: unquoted text, a quoted literal or identifier, or a
// parenthesized group.
type deparsedPart struct {
	text   string
	quoted bool
	group  *deparsedGroup
}

// deparsedGroup is the content of one pair of parentheses, or the whole statement.
type deparsedGroup struct {
	parts []deparsedPart
}

func parseDeparsedGroups(stmt string) (*deparsedGroup, bool) {
	root := &deparsedGroup{}
	stack := []*deparsedGroup{root}
	var text strings.Builder
	flushText := func() {
		if text.Len() > 0 {
			top := stack[len(stack)-1]
			top.parts = append(top.parts, deparsedPart{text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(stmt); i++ {
		switch c := stmt[i]; c {
		case '\'', '"':
			flushText()
			end := i + 1
			for {
				next := strings.IndexByte(stmt[end:], c)
				if next < 0 {
					return nil, false
				}
				end += next + 1
				// A doubled quote is the quote character itself.
				if end < len(stmt) && stmt[end] == c {
					end++
					continue
				}
				break
			}
			top := stack[len(stack)-1]
			top.parts = append(top.parts, deparsedPart{text: stmt[i:end], quoted: true})
			i = end - 1
		case '(':
			flushText()
			group := &deparsedGroup{}
			top := stack[len(stack)-1]
			top.parts = append(top.parts, deparsedPart{group: group})
			stack = append(stack, group)
		case ')':
			if len(stack) == 1 {
				return nil, false
			}
			flushText()
			stack = stack[:len(stack)-1]
		default:
			text.WriteByte(c)
		}
	}
	if len(stack) != 1 {
		return nil, false
	}
	flushText()
	return root, true
}

// chainSeparators are the operators whose chains the grammar flattens.
var chainSeparators = []string{" OR ", " AND "}

// render prints the group's content, casting the first operand of a chain to boolean when that
// operand is a chain of the same operator.
func (g *deparsedGroup) render() string {
	for _, sep := range chainSeparators {
		operands := g.splitTopLevel(sep)
		if len(operands) < 2 {
			continue
		}
		var b strings.Builder
		for i, operand := range operands {
			if i > 0 {
				b.WriteString(sep)
			}
			if nested := operand.onlyGroup(); i == 0 && nested != nil && len(nested.splitTopLevel(sep)) > 1 {
				b.WriteString("(" + nested.render() + ")::boolean")
				continue
			}
			b.WriteString(operand.renderParts())
		}
		return b.String()
	}
	return g.renderParts()
}

func (g *deparsedGroup) renderParts() string {
	var b strings.Builder
	for _, p := range g.parts {
		switch {
		case p.group != nil:
			b.WriteByte('(')
			b.WriteString(p.group.render())
			b.WriteByte(')')
		default:
			b.WriteString(p.text)
		}
	}
	return b.String()
}

// splitTopLevel splits the group's parts at every occurrence of sep in its unquoted text. Each
// operand is returned as a group of its own parts.
func (g *deparsedGroup) splitTopLevel(sep string) []*deparsedGroup {
	operands := []*deparsedGroup{{}}
	for _, p := range g.parts {
		if p.group != nil || p.quoted {
			last := operands[len(operands)-1]
			last.parts = append(last.parts, p)
			continue
		}
		pieces := strings.Split(p.text, sep)
		for i, piece := range pieces {
			if i > 0 {
				operands = append(operands, &deparsedGroup{})
			}
			if piece != "" {
				last := operands[len(operands)-1]
				last.parts = append(last.parts, deparsedPart{text: piece})
			}
		}
	}
	return operands
}

// onlyGroup is the parenthesized group the operand consists of, or nil when it holds anything
// besides one group.
func (g *deparsedGroup) onlyGroup() *deparsedGroup {
	if len(g.parts) != 1 {
		return nil
	}
	return g.parts[0].group
}
