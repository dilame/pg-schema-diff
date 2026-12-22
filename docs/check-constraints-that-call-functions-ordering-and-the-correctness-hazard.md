# Check constraints that call functions

A table check constraint can call a function, and the function can be created,
replaced or dropped by the same plan. The tool orders the statements so each
exists when the other needs it.

## Order

- The constraint is added after its table's own statements and after every
  function it calls is created or replaced.
- On an existing table, a new constraint is added as `NOT VALID` and then
  validated (`VALIDATE CONSTRAINT`), like every check constraint.
- The constraint is dropped before a function it calls is dropped.
- A changed constraint is changed whole: its `DROP CONSTRAINT` is immediately
  followed by its `ADD CONSTRAINT`, before the table's column drops.
- Exception: a changed constraint whose old expression calls a function the
  plan drops, or reads a column whose type the plan changes, is dropped before
  that happens.

## The `CORRECTNESS` hazard

When a function that a kept constraint calls is replaced, the constraint stays,
and the plan carries a `CORRECTNESS` hazard. PostgreSQL does not recheck the
stored rows against the new definition: a row that no longer satisfies the
constraint stays, and is refused only when it is next written.

This applies when the constraint calls the function directly or through a
`BEGIN ATOMIC` body.

The hazard covers table check constraints only. The plan does not warn when the
replaced function is called by:

- a domain's check constraint,
- an index,
- a stored generated column,

although PostgreSQL neither rechecks nor recomputes the stored values there
either. Nor does it warn of a constraint reached only through a body PostgreSQL
does not record (a string body, PL/pgSQL).

## Validation takes time

`VALIDATE CONSTRAINT` reads every row of the table, and a statement has a
default timeout of three seconds. For a large table, raise it:

```
pgmp plan … --statement-timeout-modifier 'pattern="VALIDATE CONSTRAINT" timeout=20m'
```

A validation that times out leaves the constraint in place as `NOT VALID`, and
the next plan validates it.

## Only a plain null test stands in for `NOT NULL`

Setting a column `NOT NULL` is planned with a check constraint that proves the
column has no nulls (see
[Online techniques](online-migration-techniques-and-statement-timeouts.md)). A
valid check constraint counts as that proof only when its whole expression is
`<column> IS NOT NULL`. A check that calls a function, even a function that
tests for null, or a built-in one, does not.
