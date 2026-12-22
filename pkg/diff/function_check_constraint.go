package diff

import (
	"fmt"

	"github.com/stripe/pg-schema-diff/internal/schema"
)

// A check constraint that calls a function has vertices of its own, the way a table's policies do
// (see tablePoliciesSQLVertexGenerator), because the function may need the table: a function that
// takes the table's row is created after the table and dropped before it, so a constraint that calls
// it can be neither added nor dropped among the table's own statements. A constraint that calls no
// function stays among them.
//
// The vertex that adds or validates the constraint runs after the table's own statements and after
// every function the constraint calls is created or replaced, so the rows are validated by the new
// body. The vertex that drops it runs before both.

func callsFunction(con schema.CheckConstraint) bool {
	return len(con.DependsOnFunctions) > 0
}

// splitFunctionCheckConstraints separates the constraints that call a function from the ones that
// belong to the table's own statements.
func splitFunctionCheckConstraints(
	diffs listDiff[schema.CheckConstraint, checkConstraintDiff],
) (own, callingFunctions listDiff[schema.CheckConstraint, checkConstraintDiff]) {
	for _, con := range diffs.adds {
		if callsFunction(con) {
			callingFunctions.adds = append(callingFunctions.adds, con)
		} else {
			own.adds = append(own.adds, con)
		}
	}
	for _, con := range diffs.deletes {
		if callsFunction(con) {
			callingFunctions.deletes = append(callingFunctions.deletes, con)
		} else {
			own.deletes = append(own.deletes, con)
		}
	}
	for _, d := range diffs.alters {
		if callsFunction(d.new) {
			callingFunctions.alters = append(callingFunctions.alters, d)
		} else {
			own.alters = append(own.alters, d)
		}
	}
	return own, callingFunctions
}

func buildFunctionCheckConstraintVertexId(table schema.SchemaQualifiedName, con schema.CheckConstraint, d diffType) sqlVertexId {
	return buildSchemaObjVertexId("function_check_constraint",
		fmt.Sprintf("%s.%s", table.GetFQEscapedName(), schema.EscapeIdentifier(con.Name)), d)
}

// functionCheckConstraintsPartialGraph emits the vertices of every check constraint that calls a
// function.
func functionCheckConstraintsPartialGraph(
	tableDiffs listDiff[schema.Table, tableDiff],
	droppedFunctions map[string]bool,
) (partialSQLGraph, error) {
	var graph partialSQLGraph
	add := func(table schema.SchemaQualifiedName, con schema.CheckConstraint, stmts []Statement) {
		id := buildFunctionCheckConstraintVertexId(table, con, diffTypeAddAlter)
		// Validating the constraint runs the function, and what the body of a function that is not
		// SQL-standard uses is not recorded. Running the vertex late leaves that in place first.
		graph.vertices = append(graph.vertices, sqlVertex{id: id, priority: sqlPriorityLater, statements: stmts})
		graph.dependencies = append(graph.dependencies,
			mustRun(id).after(buildTableVertexId(table, diffTypeAddAlter)),
			mustRun(id).after(buildFunctionCheckConstraintVertexId(table, con, diffTypeDelete)))
		for _, f := range con.DependsOnFunctions {
			graph.dependencies = append(graph.dependencies, mustRun(id).after(buildFunctionVertexId(f, diffTypeAddAlter)))
		}
	}
	drop := func(table schema.SchemaQualifiedName, con schema.CheckConstraint, before sqlVertexId) error {
		stmts, err := (&checkConstraintSQLVertexGenerator{tableName: table}).Delete(con)
		if err != nil {
			return fmt.Errorf("generating delete statements for check constraint %s: %w", con.Name, err)
		}
		id := buildFunctionCheckConstraintVertexId(table, con, diffTypeDelete)
		graph.vertices = append(graph.vertices, sqlVertex{id: id, priority: sqlPrioritySooner, statements: stmts})
		graph.dependencies = append(graph.dependencies, mustRun(id).before(before))
		for _, f := range con.DependsOnFunctions {
			graph.dependencies = append(graph.dependencies, mustRun(id).before(buildFunctionVertexId(f, diffTypeDelete)))
		}
		return nil
	}

	for _, table := range tableDiffs.adds {
		csg := checkConstraintSQLVertexGenerator{tableName: table.SchemaQualifiedName, isNewTable: true}
		for _, con := range table.CheckConstraints {
			if !callsFunction(con) {
				continue
			}
			stmts, err := csg.Add(con)
			if err != nil {
				return partialSQLGraph{}, fmt.Errorf("generating add statements for check constraint %s: %w", con.Name, err)
			}
			// Remove hazards from statements since the table is brand new
			add(table.SchemaQualifiedName, con, stripMigrationHazards(stmts...))
		}
	}
	for _, table := range tableDiffs.deletes {
		for _, con := range table.CheckConstraints {
			// The table's own drop takes the constraint with it, unless the function goes too.
			if !callsAnyFunction(con.DependsOnFunctions, droppedFunctions) {
				continue
			}
			if err := drop(table.SchemaQualifiedName, con, buildTableVertexId(table.SchemaQualifiedName, diffTypeDelete)); err != nil {
				return partialSQLGraph{}, err
			}
		}
	}
	for _, td := range tableDiffs.alters {
		table := td.new.SchemaQualifiedName
		csg := checkConstraintSQLVertexGenerator{tableName: table}
		_, constraints := splitFunctionCheckConstraints(td.checkConstraintDiff)
		for _, con := range constraints.adds {
			stmts, err := csg.Add(con)
			if err != nil {
				return partialSQLGraph{}, fmt.Errorf("generating add statements for check constraint %s: %w", con.Name, err)
			}
			add(table, con, stmts)
		}
		for _, con := range constraints.deletes {
			if err := drop(table, con, buildTableVertexId(table, diffTypeAddAlter)); err != nil {
				return partialSQLGraph{}, err
			}
		}
		for _, d := range constraints.alters {
			stmts, err := csg.Alter(d)
			if err != nil {
				return partialSQLGraph{}, fmt.Errorf("generating alter statements for check constraint %s: %w", d.new.Name, err)
			}
			if len(stmts) > 0 {
				add(table, d.new, stmts)
			}
		}
	}
	return graph, nil
}

// keptCheckConstraintsByFunction maps the name of every function a check constraint calls, directly
// or through the SQL-standard bodies of others, to the constraints the plan keeps without validating
// their rows.
func keptCheckConstraintsByFunction(tableDiffs listDiff[schema.Table, tableDiff], functions []schema.Function) map[string][]string {
	functionsByName := buildSchemaObjByNameMap(functions)
	kept := make(map[string][]string)
	for _, td := range tableDiffs.alters {
		for _, d := range td.checkConstraintDiff.alters {
			if d.new.IsValid && !d.old.IsValid {
				continue
			}
			constraint := fmt.Sprintf("%s on table %s", schema.EscapeIdentifier(d.new.Name), td.new.GetFQEscapedName())
			reached := make(map[string]bool)
			next := d.new.DependsOnFunctions
			for len(next) > 0 {
				name := next[0].GetName()
				next = next[1:]
				if reached[name] {
					continue
				}
				reached[name] = true
				kept[name] = append(kept[name], constraint)
				next = append(next[:len(next):len(next)], functionsByName[name].DependsOnFunctions...)
			}
		}
	}
	return kept
}
