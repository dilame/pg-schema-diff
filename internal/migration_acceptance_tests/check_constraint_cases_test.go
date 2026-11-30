package migration_acceptance_tests

import (
	"testing"

	"github.com/stripe/pg-schema-diff/pkg/diff"
)

var checkConstraintCases = []acceptanceTestCase{
	{
		name: "No-op",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT CHECK ( bar > id )
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT CHECK ( bar > id )
            );
			`,
		},
		expectEmptyPlan: true,
	},
	{
		name: "Add check constraint (validate constraint added online)",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT CHECK ( bar > id )
            );
			`,
		},
		expectedPlanDDL: []string{
			"ALTER TABLE \"public\".\"foobar\" ADD CONSTRAINT \"foobar_check\" CHECK((bar > id)) NOT VALID",
			"ALTER TABLE \"public\".\"foobar\" VALIDATE CONSTRAINT \"foobar_check\"",
		},
	},
	{
		name: "Add check constraint with UDF dependency should error",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE FUNCTION add(a integer, b integer) RETURNS integer
                LANGUAGE SQL
                IMMUTABLE
                RETURNS NULL ON NULL INPUT
                RETURN a + b;

            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT CHECK ( add(bar, id) > 0 )
            );
			`,
		},

		expectedPlanErrorIs: diff.ErrNotImplemented,
	},
	{
		name: "Add check constraint with system function dependency should not error",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT CHECK ( to_timestamp(id) <= CURRENT_TIMESTAMP )
            );
			`,
		},
	},
	{
		name: "Add multiple check constraints",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT,
                CHECK ( bar > id ), CHECK ( bar IS NOT NULL ), CHECK (bar > 0)
            );
			`,
		},
	},
	{
		name: "Add check constraints to new column",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255)
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT CHECK ( bar > id ), CHECK ( bar IS NOT NULL ), CHECK (bar > 0)
            );
			`,
		},
	},
	{
		name: "Add check constraint and change data type",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255)
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo INT CHECK ( foo > 0 )
            );
			`,
		},
		expectedHazardTypes: []diff.MigrationHazardType{
			diff.MigrationHazardTypeAcquiresAccessExclusiveLock,
			diff.MigrationHazardTypeImpactsDatabasePerformance,
		},
	},
	{
		name: "Add check constraint with quoted identifiers",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                "ID" INT PRIMARY KEY,
                foo VARCHAR(255),
                "Bar" BIGINT
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                "ID" INT PRIMARY KEY,
                foo VARCHAR(255),
                   "Bar" BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT "BAR_CHECK" CHECK ( "Bar" < "ID" );
			`,
		},
	},
	{
		name: "Add no inherit check constraint",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id ) NO INHERIT;
			`,
		},
	},
	{
		name: "Add No-Inherit, Not-Valid check constraint",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id ) NO INHERIT NOT VALID;
			`,
		},
	},
	{
		name: "Drop check constraint",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT CHECK ( bar > id )
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
			`,
		},
	},
	{
		name: "Drop check constraint with quoted identifiers",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                "ID" INT PRIMARY KEY,
                foo VARCHAR(255),
                "Bar" BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT "BAR_CHECK" CHECK ( "Bar" < "ID" );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                "ID" INT PRIMARY KEY,
                foo VARCHAR(255),
                   "Bar" BIGINT
            );
			`,
		},
	},
	{
		name: "Drop check constraint and change data type",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                "ID" INT PRIMARY KEY,
                foo VARCHAR(255),
                "Bar" BIGINT CHECK ( "Bar" > 0 )
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                "ID" INT PRIMARY KEY,
                foo VARCHAR(255),
                   "Bar" TEXT
            );
			`,
		},
		expectedHazardTypes: []diff.MigrationHazardType{
			diff.MigrationHazardTypeAcquiresAccessExclusiveLock,
			diff.MigrationHazardTypeImpactsDatabasePerformance,
		},
	},
	{
		name: "Drop column with check constraints",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT,
                CHECK ( bar > id ), CHECK ( bar IS NOT NULL ), CHECK (bar > 0)
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255)
            );
			`,
		},
		expectedHazardTypes: []diff.MigrationHazardType{diff.MigrationHazardTypeDeletesData},
	},
	{
		name: "Drop check constraint with UDF dependency should error",
		oldSchemaDDL: []string{
			`
            CREATE FUNCTION add(a integer, b integer) RETURNS integer
                LANGUAGE SQL
                IMMUTABLE
                RETURNS NULL ON NULL INPUT
                RETURN a + b;

            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT CHECK ( add(bar, id) > 0 )
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
			`,
		},

		expectedPlanErrorIs: diff.ErrNotImplemented,
	},
	{
		name: "Drop check constraint with system function dependency should not error",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT CHECK ( to_timestamp(id) <= CURRENT_TIMESTAMP )
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
			`,
		},
	},
	{
		name: "Alter an invalid check constraint to be valid (validate constraint isn't dropped and re-added)",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id ) NOT VALID;
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id );
			`,
		},
		expectedPlanDDL: []string{
			"ALTER TABLE \"public\".\"foobar\" VALIDATE CONSTRAINT \"bar_check\"",
		},
	},
	{
		name: "Alter a valid check constraint to be invalid",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id ) NOT VALID;
			`,
		},
	},
	{
		name: "Alter a no-Inherit check constraint to be Inheritable",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id ) NO INHERIT;
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id );
			`,
		},
	},
	{
		name: "Alter an Inheritable check constraint to be no-inherit",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT
            );
            ALTER TABLE foobar ADD CONSTRAINT bar_check CHECK ( bar > id ) NO INHERIT;
			`,
		},
	},
	{
		name: "Alter a check constraint expression",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT CHECK (bar > id)
            );
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar BIGINT CHECK (bar < id)
            );
			`,
		},
	},
	{
		name: "Alter check constraint with UDF dependency should error",
		oldSchemaDDL: []string{
			`
            CREATE FUNCTION add(a integer, b integer) RETURNS integer
                LANGUAGE SQL
                IMMUTABLE
                RETURNS NULL ON NULL INPUT
                RETURN a + b;

            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
            ALTER TABLE foobar ADD CONSTRAINT some_constraint CHECK ( add(bar, id) > 0 ) NOT VALID;
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE FUNCTION add(a integer, b integer) RETURNS integer
                LANGUAGE SQL
                IMMUTABLE
                RETURNS NULL ON NULL INPUT
                RETURN a + b;

            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
            ALTER TABLE foobar ADD CONSTRAINT some_constraint CHECK ( add(bar, id) > 0 );
			`,
		},

		expectedPlanErrorIs: diff.ErrNotImplemented,
	},
	{
		name: "Alter check constraint with system function dependency should not error",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
            ALTER TABLE foobar ADD CONSTRAINT some_constraint CHECK ( to_timestamp(id) <= CURRENT_TIMESTAMP ) NOT VALID;
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                id INT PRIMARY KEY,
                foo VARCHAR(255),
                bar INT
            );
            ALTER TABLE foobar ADD CONSTRAINT some_constraint CHECK ( to_timestamp(id) <= CURRENT_TIMESTAMP );
			`,
		},
	},
	{
		name: "refuse to re-create a check constraint around a function the plan drops",
		oldSchemaDDL: []string{
			`
            CREATE FUNCTION is_positive(p INT) RETURNS BOOLEAN
                LANGUAGE sql IMMUTABLE
                RETURN p > 0;

            CREATE TABLE foobar(id INT);
            ALTER TABLE foobar ADD CONSTRAINT foobar_id_positive CHECK (is_positive(id)) NOT VALID;
		`},
		newSchemaDDL: []string{
			`
            CREATE FUNCTION is_positive(p BIGINT) RETURNS BOOLEAN
                LANGUAGE sql IMMUTABLE
                RETURN p > 0;

            CREATE TABLE foobar(id INT);
            ALTER TABLE foobar ADD CONSTRAINT foobar_id_positive CHECK (is_positive(id)) NOT VALID;
		`},
		// Re-adding the constraint would validate every row, so the plan names the function and the
		// constraint instead.
		expectedPlanErrorIs:       diff.ErrNotImplemented,
		expectedPlanErrorContains: "check constraint foobar_id_positive",
	},
	{
		// PostgreSQL stores an IN list whose items read columns, and a row IS DISTINCT FROM, as a chain
		// of binary ORs nested to the left (a NOT IN list as such a chain of ANDs), and
		// pg_get_constraintdef prints that chain with every parenthesis; the grammar flattens it back
		// into one OR, so a constraint added from the printed text would hold a different expression.
		name: "Add check constraints that compare values with lists of columns and compare rows",
		oldSchemaDDL: []string{
			`
            CREATE TABLE foobar(a INT, b INT, c INT, d INT, e INT, f INT);
			`,
		},
		newSchemaDDL: []string{
			`
            CREATE TABLE foobar(
                a INT, b INT, c INT, d INT, e INT, f INT,
                CONSTRAINT a_in_bcd CHECK (a IN (b, c, d)),
                CONSTRAINT a_not_in_def CHECK (a NOT IN (d, e, f)),
                CONSTRAINT abc_differs CHECK ((a, b, c) IS DISTINCT FROM (d, e, f))
            );
			`,
		},
	},
}

func TestCheckConstraintTestCases(t *testing.T) {
	runTestCases(t, checkConstraintCases)
}
