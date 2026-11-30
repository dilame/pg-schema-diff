package schema

import (
	"regexp"
	"strings"
)

// keepNestedChains rewrites text PostgreSQL's deparser printed without pretty-printing, an expression
// or a whole statement, so that it parses back into the tree it was printed from. Every object the
// schema re-creates from such text is read through it: a trigger's statement (pg_get_triggerdef), a
// table's and a domain's check constraint (pg_get_constraintdef, pg_get_expr), an index's statement
// with its expressions and predicate (pg_get_indexdef), a policy's USING and WITH CHECK, a column's
// default and generation expression, a domain's default (pg_get_expr), and a function's or a
// procedure's statement with its parameter defaults and SQL-standard body (pg_get_functiondef).
//
// PostgreSQL stores several expressions as a chain of binary ORs or ANDs nested to the left,
// ((x OR y) OR z): a row comparison `ROW(…) IS DISTINCT FROM ROW(…)`, and an IN, NOT IN or row IN
// list whose items read columns. The deparser prints that chain with every parenthesis, and the
// grammar flattens an OR whose first argument is an OR (an AND whose first argument is an AND) into
// one, whatever the parentheses, so the printed text creates an object whose expression prints
// differently: the same meaning, another definition, and a plan that never becomes empty. The
// grammar flattens only an argument that is itself an OR (AND) as written; a cast is not one, and a
// cast to boolean of a boolean is dropped when the expression is analyzed. So every first operand of
// an OR (AND) that is itself an OR (AND) is printed with `::boolean`, ((x OR y)::boolean OR z), which
// PostgreSQL stores as exactly the nested chain. Any other text is returned unchanged.
//
// The text is read only as far as the deparser writes it: parentheses group, string literals,
// quoted identifiers and dollar-quoted strings (a routine's body given as a string) are opaque, every
// argument of an OR or AND the deparser prints in parentheses of its own is a group, and the keywords
// are upper case while an unquoted identifier is lower case.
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
		case '$':
			tag := dollarQuoteTagRegex.FindString(stmt[i:])
			if tag == "" || (i > 0 && isIdentifierByte(stmt[i-1])) {
				// A parameter reference ($1) or a dollar sign inside an identifier.
				text.WriteByte(c)
				continue
			}
			flushText()
			closing := strings.Index(stmt[i+len(tag):], tag)
			if closing < 0 {
				return nil, false
			}
			end := i + len(tag) + closing + len(tag)
			top := stack[len(stack)-1]
			top.parts = append(top.parts, deparsedPart{text: stmt[i:end], quoted: true})
			i = end - 1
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

// dollarQuoteTagRegex matches the opening tag of a dollar-quoted string: $$ or $tag$, where a tag
// follows the rules of an unquoted identifier without the dollar sign.
var dollarQuoteTagRegex = regexp.MustCompile(`^\$(?:[A-Za-z_[:^ascii:]][A-Za-z0-9_[:^ascii:]]*)?\$`)

// isIdentifierByte reports whether b can continue an unquoted identifier, in which a dollar sign
// does not open a string.
func isIdentifierByte(b byte) bool {
	return b == '_' || b == '$' || b >= 0x80 || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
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
