package schema

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRestoreRowComparisons(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{
			name: "a three-column row comparison",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b)) OR (old.c IS DISTINCT FROM new.c))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((ROW(old.a, old.b, old.c) IS DISTINCT FROM ROW(new.a, new.b, new.c))) EXECUTE FUNCTION f()",
		},
		{
			name: "a two-column row comparison negated and first in an OR",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((NOT ((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b))) OR (old.d > 1))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((NOT ((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b))) OR (old.d > 1))) EXECUTE FUNCTION f()",
		},
		{
			name: "a three-column row comparison negated",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((NOT (((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b)) OR (old.c IS DISTINCT FROM new.c))) OR (old.d > 1))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((NOT (ROW(old.a, old.b, old.c) IS DISTINCT FROM ROW(new.a, new.b, new.c))) OR (old.d > 1))) EXECUTE FUNCTION f()",
		},
		{
			name: "a two-column row comparison first in an OR",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b)) OR (old.d > 1) OR ((old.a IS DISTINCT FROM new.a) OR (old.c IS DISTINCT FROM new.c)))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((ROW(old.a, old.b) IS DISTINCT FROM ROW(new.a, new.b)) OR (old.d > 1) OR ((old.a IS DISTINCT FROM new.a) OR (old.c IS DISTINCT FROM new.c)))) EXECUTE FUNCTION f()",
		},
		{
			name: "quoted text that looks like the chain",
			in:   `CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old."x) OR (y" IS DISTINCT FROM new."x) OR (y") OR (old.c IS DISTINCT FROM ') OR (''')) OR (upper(old.c) IS DISTINCT FROM upper(new.c)))) EXECUTE FUNCTION f()`,
			want: `CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((ROW(old."x) OR (y", old.c, upper(old.c)) IS DISTINCT FROM ROW(new."x) OR (y", ') OR (''', upper(new.c)))) EXECUTE FUNCTION f()`,
		},
		{
			name: "a flat OR of comparisons is left alone",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b) OR (old.c IS DISTINCT FROM new.c))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN (((old.a IS DISTINCT FROM new.a) OR (old.b IS DISTINCT FROM new.b) OR (old.c IS DISTINCT FROM new.c))) EXECUTE FUNCTION f()",
		},
		{
			name: "a nested OR whose links are not comparisons is left alone",
			in:   "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old.a < 1) OR (old.a > 5)) OR (old.b = 2))) EXECUTE FUNCTION f()",
			want: "CREATE TRIGGER t AFTER UPDATE ON public.t FOR EACH ROW WHEN ((((old.a < 1) OR (old.a > 5)) OR (old.b = 2))) EXECUTE FUNCTION f()",
		},
		{
			name: "unbalanced text is left alone",
			in:   "CREATE TRIGGER t WHEN ((old.a",
			want: "CREATE TRIGGER t WHEN ((old.a",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, restoreRowComparisons(tc.in))
		})
	}
}
