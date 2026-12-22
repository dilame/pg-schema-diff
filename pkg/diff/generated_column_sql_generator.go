package diff

import (
	"fmt"

	"github.com/stripe/pg-schema-diff/internal/schema"
)

// setExpressionMinServerVersion is the first server that has ALTER COLUMN ... SET EXPRESSION.
const setExpressionMinServerVersion = 170000

// changesGenerationExpression reports whether old and new are the same kind of generated column with
// another expression.
func changesGenerationExpression(old, new schema.Column) bool {
	return old.GeneratedColumnType != "" &&
		old.GeneratedColumnType == new.GeneratedColumnType &&
		old.GenerationExpression != new.GenerationExpression
}

// expressionChangedColumns returns the columns, as the target declares them, whose generation
// expression the plan changes.
func expressionChangedColumns(diff tableDiff) []schema.Column {
	var columns []schema.Column
	for _, d := range diff.columnsDiff.alters {
		if changesGenerationExpression(d.old, d.new) {
			columns = append(columns, d.new)
		}
	}
	return columns
}

// setExpressionStatement changes the expression of a generated column in place. PostgreSQL rebuilds
// the column's indexes and rechecks its constraints itself, and views, policies, routines and grants
// stay as they are.
//
// Where PostgreSQL cannot do that, the plan fails and names the column. Dropping the column and adding
// it again would take every object that reads it, its grants and its place in the table with it, so a
// plan does not slip that in behind a changed expression.
func (csg *columnSQLVertexGenerator) setExpressionStatement(column schema.Column) (Statement, error) {
	refuse := func(reason string) (Statement, error) {
		return Statement{}, fmt.Errorf("changing the generation expression of column %s of table %s: %s, "+
			"and a plan does not re-create the column with everything that depends on it: %w",
			schema.EscapeIdentifier(column.Name), csg.tableName.GetFQEscapedName(), reason, ErrNotImplemented)
	}
	if csg.serverVersionNum < setExpressionMinServerVersion {
		return refuse("SET EXPRESSION needs PostgreSQL 17 or later")
	}
	isVirtual := column.GeneratedColumnType == schema.GeneratedColumnTypeVirtual
	if isVirtual && csg.hasCheckConstraint {
		return refuse("PostgreSQL does not support SET EXPRESSION for a virtual column of a table with a check constraint")
	}

	stmt := Statement{
		DDL:         fmt.Sprintf("%s SET EXPRESSION AS (%s)", csg.alterColumnPrefix(column), column.GenerationExpression),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
	}
	switch {
	case !isVirtual:
		stmt.Hazards = []MigrationHazard{{
			Type: MigrationHazardTypeAcquiresAccessExclusiveLock,
			Message: "This will completely lock the table while every row is re-written with the new value " +
				"and the column's indexes are rebuilt. The duration scales with the size of your data.",
		}}
	case !column.IsNullable:
		stmt.Hazards = []MigrationHazard{{
			Type: MigrationHazardTypeAcquiresAccessExclusiveLock,
			Message: "This will completely lock the table while every row is read to check that the new " +
				"expression is not null. The duration scales with the size of your data.",
		}}
	}
	return stmt, nil
}
