# pg-schema-diff
[![run_tests](https://github.com/stripe/pg-schema-diff/actions/workflows/run-tests.yaml/badge.svg)](https://github.com/stripe/pg-schema-diff/actions/workflows/run-tests.yaml)
[![Go Report Card](https://goreportcard.com/badge/github.com/stripe/pg-schema-diff)](https://goreportcard.com/report/github.com/stripe/pg-schema-diff)
[![Go Reference](https://pkg.go.dev/badge/github.com/stripe/pg-schema-diff.svg)](https://pkg.go.dev/github.com/stripe/pg-schema-diff)
![GitHub Release](https://img.shields.io/github/v/release/stripe/pg-schema-diff?include_prereleases)

Computes the diff(erences) between Postgres database schemas and generates the SQL required to get your database schema from point A to B with 
minimal downtime & locks. This enables you to take your database and migrate it to any desired schema defined in plain DDL.

## About this fork

This fork (`dilame/pg-schema-diff`) is developed independently of upstream
([stripe/pg-schema-diff](https://github.com/stripe/pg-schema-diff)): upstream
has not been accepting external pull requests, so changes land on this fork's
`main` branch directly. `main` tracks upstream and carries the following
feature areas on top of it:

- User-defined composite types (including nested and array dependencies) and
  user-defined domains, with drop-and-recreate of dependent routines
- `COMMENT ON` support for tables, views, materialized views, columns,
  routines, types, and domains
- Privilege diffs (`GRANT`/`REVOKE`) for tables, views, materialized views,
  columns, schemas, routines, sequences, types and domains, and default
  privileges; object ownership drift detection (`OWNER TO`). A new object's ACL
  is compared with the class default and the default privileges its schema
  grants to the role the plan applies as (a rule scoped with `FOR ROLE` to
  another role does not apply), so a REVOKE that the target declares over such
  a grant is part of the plan. A sequence's privileges are planned for
  standalone, serial-owned and identity-owned sequences; an identity-owned
  sequence's definition stays with its column
- In-place replacement of views (`CREATE OR REPLACE VIEW`) when output columns
  stay compatible, including re-creation of dependent views and ordering
  around the relations and functions the definition reads
- A table, a view or a materialized view that becomes another of the three under
  its old name: the old relation is dropped first, and the views and
  `BEGIN ATOMIC` functions that keep reading the name are re-created around it.
  Dropping a table this way carries the `DELETES_DATA` hazard, like any other
  drop of a table; its rows are not moved into the new relation
- Re-creation of materialized views that come back populated and with their
  indexes, including plan validation of the populated state
- Generated columns in the schema model, plan generation and validation:
  `GENERATED ALWAYS AS … STORED` and PostgreSQL 18 `VIRTUAL`. A changed
  expression is planned in place, `ALTER COLUMN … SET EXPRESSION`, before a
  `NOT NULL` or a check constraint that needs the new values and after dropping
  one that needs the old. PostgreSQL rewrites the table for a stored column and
  rebuilds its indexes in the same statement, so a unique index of that table that
  the plan drops or replaces is dropped before it; a replaced one is missing until
  the new one is built. The column's statistics are collected again after it. Where PostgreSQL cannot do it in
  place, the plan is refused (see [Unsupported migrations](#unsupported-migrations))
- Plan validation applies the plan to a copy of the current schema and compares
  the result with the target schema as it was read from its source. The generator
  has no part in the comparison, so a difference it has no statement for, or loses
  when it creates an object, fails the plan. Left out are the order of a table's
  columns, unless the plan respects it; how the default of an added column is
  stored for the rows that were there before it; whether an index is invalid;
  privileges, whose statements validation does not run; and the printed text of a
  function or a view, whose canonical form is compared. Validation sees only what
  the schema model holds (see [What a plan does not see](#what-a-plan-does-not-see))
- Drop-and-recreate of functions whose signature or `BEGIN ATOMIC` body is
  affected by a change (changed result type, a parameter that lost its default,
  altered referenced columns, recreated composite types or domains), or whose
  body reads a re-created view or materialized view, with dependent object
  re-creation. A default that is added, or whose value changes, is replaced in
  place (see the exception in [Unsupported migrations](#unsupported-migrations))
- SQL-standard function bodies (`BEGIN ATOMIC`), canonical function and view
  definition comparison
- Routine bodies that name what the same plan creates. PostgreSQL checks a
  routine's body at `CREATE` (`check_function_bodies`): a PL/pgSQL body's
  variable types, `%TYPE` and `%ROWTYPE`, and every relation and type a
  string-body SQL routine's queries name, must exist, and none of these
  references is recorded where the plan can order by it. A plan that creates,
  replaces or re-creates a routine therefore turns the check off with
  `SET check_function_bodies = off` right before the first such statement and
  `RESET`s it right after the last, as `pg_dump` does; these two statements are
  part of the plan and are applied with it. Plan validation then checks the body
  of every routine the plan creates with the check on, by calling its language's
  validator once the whole plan has run, so a body that names something the
  migrated schema does not have fails the plan. This is the only place the
  bodies are checked: with plan validation disabled
  (`--disable-plan-validation`), a wrong body is checked nowhere. A `BEGIN ATOMIC` body is checked
  at `CREATE` whatever the setting and is ordered after what it reads
- Schema-qualified object support, table persistence drift, ordering fixes
  (routines after signature relations, a composite type ordered against the
  tables, functions and procedures that use it and the relations whose row
  types its attributes use — a table uses a type when PostgreSQL records it
  (`pg_depend`) for one of its columns, constraints, column defaults,
  generation expressions, indexes, policies or triggers, and no other table is
  ordered against the type, a table after the functions its column defaults
  call, a domain after the domains its base type and its check constraints
  name — a check names a domain when PostgreSQL records it for that
  constraint, as a `::regtype` constant does — and dropped before them, a
  policy's drop or change before the drop of a relation its old
  expression reads and its new one does not, columns added to an existing
  table in the target's physical order, except that a generated column is
  added after the columns it reads). Known limits: a policy that keeps
  reading a relation the plan drops and re-creates is not ordered against that
  relation, and a procedure whose signature or `BEGIN ATOMIC` body names such a
  relation is not re-created around it, so such a plan fails validation at the
  relation's `DROP`; a plan that drops a procedure whose signature names a view
  that becomes a table is refused with a dependency cycle
- Policies ordered by what they name, and nothing ordered by a policy. A
  table's policies are written by one vertex per table, after the table's own
  statements and after every function and relation their expressions name; no
  other statement waits for it except, on an existing table, the drops of the
  table's columns: a table's indexes, constraints and triggers, and a routine
  whose `BEGIN ATOMIC` body reads the table, are ordered by the table, not by
  its policies. A changed policy is changed whole there: either one
  `ALTER POLICY`, or, when `ALTER POLICY` cannot express the change (its
  command, permissive or restrictive), its `DROP POLICY` immediately followed
  by its `CREATE POLICY`. On an existing table this runs after the columns the
  new expression reads are added and before the columns only the old one reads
  are dropped, so a policy that stops reading a dropped column is altered, not
  re-created. A policy re-created around a function the plan drops and creates
  again is dropped before that function and created by the same vertex, and
  enabling and forcing RLS on an existing table run after every policy that
  vertex creates. Exception: a re-created policy whose old expression reads a
  column whose type the plan changes is dropped among the table's statements,
  before the type change PostgreSQL refuses while the policy exists, and
  created by the policy vertex after them
- Table check constraints that call functions. Such a constraint is added (`NOT VALID`, then
  `VALIDATE` on an existing table) after its table's own statements and after every function it
  calls is created or replaced, and is dropped before a function it calls is dropped. A changed
  constraint is changed whole there: its `DROP CONSTRAINT` is immediately followed by its
  `ADD CONSTRAINT`, before the table's column drops. Exception: a changed constraint whose old
  expression calls a function the plan drops, or reads a column whose type the plan changes, is
  dropped before that. When a function that a kept constraint calls, directly or through a
  `BEGIN ATOMIC` body, is replaced, the constraint stays and the plan carries a `CORRECTNESS`
  hazard: PostgreSQL does not recheck the stored rows against the new definition. The hazard covers
  table check constraints only. The plan does not warn when the replaced function is called by a
  domain's check constraint, an index or a stored generated column, although PostgreSQL neither
  rechecks nor recomputes the stored values there either. Nor does it warn of a constraint reached
  only through a body PostgreSQL does not record (a string body, PL/pgSQL)
- `VALIDATE CONSTRAINT` reads every row of the table and has the default statement timeout of three
  seconds. For a large table, raise it with
  `--statement-timeout-modifier 'pattern="VALIDATE CONSTRAINT" timeout=20m'`. A validation that
  times out leaves the constraint in place as `NOT VALID`, and the next plan validates it
- Expressions that parse back into the object they were read from.
  PostgreSQL stores a row comparison `ROW(…) IS DISTINCT FROM ROW(…)` and an
  `IN`, `NOT IN` or row `IN` list whose items read columns as a chain of `OR`s
  (for `NOT IN`, `AND`s) nested to the left, which the deparser prints with
  every parenthesis and the grammar flattens when the printed text is parsed.
  Every object a plan creates from printed text — a trigger's `WHEN`, a table's
  and a domain's check constraint, an index's expressions and predicate, a
  policy's `USING` and `WITH CHECK`, a column's default and generation
  expression, a domain's default, a function's or procedure's parameter
  defaults and `BEGIN ATOMIC` body, and a view's and a materialized view's
  query — prints the first operand of every `OR` (`AND`) that is itself an `OR`
  (`AND`) with `::boolean`, which the grammar does not flatten and PostgreSQL
  drops when it stores the expression, so the created object holds exactly the
  target's expression and the next plan is empty. This is the one list of the
  kinds read this way; a new kind read from the deparser joins it. A view's
  query is read without pretty-printing (`pg_get_viewdef(…, false)`), because
  the pretty form prints such a chain without its parentheses
- Table storage parameters (`pg_class.reloptions`): a new table's `CREATE TABLE`
  carries its `WITH (...)`, a changed parameter is planned as
  `ALTER TABLE ... SET/RESET`, and plan validation compares them

The populated state of a materialized view (`pg_class.relispopulated`) is part
of the schema and of the schema hash used for drift detection: a view that was
populated and has become empty is drift, not an unchanged schema.

A plan that adds or re-creates a materialized view which is populated in the
target schema runs `REFRESH MATERIALIZED VIEW` as the role applying the plan,
before the view's owner changes. That role must be able to read every relation
the view's query reads; if it cannot, the plan fails at the refresh with
PostgreSQL's `permission denied for table …`.

The tooling attempts to use native postgres migration operations to perform online migrations and avoid locking wherever possible. Not all migrations will
be lock-free and some might require downtime, but the hazards system will warn you ahead of time when that's the case.
Stateful online migration techniques, like shadow tables, aren't yet supported.

### Online index Replacement
Your project's diff:
```
$ git diff
diff --git a/schema/schema.sql b/schema/schema.sql
index cc3a14b..cf4b32d 100644
--- a/schema/schema.sql
+++ b/schema/schema.sql
@@ -2,5 +2,5 @@ CREATE TABLE foobar(
  	created_at timestamp,
 	message text
 );
-CREATE INDEX message_idx ON foobar(message);
+CREATE INDEX message_idx ON foobar(message, created_at);
```
The generated plan (*queries using `message_idx` will always have an index backing them, even while the new index is being built*):
```
$ pg-schema-diff plan --from-dsn "postgres://postgres:postgres@localhost:5432/postgres" --to-dir ./schema
/*
Statement 0
*/
SET SESSION statement_timeout = 3000;
SET SESSION lock_timeout = 3000;
ALTER INDEX "public"."message_idx" RENAME TO "pgschemadiff_tmpidx_message_idx_cWw18w4cQ_i7MKzfy7ek9g";

/*
Statement 1
  - INDEX_BUILD: This might affect database performance. Concurrent index builds require a non-trivial amount of CPU, potentially affecting database performance. They also can take a while but do not lock out writes.
*/
SET SESSION statement_timeout = 1200000;
SET SESSION lock_timeout = 3000;
CREATE INDEX CONCURRENTLY message_idx ON public.foobar USING btree (message, created_at);

/*
Statement 2
  - INDEX_DROPPED: Dropping this index means queries that use this index might perform worse because they will no longer will be able to leverage it.
*/
SET SESSION statement_timeout = 1200000;
SET SESSION lock_timeout = 3000;
DROP INDEX CONCURRENTLY "public"."pgschemadiff_tmpidx_message_idx_cWw18w4cQ_i7MKzfy7ek9g";
```
### Online `NOT NULL` constraint creation
Your project's diff:
```
diff --git a/schema/schema.sql b/schema/schema.sql
index cc3a14b..5a1cec2 100644
--- a/schema/schema.sql
+++ b/schema/schema.sql
@@ -1,5 +1,5 @@
 CREATE TABLE foobar(
- 	created_at timestamp,
+ 	created_at timestamp NOT NULL,
 	message text
 );
 CREATE INDEX message_idx ON foobar(message);
```
The generated plan (*leverages check constraints to eliminate the need for a long-lived access-exclusive lock on the table*):
```
$ pg-schema-diff plan --from-dsn "postgres://postgres:postgres@localhost:5432/postgres" --to-dir ./schema
/*
Statement 0
*/
SET SESSION statement_timeout = 3000;
SET SESSION lock_timeout = 3000;
ALTER TABLE "public"."foobar" ADD CONSTRAINT "pgschemadiff_tmpnn_GimngG1rRkODhKvgjhGfNA" CHECK("created_at" IS NOT NULL) NOT VALID;

/*
Statement 1
*/
SET SESSION statement_timeout = 3000;
SET SESSION lock_timeout = 3000;
ALTER TABLE "public"."foobar" VALIDATE CONSTRAINT "pgschemadiff_tmpnn_GimngG1rRkODhKvgjhGfNA";

/*
Statement 2
*/
SET SESSION statement_timeout = 3000;
SET SESSION lock_timeout = 3000;
ALTER TABLE "public"."foobar" ALTER COLUMN "created_at" SET NOT NULL;

/*
Statement 3
*/
SET SESSION statement_timeout = 3000;
SET SESSION lock_timeout = 3000;
ALTER TABLE "public"."foobar" DROP CONSTRAINT "pgschemadiff_tmpnn_GimngG1rRkODhKvgjhGfNA";
```

# Key features
* Declarative schema migrations
* The use of postgres native operations for zero-downtime migrations wherever possible:
  * Concurrent index builds
  * Online index replacement: If some index is changed, the new version will be built before the old version is dropped, preventing a window where no index is backing queries
  * Online constraint builds: Constraints (check, foreign key) are added as `INVALID` before being validated, eliminating the need
	for a long access-exclusive lock on the table
  * Online `NOT NULL` constraint creation using check constraints to eliminate the need for an access-exclusive lock on the table
  * Prioritized index builds: Building new indexes is always prioritized over deleting old indexes
* A comprehensive set of features to ensure the safety of planned migrations:
  * Operators warned of dangerous operations.
  * Migration plans are validated first against a temporary database exactly as they would be performed against the real database.
# Install
## CLI
Brew:
```bash
brew install pg-schema-diff
```
Go toolchain:
```bash
go install github.com/stripe/pg-schema-diff/cmd/pg-schema-diff@latest
```
## Library
```bash
go get -u github.com/stripe/pg-schema-diff@latest
```
# Using CLI
## 1. Apply schema to fresh database
Create a directory to hold your schema files. Then, generate sql files and place them into a schema dir.
```bash
mkdir schema
echo "CREATE TABLE foobar (id int);" > schema/foobar.sql
echo "CREATE TABLE bar (id varchar(255), message TEXT NOT NULL);" > schema/bar.sql
```

Apply the schema to a fresh database. [The connection string spec can be found here](https://www.postgresql.org/docs/current/libpq-connect.html#LIBPQ-CONNSTRING).
Setting the `PGPASSWORD` env var will override any password set in the connection string and is recommended.
```bash
pg-schema-diff apply --from-dsn "postgres://postgres:postgres@localhost:5432/postgres" --to-dir schema
```

Alternatively, if you have an existing database, you can dump its schema to use as a starting point:
```bash
mkdir -p schema && pg-schema-diff dump --dsn "postgres://postgres:postgres@localhost:5432/postgres" > schema/schema.sql
```

## 2. Updating schema
Update the SQL file(s)
```bash
echo "CREATE INDEX message_idx ON bar(message)" >> schema/bar.sql
```

Apply the schema. Any hazards in the generated plan must be approved
```bash
pg-schema-diff apply --from-dsn "postgres://postgres:postgres@localhost:5432/postgres" --to-dir schema --allow-hazards INDEX_BUILD
```

# Using Library
Docs to use the library can be found [here](https://pkg.go.dev/github.com/stripe/pg-schema-diff). Check out [the CLI](https://github.com/stripe/pg-schema-diff/tree/main/cmd/pg-schema-diff)
for an example implementation with the library

## 1. Generating plan
```go
// The tempDbFactory is used in plan generation to extract the new schema and validate the plan
tempDbFactory, err := tempdb.NewOnInstanceFactory(ctx, func(ctx context.Context, dbName string) (*sql.DB, error) {
	copiedConfig := connConfig.Copy()
	copiedConfig.Database = dbName
	return openDbWithPgxConfig(copiedConfig)
})
if err != nil {
	panic("Generating the TempDbFactory failed")
}
defer tempDbFactory.Close()
// Generate the migration plan
plan, err := diff.Generate(ctx, diff.DBSchemaSource(connPool), diff.DDLSchemaSource(ddl),
	diff.WithTempDbFactory(tempDbFactory),
	diff.WithDataPackNewTables(),
)
if err != nil {
	panic("Generating the plan failed")
}	
```

## 2. Applying plan
We leave plan application up to the user. For example, you might want to take out a session-level advisory lock if you are 
concerned about concurrent migrations on your database. You might also want a second user to approve the plan
before applying it.

Example apply:
```go
for _, stmt := range plan.Statements {
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("SET SESSION statement_timeout = %d", stmt.Timeout.Milliseconds())); err != nil {
		panic(fmt.Sprintf("setting statement timeout: %s", err))
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("SET SESSION lock_timeout = %d", stmt.LockTimeout.Milliseconds())); err != nil {
		panic(fmt.Sprintf("setting lock timeout: %s", err))
	}
	if _, err := conn.ExecContext(ctx, stmt.ToSQL()); err != nil {
		panic(fmt.Sprintf("executing migration statement. the database maybe be in a dirty state: %s: %s", stmt, err))
	}
}
```

# Supported Postgres versions
Supported: 14, 15, 16, 17, 18
Unsupported: <= 13  are not supported. Use at your own risk.

Partitioned tables are explicitly not supported: a plan against a schema that contains a
partitioned table or one of its partitions fails with a "partitioned tables are not supported"
error. The fork does not carry partition support, and its tests check that refusal instead of
partition behaviour.

# Unsupported migrations
An abridged list of unsupported migrations:
- Partitioned tables and their partitions
- Types (Only enums and domains are currently supported)
- Renaming. The diffing library relies on names to identify the old and new versions of a table, index, etc. If you rename
an object, it will be treated as a drop and an add
- A check constraint, a generated column, an index or a domain's check constraint that calls a function the plan drops. A function is dropped when its signature changes or
when it has to be re-created (a changed result type or a removed parameter default, for instance), and PostgreSQL refuses the drop while anything calls it.
Views, materialized views, SQL-standard function bodies, policies, column defaults and triggers that call it are re-created
around it with their grants, owners, comments and other state. The four above are deliberately not:
re-adding a constraint validates every row of its table (a domain's, of every table that uses the domain), re-creating a
generated column rewrites its table, and rebuilding an index takes as long as the table is large and
leaves queries without it in between. The plan fails instead, naming the function and the object.
A check constraint that the plan drops, or changes to stop calling the function, does not block it.
- A generated column whose expression changes and that `SET EXPRESSION` cannot change: on PostgreSQL 16 and earlier, and
a virtual column of a table that has a check constraint before the plan. The same goes for a generated column whose type
changes, and for a column that becomes generated, stops being generated, or changes between stored and virtual. The plan
fails and names the column: re-creating it would take every index, constraint, view, routine, policy and grant on it along. PostgreSQL also
refuses to change a virtual column of a table in a publication; the plan does not see publications, so that fails when the
plan is applied
- A procedure around a function the plan drops. A procedure whose `BEGIN ATOMIC` body or parameter default calls the
function is not re-created, so the plan fails validation at the `DROP FUNCTION`
- Removing the default of a procedure's parameter. The procedure is planned as a `CREATE OR REPLACE`, which PostgreSQL
refuses, so the plan fails validation
- Changing the type of the default of a polymorphic function parameter, for instance `x anyelement DEFAULT 1` to
`DEFAULT 'a'::text`. The function is planned as a `CREATE OR REPLACE`, which PostgreSQL refuses, so the plan fails validation
- An identity column whose sequence has a name of its own (`SEQUENCE NAME`). The plan does not name the sequence, so it fails
validation

# What a plan does not see
The schema model does not hold the following, so neither the plan nor its validation reports a difference in them. Compare
them by other means.

Planned as something else, and accepted:
- An `EXCLUDE` constraint. Only its index is planned, as an ordinary index that enforces nothing
- A check constraint that is `NOT ENFORCED`. It is planned as `NOT VALID`, which PostgreSQL enforces for new rows

Left out of the plan:
- Extended statistics (`CREATE STATISTICS`)
- A column's `STORAGE`, `COMPRESSION` and statistics target (`SET STATISTICS`)
- Rules (`CREATE RULE`)
- Aggregates
- The default of a view's column
- A comment on a domain's constraint
- Publications

# Contributing
This project is in its early stages. We appreciate all the feature/bug requests we receive, but we have limited cycles
to review direct code contributions at this time. See [Contributing](CONTRIBUTING.md) to learn more.
