package schema

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKeepNestedChains(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{
			name: "a chain of three ORs",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b)) OR (old.c IS DISTINCT FROM new.c))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b))::boolean OR (old.c IS DISTINCT FROM new.c))) EXECUTE FUNCTION f()",
		},
		{
			name: "a chain of four ORs",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((((new.a = old.b) OR (new.a = old.c)) OR (new.a = old.d)) OR (new.a = old.e))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((((new.a = old.b) OR (new.a = old.c))::boolean OR (new.a = old.d))::boolean OR (new.a = old.e))) EXECUTE FUNCTION f()",
		},
		{
			name: "a chain of three ANDs",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((new.a <> old.b) AND (new.a <> old.c)) AND (new.a <> old.d))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((new.a <> old.b) AND (new.a <> old.c))::boolean AND (new.a <> old.d))) EXECUTE FUNCTION f()",
		},
		{
			name: "a chain negated and first in an OR",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((NOT ((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b))) OR (old.d > 1))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((NOT ((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b))) OR (old.d > 1))) EXECUTE FUNCTION f()",
		},
		{
			name: "an AND first in an OR",
			in:   "CREATE TRIGGER t AFTER INSERT OR UPDATE ON public.t FOR EACH ROW WHEN ((((new.a = old.a) AND (new.b = old.b)) OR (new.c = old.c))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER INSERT OR UPDATE ON public.t FOR EACH ROW WHEN ((((new.a = old.a) AND (new.b = old.b)) OR (new.c = old.c))) EXECUTE FUNCTION f()",
		},
		{
			name: "quoted text that looks like the chain",
			in:   `CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old."x) OR (y" IS DISTINCT FROM new."x) OR (y") OR (old.c IS DISTINCT FROM ') OR (''')) OR (upper(old.c) IS DISTINCT FROM upper(new.c)))) EXECUTE FUNCTION f()`,
			want: `CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old."x) OR (y" IS DISTINCT FROM new."x) OR (y") OR (old.c IS DISTINCT FROM ') OR ('''))::boolean OR (upper(old.c) IS DISTINCT FROM upper(new.c)))) EXECUTE FUNCTION f()`,
		},
		{
			name: "a flat OR is left alone",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b) OR (old.c IS DISTINCT FROM new.c))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b) OR (old.c IS DISTINCT FROM new.c))) EXECUTE FUNCTION f()",
		},
		{
			name: "unbalanced text is left alone",
			in:   "CREATE TRIGGER t WHEN ((old.a",
			want: "CREATE TRIGGER t WHEN ((old.a",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, keepNestedChains(tc.in))
		})
	}
}
