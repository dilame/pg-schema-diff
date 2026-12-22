# What a plan does not see

The schema model holds a fixed list of object kinds (see
[the README](../README.md#what-it-manages)). Anything outside it is invisible:
neither the plan nor its validation reports a difference in it. Compare those
objects by other means.

## Planned as something else, and accepted

- An `EXCLUDE` constraint. Only its index is planned, as an ordinary index that
  enforces nothing.
- A check constraint that is `NOT ENFORCED`. It is planned as `NOT VALID`,
  which PostgreSQL enforces for new rows.

## Left out of the plan

- Extended statistics (`CREATE STATISTICS`).
- A column's `STORAGE`, `COMPRESSION` and statistics target (`SET STATISTICS`).
- Rules (`CREATE RULE`).
- Aggregates.
- The default of a view's column.
- A comment on a domain's constraint.
- Publications.

## Not in the model

These kinds have no reader at all, so they are never planned:

- Roles. The plan never creates, alters or drops a role. Grants, default
  privileges and ownership statements name roles that must already exist.
- Collations, tablespaces of tables, event triggers, operators, casts, base
  and range types, foreign data wrappers, text search objects, subscriptions.
- Partitioned tables and their partitions. These are read, but a plan against a
  schema that contains one is refused (see
  [Migrations the tool refuses](migrations-the-tool-refuses-and-the-limits-of-ordering-and-re-creation.md)).
- Database-wide default privileges (`ALTER DEFAULT PRIVILEGES` without
  `IN SCHEMA`). Only schema-scoped rules are read, because a schema-scoped
  declarative source cannot express the others.

Types: enums, composite types and domains are supported. Other kinds of type
are not.

## Planned, but not warned about

- Adding a column whose default is volatile (for example `clock_timestamp()`)
  rewrites the table. The plan cannot tell a volatile default from a constant
  one and carries no hazard for it. Only a stored generated column carries the
  rewrite hazard on add.
- A plan is applied statement by statement, outside one transaction (a
  concurrent index build cannot run in one). If a statement fails, the earlier
  ones stay applied; plan again to see what is left.
- The command line does not hold an advisory lock. Two runs against one
  database at the same time are the caller's to prevent.
