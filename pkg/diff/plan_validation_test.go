package diff

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stripe/pg-schema-diff/internal/schema"
)

func TestAssertMigratedSchemaMatchesExpected(t *testing.T) {
	name := schema.SchemaQualifiedName{SchemaName: "public", EscapedName: "\"foobar\""}
	domain := schema.SchemaQualifiedName{SchemaName: "public", EscapedName: "\"amount\""}
	id := schema.Column{Name: "id", Type: "integer", Size: 4}
	total := schema.Column{Name: "total", Type: "integer", Size: 4, Default: "1"}
	withTable := func(table schema.Table) schema.Schema {
		table.SchemaQualifiedName = name
		return schema.Schema{Tables: []schema.Table{table}}
	}
	retyped := id
	retyped.Size = 8
	totalAddedToRows := total
	totalAddedToRows.HasMissingValOptimization = true

	for _, tc := range []struct {
		name               string
		migrated, expected schema.Table
		wantErrContains    string
	}{
		{
			name:     "the same table",
			migrated: schema.Table{Columns: []schema.Column{id, total}},
			expected: schema.Table{Columns: []schema.Column{id, total}},
		},
		{
			name:            "a difference the generator plans",
			migrated:        schema.Table{Columns: []schema.Column{id}},
			expected:        schema.Table{Columns: []schema.Column{id, total}},
			wantErrContains: "ADD COLUMN \"total\"",
		},
		{
			// The generator emits nothing for it, so only comparing the schemas shows it.
			name:            "a difference the generator has no statement for",
			migrated:        schema.Table{Columns: []schema.Column{id}},
			expected:        schema.Table{Columns: []schema.Column{id}, DependsOnDomains: []schema.SchemaQualifiedName{domain}},
			wantErrContains: `Tables["public"."foobar"].DependsOnDomains["public"."amount"]: migrated has none, target`,
		},
		{
			name:            "a property of a column the generator has no statement for",
			migrated:        schema.Table{Columns: []schema.Column{id, total}},
			expected:        schema.Table{Columns: []schema.Column{retyped, total}},
			wantErrContains: "in what the plan has no statement for:\nTables[\"public\".\"foobar\"].Columns[id].Size: migrated 4, target 8",
		},
		{
			name:     "another column order, which plans ignore",
			migrated: schema.Table{Columns: []schema.Column{total, id}},
			expected: schema.Table{Columns: []schema.Column{id, total}},
		},
		{
			name:     "a default stored apart from the rows it was added to",
			migrated: schema.Table{Columns: []schema.Column{id, totalAddedToRows}},
			expected: schema.Table{Columns: []schema.Column{id, total}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := assertMigratedSchemaMatchesExpected(withTable(tc.migrated), withTable(tc.expected),
				&planOptions{ignoreChangesToColOrder: true})
			if tc.wantErrContains == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErrContains)
		})
	}
}
