package diff

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/go-cmp/cmp"
	"github.com/stripe/pg-schema-diff/internal/schema"
)

var (
	migrationHazardRLSEnabled = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Enabling RLS on a table could cause queries to fail if not correctly configured.",
	}
	migrationHazardRLSDisabled = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Disabling RLS on a table could allow unauthorized access to data.",
	}
	migrationHazardRLSForced = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Forcing RLS on a table could cause queries to fail if not correctly configured.",
	}
	migrationHazardRLSUnforced = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Disabling forcing RLS on a table could allow unauthorized access to data.",
	}

	migrationHazardPermissivePolicyAdded = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Adding a permissive policy could allow unauthorized access to data.",
	}
	migrationHazardPermissivePolicyRemoved = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Removing a permissive policy could cause queries to fail if not correctly configured.",
	}

	migrationHazardRestrictivePolicyAdded = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Adding a restrictive policy could cause queries to fail if not correctly configured.",
	}
	migrationHazardRestrictivePolicyRemoved = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Removing a restrictive policy could allow unauthorized access to data.",
	}

	migrationHazardPolicyAltered = MigrationHazard{
		Type:    MigrationHazardTypeAuthzUpdate,
		Message: "Altering a policy could cause queries to fail if not correctly configured or allow unauthorized access to data.",
	}
)

// When building/altering RLS policies, we must maintain the following order:
// 1. Create/alter table such that all necessary columns exist
// 2. Create/alter policies
// 3. Enable RLS -- This MUST be done last
//
// If not done in this order, we may create an outtage for a user's queries where RLS rejects their queries because
// the policy allowing them hasn't been created yet. The same is true for disabling RLS, but in the reverse order. RLS
// must be disabled before policies are dropped.
//
// Another quirk of policies: Policies on partitions must be dropped before the base table is altered, otherwise
// the SQL could fail because, e.g., the policy references a column that no longer exists.

func enableRLSForTable(t schema.Table) Statement {
	return Statement{
		DDL:         fmt.Sprintf("%s ENABLE ROW LEVEL SECURITY", alterTablePrefix(t.SchemaQualifiedName)),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
		Hazards:     []MigrationHazard{migrationHazardRLSEnabled},
	}
}

func disableRLSForTable(t schema.Table) Statement {
	return Statement{
		DDL:         fmt.Sprintf("%s DISABLE ROW LEVEL SECURITY", alterTablePrefix(t.SchemaQualifiedName)),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
		Hazards:     []MigrationHazard{migrationHazardRLSDisabled},
	}
}

func forceRLSForTable(t schema.Table) Statement {
	return Statement{
		DDL:         fmt.Sprintf("%s FORCE ROW LEVEL SECURITY", alterTablePrefix(t.SchemaQualifiedName)),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
		Hazards:     []MigrationHazard{migrationHazardRLSForced},
	}

}

func unforceRLSForTable(t schema.Table) Statement {
	return Statement{
		DDL:         fmt.Sprintf("%s NO FORCE ROW LEVEL SECURITY", alterTablePrefix(t.SchemaQualifiedName)),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
		Hazards:     []MigrationHazard{migrationHazardRLSUnforced},
	}
}

// escapeRoleNames escapes role names for use in SQL policy statements.
// PUBLIC is a SQL keyword (not an identifier) and must not be quoted.
func escapeRoleNames(roles []string) []string {
	escaped := make([]string, len(roles))
	for i, role := range roles {
		if role == "PUBLIC" {
			escaped[i] = role
		} else {
			escaped[i] = schema.EscapeIdentifier(role)
		}
	}
	return escaped
}

type policyDiff struct {
	oldAndNew[schema.Policy]
}

// buildPolicyDiffs diffs a table's policies. newTableColumnsByName is the table's columns in the
// new schema.
//
// A policy whose old expression reads a column the table drops is re-created rather than altered:
// its DROP is one of the table's own statements and runs before the column's, while its CREATE is
// emitted with the table's other policy statements, after the table's statements (see
// tablePoliciesSQLVertexGenerator). An ALTER POLICY would have to run between the table's column
// additions and its column drops, inside the table's statements, and so would order the whole
// table after every function and relation the new expression names.
func buildPolicyDiffs(psg sqlVertexGenerator[schema.Policy, policyDiff], old, new []schema.Policy, newTableColumnsByName map[string]schema.Column) (listDiff[schema.Policy, policyDiff], error) {
	return diffLists(old, new, func(old, new schema.Policy, _, _ int) (_ policyDiff, requiresRecreate bool, _ error) {
		diff := policyDiff{
			oldAndNew: oldAndNew[schema.Policy]{
				old: old, new: new,
			},
		}

		for _, column := range old.Columns {
			if _, kept := newTableColumnsByName[column]; !kept {
				return diff, true, nil
			}
		}

		if _, err := psg.Alter(diff); err != nil {
			if errors.Is(err, ErrNotImplemented) {
				// If we can't generate the alter SQL, we'll have to recreate the policy.
				return diff, true, nil
			}
			return policyDiff{}, false, fmt.Errorf("generating alter SQL: %w", err)
		}

		return diff, false, nil
	})
}

type policySQLVertexGenerator struct {
	table                  schema.Table
	oldTable               *schema.Table
	oldSchemaColumnsByName map[string]schema.Column
}

func newPolicySQLVertexGenerator(oldTable *schema.Table, table schema.Table) (sqlVertexGenerator[schema.Policy, policyDiff], error) {
	var oldSchemaColumnsByName map[string]schema.Column
	if oldTable != nil {
		if oldTable.SchemaQualifiedName != table.SchemaQualifiedName {
			return nil, fmt.Errorf("old and new tables must have the same schema-qualified name. new=%s, old=%s", table.GetFQEscapedName(), oldTable.GetFQEscapedName())
		}
		oldSchemaColumnsByName = buildSchemaObjByNameMap(oldTable.Columns)
	}

	return legacyToNewSqlVertexGenerator[schema.Policy, policyDiff](&policySQLVertexGenerator{
		table:                  table,
		oldTable:               oldTable,
		oldSchemaColumnsByName: oldSchemaColumnsByName,
	}), nil
}

func (psg *policySQLVertexGenerator) Add(p schema.Policy) ([]Statement, error) {
	sb := strings.Builder{}
	sb.WriteString(fmt.Sprintf("CREATE POLICY %s ON %s", p.EscapedName, psg.table.GetFQEscapedName()))

	typeModifier := "RESTRICTIVE"
	if p.IsPermissive {
		typeModifier = "PERMISSIVE"
	}
	sb.WriteString(fmt.Sprintf("\n\tAS %s", typeModifier))

	cmdSQL, err := policyCharToSQL(p.Cmd)
	if err != nil {
		return nil, err
	}
	sb.WriteString(fmt.Sprintf("\n\tFOR %s", cmdSQL))

	sb.WriteString(fmt.Sprintf("\n\tTO %s", strings.Join(escapeRoleNames(p.AppliesTo), ", ")))

	if p.UsingExpression != "" {
		sb.WriteString(fmt.Sprintf("\n\tUSING (%s)", p.UsingExpression))
	}
	if p.CheckExpression != "" {
		sb.WriteString(fmt.Sprintf("\n\tWITH CHECK (%s)", p.CheckExpression))
	}

	hazard := migrationHazardRestrictivePolicyAdded
	if p.IsPermissive {
		hazard = migrationHazardPermissivePolicyAdded
	}

	stmts := []Statement{{
		DDL:         sb.String(),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
		Hazards:     []MigrationHazard{hazard},
	}}
	stmts = append(stmts, commentDDLForAdd(commentTargetPolicy(p.EscapedName, psg.table.SchemaQualifiedName), p.Description)...)
	return stmts, nil
}

func policyCharToSQL(c schema.PolicyCmd) (string, error) {
	switch c {
	case schema.SelectPolicyCmd:
		return "SELECT", nil
	case schema.InsertPolicyCmd:
		return "INSERT", nil
	case schema.UpdatePolicyCmd:
		return "UPDATE", nil
	case schema.DeletePolicyCmd:
		return "DELETE", nil
	case schema.AllPolicyCmd:
		return "ALL", nil
	default:
		return "", fmt.Errorf("unknown policy command: %v", c)
	}
}

func (psg *policySQLVertexGenerator) Delete(p schema.Policy) ([]Statement, error) {
	hazard := migrationHazardRestrictivePolicyRemoved
	if p.IsPermissive {
		hazard = migrationHazardPermissivePolicyRemoved
	}
	return []Statement{{
		DDL:         fmt.Sprintf("DROP POLICY %s ON %s", p.EscapedName, psg.table.GetFQEscapedName()),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
		Hazards:     []MigrationHazard{hazard},
	}}, nil
}

func (psg *policySQLVertexGenerator) Alter(diff policyDiff) ([]Statement, error) {
	oldCopy := diff.old
	// Mask Description: a comment-only diff is altered via an explicit COMMENT statement
	// emitted at the end. Without masking it would trip the unsupported-diff check below.
	oldCopy.Description = diff.new.Description

	// alterPolicyParts represents the set of strings to include in the ALTER POLICY ... ON TABLE ... statement
	var alterPolicyParts []string

	if !cmp.Equal(oldCopy.AppliesTo, diff.new.AppliesTo) {
		alterPolicyParts = append(alterPolicyParts, fmt.Sprintf("TO %s", strings.Join(escapeRoleNames(diff.new.AppliesTo), ", ")))
		oldCopy.AppliesTo = diff.new.AppliesTo
	}

	if oldCopy.UsingExpression != diff.new.UsingExpression && diff.new.UsingExpression != "" {
		// Weirdly, you can't actually drop a "USING EXPRESSION" clause from an ALL policy even though you
		// can have an ALL policy with only a check expression.
		alterPolicyParts = append(alterPolicyParts, fmt.Sprintf("USING (%s)", diff.new.UsingExpression))
		oldCopy.UsingExpression = diff.new.UsingExpression
	}

	if oldCopy.CheckExpression != diff.new.CheckExpression && diff.new.CheckExpression != "" {
		// Same quirk as above with ALL policies.
		alterPolicyParts = append(alterPolicyParts, fmt.Sprintf("WITH CHECK (%s)", diff.new.CheckExpression))
		oldCopy.CheckExpression = diff.new.CheckExpression
	}
	oldCopy.Columns = diff.new.Columns

	if d := cmp.Diff(oldCopy, diff.new); d != "" {
		return nil, fmt.Errorf("unsupported diff %s: %w", d, ErrNotImplemented)
	}

	commentStmts := commentDDLForAlter(commentTargetPolicy(diff.new.EscapedName, psg.table.SchemaQualifiedName), diff.old.Description, diff.new.Description)

	if len(alterPolicyParts) == 0 {
		// No structural diff — return the comment-only diff (possibly empty).
		return commentStmts, nil
	}

	sb := strings.Builder{}
	sb.WriteString(fmt.Sprintf("ALTER POLICY %s ON %s\n\t", diff.new.EscapedName, psg.table.GetFQEscapedName()))
	sb.WriteString(strings.Join(alterPolicyParts, "\n\t"))

	stmts := []Statement{{
		DDL:         sb.String(),
		Timeout:     statementTimeoutDefault,
		LockTimeout: lockTimeoutDefault,
		Hazards:     []MigrationHazard{migrationHazardPolicyAltered},
	}}
	stmts = append(stmts, commentStmts...)
	return stmts, nil
}

func (psg *policySQLVertexGenerator) GetSQLVertexId(p schema.Policy, diffType diffType) sqlVertexId {
	return buildPolicyVertexId(psg.table.SchemaQualifiedName, p.EscapedName, diffType)
}

func buildPolicyVertexId(owningTable schema.SchemaQualifiedName, policyEscapedName string, diffType diffType) sqlVertexId {
	return buildSchemaObjVertexId("policy", fmt.Sprintf("%s.%s", owningTable.GetFQEscapedName(), policyEscapedName), diffType)
}

// tablePoliciesSQLVertexGenerator emits the CREATE POLICY and ALTER POLICY statements of a table
// as one vertex per table, separate from the table's own vertex. The vertex runs after the table's
// statements and after every function and relation those policies name, and no other vertex runs
// after it: nothing in a schema depends on a policy.
//
// A policy expression can call a function whose SQL-standard body reads the policy's table. The
// real order is table → function → policy, which is acyclic, but a policy emitted inside the
// table's vertex makes it table → function (the policy calls it) and function → table (its body
// reads the table), which the topological sort rejects as a cycle. Everything ordered after the
// table — its indexes, foreign keys, triggers, the routines that read it — would likewise be held
// behind what the policy names.
//
// A policy's DROP stays among the table's own statements: it has to run before the table drops a
// column the policy reads, and it needs nothing the plan creates. A policy that cannot be altered
// after the table's statements is re-created instead (see buildPolicyDiffs).
type tablePoliciesSQLVertexGenerator struct {
	// droppedRelationsByName are the relations the plan drops (see buildDroppedRelationsByName).
	droppedRelationsByName map[string]bool
}

func newTablePoliciesSQLVertexGenerator(droppedRelationsByName map[string]bool) *tablePoliciesSQLVertexGenerator {
	return &tablePoliciesSQLVertexGenerator{droppedRelationsByName: droppedRelationsByName}
}

// AddAll returns the policy vertex of every table the plan creates that has policies. RLS is
// enabled in the table's own vertex, before its policies exist, which is harmless on a table that
// has just been created.
func (g *tablePoliciesSQLVertexGenerator) AddAll(tables []schema.Table) (partialSQLGraph, error) {
	var graph partialSQLGraph
	for _, table := range tables {
		policyGenerator, err := newPolicySQLVertexGenerator(nil, table)
		if err != nil {
			return partialSQLGraph{}, fmt.Errorf("creating policy sql vertex generator: %w", err)
		}
		var stmts []Statement
		for _, policy := range table.Policies {
			addPolicyPartialGraph, err := policyGenerator.Add(policy)
			if err != nil {
				return partialSQLGraph{}, fmt.Errorf("generating add policy statements for policy %s: %w", policy.EscapedName, err)
			}
			// Remove hazards from statements since the table is brand new
			stmts = append(stmts, stripMigrationHazards(addPolicyPartialGraph.statements()...)...)
		}
		graph = concatPartialGraphs(graph, g.vertex(table, table.Policies, stmts))
	}
	return graph, nil
}

// AlterAll returns, for every table the plan keeps, the vertex that creates and alters its
// policies and then enables and forces RLS, so that RLS never applies before the policies that
// admit the table's readers exist. It also orders the table's own vertex, which drops policies,
// and the policy vertex, which alters them, before the drop of every relation the old expression
// reads and the new one does not.
func (g *tablePoliciesSQLVertexGenerator) AlterAll(diffs []tableDiff) (partialSQLGraph, error) {
	var graph partialSQLGraph
	for _, diff := range diffs {
		oldTable := diff.old
		policyGenerator, err := newPolicySQLVertexGenerator(&oldTable, diff.new)
		if err != nil {
			return partialSQLGraph{}, fmt.Errorf("creating policy sql vertex generator: %w", err)
		}

		var stmts []Statement
		var written []schema.Policy
		for _, policy := range diff.policiesDiff.adds {
			addPolicyPartialGraph, err := policyGenerator.Add(policy)
			if err != nil {
				return partialSQLGraph{}, fmt.Errorf("generating add policy statements for policy %s: %w", policy.EscapedName, err)
			}
			stmts = append(stmts, addPolicyPartialGraph.statements()...)
			written = append(written, policy)
		}
		for _, policyDiff := range diff.policiesDiff.alters {
			alterPolicyPartialGraph, err := policyGenerator.Alter(policyDiff)
			if err != nil {
				return partialSQLGraph{}, fmt.Errorf("generating alter policy statements for policy %s: %w", policyDiff.new.EscapedName, err)
			}
			if len(alterPolicyPartialGraph.statements()) == 0 {
				continue
			}
			stmts = append(stmts, alterPolicyPartialGraph.statements()...)
			written = append(written, policyDiff.new)
		}
		if diff.new.RLSEnabled && !diff.old.RLSEnabled {
			stmts = append(stmts, enableRLSForTable(diff.new))
		}
		if diff.new.RLSForced && !diff.old.RLSForced {
			stmts = append(stmts, forceRLSForTable(diff.new))
		}

		if len(stmts) > 0 {
			graph = concatPartialGraphs(graph, g.vertex(diff.new, written, stmts))
		}

		// An altered policy changes in the policy vertex. Every other changed policy is dropped before
		// the table's statements: by the table's own vertex, or by the release of a function it calls
		// (see detachFunctionDependents), which runs before the table's vertex.
		alteredByName := make(map[string]bool)
		for _, policyDiff := range diff.policiesDiff.alters {
			alteredByName[policyDiff.old.GetName()] = true
		}
		newPoliciesByName := buildSchemaObjByNameMap(diff.new.Policies)
		for _, oldPolicy := range diff.old.Policies {
			var newPolicy *schema.Policy
			if p, kept := newPoliciesByName[oldPolicy.GetName()]; kept {
				if cmp.Equal(oldPolicy, p) {
					continue
				}
				newPolicy = &p
			}
			changedBy := buildTableVertexId(diff.new.SchemaQualifiedName, diffTypeAddAlter)
			if alteredByName[oldPolicy.GetName()] {
				changedBy = buildTablePoliciesVertexId(diff.new.SchemaQualifiedName)
			}
			graph.dependencies = append(graph.dependencies, g.stoppedReadingDependencies(changedBy, oldPolicy, newPolicy)...)
		}
	}
	return graph, nil
}

// vertex builds the policy vertex of table: after the table's own statements, and after every
// function the written policies call and every other relation they read, all of which PostgreSQL
// resolves at CREATE / ALTER POLICY time.
func (g *tablePoliciesSQLVertexGenerator) vertex(table schema.Table, written []schema.Policy, stmts []Statement) partialSQLGraph {
	if len(stmts) == 0 {
		return partialSQLGraph{}
	}
	vertexId := buildTablePoliciesVertexId(table.SchemaQualifiedName)
	deps := []dependency{
		mustRun(vertexId).after(buildTableVertexId(table.SchemaQualifiedName, diffTypeAddAlter)),
	}
	for _, policy := range written {
		for _, depFunction := range policy.DependsOnFunctions {
			deps = append(deps, mustRun(vertexId).after(buildFunctionVertexId(depFunction, diffTypeAddAlter)))
		}
		for _, depRelation := range policy.DependsOnRelations {
			if depRelation.GetName() == table.GetName() {
				continue
			}
			deps = append(deps, mustRun(vertexId).after(buildRelationVertexId(depRelation, diffTypeAddAlter)))
		}
	}
	return partialSQLGraph{
		vertices: []sqlVertex{{
			id:         vertexId,
			priority:   sqlPrioritySooner,
			statements: stmts,
		}},
		dependencies: deps,
	}
}

// stoppedReadingDependencies orders the vertex that carries a policy's DROP or ALTER before the
// drop of every relation the plan drops that the old expression reads and the new one (nil when
// the policy is dropped) does not. PostgreSQL records the relations a policy expression reads as
// dependencies of the policy and refuses to drop one while the old expression still reads it. A
// relation the policy keeps reading is left out: the policy still needs it afterwards. That
// includes a relation the plan drops and re-creates, which this does not order against the
// policy (a known limit, stated in the README).
func (g *tablePoliciesSQLVertexGenerator) stoppedReadingDependencies(vertexId sqlVertexId, oldPolicy schema.Policy, newPolicy *schema.Policy) []dependency {
	stillRead := make(map[string]bool)
	if newPolicy != nil {
		for _, rel := range newPolicy.DependsOnRelations {
			stillRead[rel.GetName()] = true
		}
	}
	var deps []dependency
	for _, rel := range oldPolicy.DependsOnRelations {
		if stillRead[rel.GetName()] || !g.droppedRelationsByName[rel.GetName()] {
			continue
		}
		deps = append(deps, mustRun(vertexId).before(buildRelationVertexId(rel, diffTypeDelete)))
	}
	return deps
}

func buildTablePoliciesVertexId(tableName schema.SchemaQualifiedName) sqlVertexId {
	return buildSchemaObjVertexId("table_policies", tableName.GetFQEscapedName(), diffTypeAddAlter)
}

// GetAddAlterDependencies returns none: a policy's CREATE and ALTER are not placed in the table's
// statement graph but in the table's policy vertex, which tablePoliciesSQLVertexGenerator orders.
func (psg *policySQLVertexGenerator) GetAddAlterDependencies(_, _ schema.Policy) ([]dependency, error) {
	return nil, nil
}

func (psg *policySQLVertexGenerator) GetDeleteDependencies(pol schema.Policy) ([]dependency, error) {
	var deps []dependency

	columns, err := getTargetColumns(pol.Columns, psg.oldSchemaColumnsByName)
	if err != nil {
		return nil, fmt.Errorf("getting target columns: %w", err)
	}
	// The policy needs to be deleted before all the columns it references are deleted or add/altered
	for _, c := range columns {
		deps = append(deps, mustRun(psg.GetSQLVertexId(pol, diffTypeDelete)).before(buildColumnVertexId(c.Name, diffTypeDelete)))
		deps = append(deps, mustRun(psg.GetSQLVertexId(pol, diffTypeDelete)).before(buildColumnVertexId(c.Name, diffTypeAddAlter)))
	}

	return deps, nil
}
