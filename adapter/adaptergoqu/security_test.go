package adaptergoqu_test

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/doug-martin/goqu/v9"
	_ "github.com/doug-martin/goqu/v9/dialect/mysql"
	_ "github.com/doug-martin/goqu/v9/dialect/postgres"
	_ "github.com/doug-martin/goqu/v9/dialect/sqlite3"
	"github.com/rakunlabs/query"
	"github.com/rakunlabs/query/adapter/adaptergoqu"
)

type unknownExpression struct{}

func (e unknownExpression) Expression() query.Expression { return e }
func (unknownExpression) String() string                 { return "unknown" }

func TestUnsafeIdentifiers(t *testing.T) {
	for _, field := range []string{`name" FROM users; --`, "name` FROM users; --", "name'", "name]", "name[", "name\\", "name\x00", "name\n", "name\x7f", ""} {
		for _, dialect := range []string{"default", "postgres", "mysql", "sqlite3"} {
			for _, prepared := range []bool{false, true} {
				for _, location := range []string{"select", "default", "sort", "filter"} {
					for _, renamed := range []bool{false, true} {
						t.Run(fmt.Sprintf("%q/%s/%t/%s/rename=%t", field, dialect, prepared, location, renamed), func(t *testing.T) {
							name := field
							opts := []adaptergoqu.Option{adaptergoqu.WithParameterized(prepared)}
							if renamed {
								name = "safe"
								opts = append(opts, adaptergoqu.WithRename(map[string]string{name: field}))
							}
							q := &query.Query{}
							switch location {
							case "select":
								q.Select = []string{name}
							case "default":
								opts = append(opts, adaptergoqu.WithDefaultSelect(name))
							case "sort":
								q.Sort = []query.ExpressionSort{{Field: name, Desc: prepared}}
							case "filter":
								q.Where = []query.Expression{query.NewExpressionCmp(query.OperatorEq, name, "value")}
							}
							base := goqu.Dialect(dialect).From("test")
							if sql, _, err := adaptergoqu.Select(q, base, opts...).ToSQL(); err == nil || sql != "" {
								t.Fatalf("expected no SQL and identifier error, got %q, %v", sql, err)
							}
							if location == "filter" {
								if sql, _, err := base.Prepared(prepared).Where(adaptergoqu.Expression(q, opts...)...).ToSQL(); err == nil || sql != "" {
									t.Fatalf("direct Expression: got %q, %v", sql, err)
								}
							}
						})
					}
				}
			}
		}
	}
}

func TestExpressionFailsClosed(t *testing.T) {
	for name, invalid := range map[string]query.Expression{
		"comparison":     &query.ExpressionCmp{Field: "id", Operator: "unsupported", Value: []string{"1", "2"}},
		"logical":        &query.ExpressionLogic{Operator: "xor", List: []query.Expression{query.NewExpressionCmp(query.OperatorEq, "id", 1)}},
		"unknown":        unknownExpression{},
		"nil":            nil,
		"nil comparison": (*query.ExpressionCmp)(nil),
		"nil logical":    (*query.ExpressionLogic)(nil),
	} {
		t.Run(name, func(t *testing.T) {
			q := &query.Query{Where: []query.Expression{query.NewExpressionCmp(query.OperatorEq, "tenant", 1), &query.ExpressionLogic{Operator: query.OperatorOr, List: []query.Expression{query.NewExpressionCmp(query.OperatorEq, "id", 2), invalid}}}}
			for _, prepared := range []bool{false, true} {
				for _, ds := range []interface {
					ToSQL() (string, []interface{}, error)
				}{
					adaptergoqu.Select(q, goqu.From("test")).Prepared(prepared),
					goqu.From("test").Where(adaptergoqu.Expression(q)...).Prepared(prepared),
					goqu.Update("test").Set(goqu.Record{"active": false}).Where(adaptergoqu.Expression(q)...).Prepared(prepared),
					goqu.Delete("test").Where(adaptergoqu.Expression(q)...).Prepared(prepared),
				} {
					if sql, _, err := ds.ToSQL(); err == nil || sql != "" {
						t.Fatalf("expected failure without SQL, got %q, %v", sql, err)
					} else if (name == "comparison" || name == "logical") && !strings.Contains(err.Error(), "unsupported operator") {
						t.Fatalf("lost conversion error: %v", err)
					}
				}
			}
		})
	}
}

func TestEditReturningNil(t *testing.T) {
	calls := 0
	edit := adaptergoqu.WithEdit(func(*query.Query) *query.Query {
		calls++
		return nil
	})
	base := goqu.From("test")
	if got := adaptergoqu.Select(&query.Query{}, base, edit); got != base || calls != 1 {
		t.Fatalf("Select did not preserve base dataset: calls=%d", calls)
	}
	if got := adaptergoqu.Expression(&query.Query{}, edit); len(got) != 0 || calls != 2 {
		t.Fatalf("Expression did not return empty filters: calls=%d", calls)
	}
}

func TestEditAppliedOnce(t *testing.T) {
	for _, direct := range []bool{false, true} {
		calls := 0
		edit := adaptergoqu.WithEdit(func(q *query.Query) *query.Query {
			calls++
			return &query.Query{Select: []string{"edited"}, Where: []query.Expression{query.NewExpressionCmp(query.OperatorEq, "revision", calls)}}
		})
		q := &query.Query{}
		ds := goqu.From("test")
		if direct {
			ds = ds.Where(adaptergoqu.Expression(q, edit)...)
		} else {
			ds = adaptergoqu.Select(q, ds, edit)
		}
		sql, _, err := ds.Prepared(false).ToSQL()
		if err != nil || calls != 1 || !strings.Contains(sql, `("revision" = 1)`) {
			t.Fatalf("direct=%t calls=%d SQL=%q error=%v", direct, calls, sql, err)
		}
	}
}

func TestSafeIdentifiers(t *testing.T) {
	for _, field := range []string{"id", "users.id", "public.users.id", "*", "users.*", "public.users.*", "first name", "user-name"} {
		q := &query.Query{Select: []string{field}, Sort: []query.ExpressionSort{{Field: field}}, Where: []query.Expression{query.NewExpressionCmp(query.OperatorEq, field, "value")}}
		if _, _, err := adaptergoqu.Select(q, goqu.From("test")).ToSQL(); err != nil {
			t.Errorf("%q: %v", field, err)
		}
	}
}

// jin/njin values must never be embedded verbatim: a backslash before a quote
// would close the string under backslash-escaping (MySQL, PostgreSQL with
// standard_conforming_strings=off).
func TestJSONArrayValuesNotInlined(t *testing.T) {
	payload := `\') OR 1=1--`
	for _, op := range []string{"jin", "njin"} {
		q, err := query.Parse("tags[" + op + "]=a," + url.QueryEscape(payload))
		if err != nil {
			t.Fatal(err)
		}
		for _, dialect := range []string{"default", "postgres", "mysql", "sqlite3"} {
			sql, args, err := adaptergoqu.Select(q, goqu.Dialect(dialect).From("test")).ToSQL()
			if err != nil {
				t.Fatalf("%s/%s: %v", op, dialect, err)
			}
			if strings.Contains(sql, "OR 1=1") || !reflect.DeepEqual(args, []any{"a", payload}) {
				t.Fatalf("%s/%s prepared: value inlined: %q %v", op, dialect, sql, args)
			}
		}

		sql, _, err := adaptergoqu.Select(q, goqu.Dialect("mysql").From("test"), adaptergoqu.WithParameterized(false)).ToSQL()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sql, `array['a','\\\') OR 1=1--']`) {
			t.Fatalf("%s/mysql: value not escaped with dialect rules: %q", op, sql)
		}
	}
}
