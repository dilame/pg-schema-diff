# Expressions that parse back into the object they were read from

The tool reads many objects as printed text: PostgreSQL prints a definition and
the tool runs that text to create the object elsewhere. For the new object to
equal the old one, the text has to mean exactly what the stored expression
means. For one family of expressions it does not.

## The problem

PostgreSQL stores two kinds of expression as a chain of `OR`s (or, for
`NOT IN`, `AND`s) nested to the left:

- a row comparison, `ROW(…) IS DISTINCT FROM ROW(…)`;
- an `IN`, `NOT IN` or row `IN` list whose items read columns.

The deparser prints this nested chain with every parenthesis. The grammar
flattens it when the printed text is parsed. The object created from that text
then holds a different expression, and the next plan is not empty.

## What the tool does

Every object a plan creates from printed text prints the first operand of every
`OR` (`AND`) that is itself an `OR` (`AND`) with `::boolean`. The grammar does
not flatten that, and PostgreSQL drops the cast when it stores the expression.
The created object holds exactly the target's expression, and the next plan is
empty.

These are the kinds read this way. This is the one list; a new kind read from
the deparser joins it.

- a trigger's `WHEN` condition;
- a table's check constraint and a domain's check constraint;
- an index's expressions and predicate;
- a policy's `USING` and `WITH CHECK`;
- a column's default and generation expression;
- a domain's default;
- a function's or procedure's parameter defaults and `BEGIN ATOMIC` body;
- a view's and a materialized view's query.

A view's query is read without pretty-printing (`pg_get_viewdef(…, false)`),
because the pretty form prints such a chain without its parentheses.

## Definitions that span several lines

Index and trigger definitions are read whole, including ones the deparser
prints over several lines.
