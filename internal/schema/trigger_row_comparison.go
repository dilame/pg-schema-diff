package schema

import "strings"

// restoreRowComparisons rewrites a statement pg_get_triggerdef printed so that it parses back into
// the condition it was printed from.
//
// PostgreSQL stores a row comparison `ROW(l1, …, ln) IS DISTINCT FROM ROW(r1, …, rn)` as a chain of
// binary ORs nested to the left, (((l1 IS DISTINCT FROM r1) OR (l2 IS DISTINCT FROM r2)) OR …),
// and pg_get_triggerdef prints that chain with every parenthesis. The grammar flattens an OR whose
// first argument is an OR into one OR, whatever the parentheses, so the printed text creates a
// trigger whose condition prints differently: the same meaning, another definition. SQL text has no
// other spelling of an OR nested in the first argument of an OR, so every such chain whose links
// are all IS DISTINCT FROM comparisons is printed back as the row comparison, which PostgreSQL
// expands into exactly that chain. Any other text is returned unchanged.
//
// The statement is read only as far as the deparser writes it: parentheses group, string literals
// and quoted identifiers are opaque, and the keywords are upper case while an unquoted identifier
// is lower case.
func restoreRowComparisons(stmt string) string {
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

// render prints the group's content. A chain of three or more comparisons nests an OR in the first
// argument of an OR, and so does a chain of two that is itself the first argument of an OR; both
// are printed as the row comparison. A chain of two anywhere else parses back as it is.
func (g *deparsedGroup) render() string {
	if lefts, rights, ok := g.rowDistinctChain(); ok && len(lefts) > 2 {
		return rowComparison(lefts, rights)
	}
	var b strings.Builder
	operands := g.splitTopLevel(" OR ")
	for i, operand := range operands {
		if i > 0 {
			b.WriteString(" OR ")
		}
		if i == 0 && len(operands) > 1 {
			if nested := operand.onlyGroup(); nested != nil {
				if lefts, rights, ok := nested.rowDistinctChain(); ok && len(lefts) > 1 {
					b.WriteString("(" + rowComparison(lefts, rights) + ")")
					continue
				}
			}
		}
		b.WriteString(operand.renderParts())
	}
	return b.String()
}

func rowComparison(lefts, rights []string) string {
	return "ROW(" + strings.Join(lefts, ", ") + ") IS DISTINCT FROM ROW(" + strings.Join(rights, ", ") + ")"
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
	var only *deparsedGroup
	for _, p := range g.parts {
		switch {
		case p.group != nil && only == nil:
			only = p.group
		case p.group == nil && !p.quoted && strings.TrimSpace(p.text) == "":
		default:
			return nil
		}
	}
	return only
}

// rowDistinctChain reads the group as the chain a row IS DISTINCT FROM is stored as: one
// comparison, or a binary OR of such a chain and one comparison. It returns the rendered left and
// right sides of the comparisons in order.
func (g *deparsedGroup) rowDistinctChain() ([]string, []string, bool) {
	if left, right, ok := g.distinctComparison(); ok {
		return []string{left}, []string{right}, true
	}
	operands := g.splitTopLevel(" OR ")
	if len(operands) != 2 {
		return nil, nil, false
	}
	head, last := operands[0].onlyGroup(), operands[1].onlyGroup()
	if head == nil || last == nil {
		return nil, nil, false
	}
	lefts, rights, ok := head.rowDistinctChain()
	if !ok {
		return nil, nil, false
	}
	left, right, ok := last.distinctComparison()
	if !ok {
		return nil, nil, false
	}
	return append(lefts, left), append(rights, right), true
}

// distinctComparison reads the group as `l IS DISTINCT FROM r` and returns both sides rendered.
func (g *deparsedGroup) distinctComparison() (string, string, bool) {
	sides := g.splitTopLevel(" IS DISTINCT FROM ")
	if len(sides) != 2 {
		return "", "", false
	}
	left, right := sides[0].renderParts(), sides[1].renderParts()
	if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
		return "", "", false
	}
	return left, right, true
}
