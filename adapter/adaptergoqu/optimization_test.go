package adaptergoqu_test

import (
	"encoding/json"
	"fmt"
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

// Build the expected jin/njin expression independently of the adapter: array
// elements are goqu arguments, so they are bound in prepared mode and escaped
// by the dialect otherwise. These tests compare SQL generation, not database
// acceptance or execution (in particular, ?| is not supported by every dialect below).
func optimizationOldJSONExpression(op query.OperatorCmpType, field string, value any) goqu.Expression {
	array := goqu.L("array[]::text[]")
	if values, ok := value.([]string); ok && len(values) > 0 {
		placeholders := make([]string, len(values))
		args := make([]any, len(values))
		for i, s := range values {
			placeholders[i] = "?"
			args[i] = s
		}
		array = goqu.L("array["+strings.Join(placeholders, ",")+"]", args...)
	}
	if op == query.OperatorNJIn {
		return goqu.L("NOT (? ? ?)", goqu.I(field), goqu.L("?|"), array)
	}
	return goqu.L("? ? ?", goqu.I(field), goqu.L("?|"), array)
}

type optimizationSQLDataset interface {
	ToSQL() (string, []interface{}, error)
}

func optimizationCompareSQL(t *testing.T, got, want optimizationSQLDataset) {
	t.Helper()
	wantSQL, wantArgs, err := want.ToSQL()
	if err != nil {
		t.Fatalf("reference ToSQL: %v", err)
	}
	gotSQL, gotArgs, err := got.ToSQL()
	if err != nil {
		t.Fatalf("adapter ToSQL: %v", err)
	}
	if gotSQL != wantSQL || !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("SQL/args mismatch\ngot:  %q\nargs: %#v\nwant: %q\nargs: %#v", gotSQL, gotArgs, wantSQL, wantArgs)
	}
}

func optimizationCheckDatasets(t *testing.T, q *query.Query, want goqu.Expression) {
	t.Helper()
	before, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	rename := map[string]string{"tags": "payload.tags"}
	for _, dialect := range []string{"default", "postgres", "mysql", "sqlite3"} {
		for _, prepared := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/prepared=%t", dialect, prepared), func(t *testing.T) {
				d := goqu.Dialect(dialect)
				// Distinct real bound values surround the adapter expression, and
				// UPDATE adds a SET argument before all WHERE arguments.
				prefix := goqu.C("outer_before").Eq("before ? ' bound")
				suffix := goqu.C("outer_after").Eq("after ? ' bound")
				for repeat := 0; repeat < 2; repeat++ {
					exprs := adaptergoqu.Expression(q, adaptergoqu.WithRename(rename))
					base := d.From("items").Prepared(prepared).Where(prefix)
					wantSelect := base.Where(want).Where(suffix)
					t.Run(fmt.Sprintf("repeat=%d/select", repeat), func(t *testing.T) {
						optimizationCompareSQL(t, base.Where(exprs...).Where(suffix), wantSelect)
					})
					t.Run(fmt.Sprintf("repeat=%d/adapter-select", repeat), func(t *testing.T) {
						got := adaptergoqu.Select(q, base, adaptergoqu.WithRename(rename), adaptergoqu.WithParameterized(prepared)).Where(suffix)
						optimizationCompareSQL(t, got, wantSelect)
					})
					t.Run(fmt.Sprintf("repeat=%d/update", repeat), func(t *testing.T) {
						base := d.Update("items").Prepared(prepared).Set(goqu.Record{"revision": "set ? ' bound"}).Where(prefix)
						optimizationCompareSQL(t, base.Where(exprs...).Where(suffix), base.Where(want).Where(suffix))
					})
					t.Run(fmt.Sprintf("repeat=%d/delete", repeat), func(t *testing.T) {
						base := d.Delete("items").Prepared(prepared).Where(prefix)
						optimizationCompareSQL(t, base.Where(exprs...).Where(suffix), base.Where(want).Where(suffix))
					})
				}
			})
		}
	}
	after, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("query input changed after repeated Expression/Select calls")
	}
	if !reflect.DeepEqual(rename, map[string]string{"tags": "payload.tags"}) {
		t.Fatal("rename input changed")
	}
}

func TestOptimizationJSONLiteralRegression(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"empty", []string{}},
		{"typed-nil", []string(nil)},
		{"empty-string", []string{""}},
		{"ordinary", []string{"admin", "editor"}},
		{"quotes", []string{"'", "O'Reilly", "'leading", "trailing'"}},
		{"repeated-apostrophes", []string{"''", "''''''", "a'''b''c"}},
		{"question-marks", []string{"?", "?|", "??", "a?b'?'"}},
		{"backslashes", []string{`\`, `C:\tmp\file`, `\'`, `\\?`}},
		{"unicode", []string{"\u00e9", "e\u0301", "\u4e16\u754c", "\U0001f680'?'"}},
		{"invalid-utf8", []string{"\xff\xfe", "a\xc0\xaf'?',\xed\xa0\x80", "\xe2\x82"}},
		{"control-characters", []string{"\x00", "\r\n\t", "\x7f"}},
		{"injection-text", []string{"']; DROP TABLE users;--", "x') OR TRUE; --", "?/*'*/\\"}},
		{"long-values", []string{strings.Repeat("a", 65536), strings.Repeat("'a?\\\u00e9", 4096)}},
		{"nil-interface", nil},
		{"scalar-string", "not an array '?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, op := range []query.OperatorCmpType{query.OperatorJIn, query.OperatorNJIn} {
				t.Run(string(op), func(t *testing.T) {
					q := &query.Query{Where: []query.Expression{
						query.NewExpressionCmp(query.OperatorEq, "tenant", "tenant-bound"),
						query.NewExpressionCmp(op, "tags", tc.value),
						query.NewExpressionCmp(query.OperatorGt, "sequence", 73),
					}}
					want := goqu.And(goqu.C("tenant").Eq("tenant-bound"), optimizationOldJSONExpression(op, "payload.tags", tc.value), goqu.C("sequence").Gt(73))
					optimizationCheckDatasets(t, q, want)
				})
			}
		})
	}
}

func TestOptimizationGroupingRegression(t *testing.T) {
	for _, tc := range []struct {
		name string
		q    *query.Query
		want goqu.Expression
	}{
		{"nil-query", nil, goqu.And()},
		{"nil-root", &query.Query{}, goqu.And()},
		{"empty-root", &query.Query{Where: []query.Expression{}}, goqu.And()},
		{"empty-and", &query.Query{Where: []query.Expression{&query.ExpressionLogic{Operator: query.OperatorAnd}}}, goqu.And(goqu.And())},
		{"empty-or", &query.Query{Where: []query.Expression{&query.ExpressionLogic{Operator: query.OperatorOr, List: []query.Expression{}}}}, goqu.And(goqu.Or())},
		{"nested-empty", &query.Query{Where: []query.Expression{&query.ExpressionLogic{Operator: query.OperatorOr, List: []query.Expression{&query.ExpressionLogic{Operator: query.OperatorAnd}, &query.ExpressionLogic{Operator: query.OperatorOr}}}}}, goqu.And(goqu.Or(goqu.And(), goqu.Or()))},
	} {
		t.Run(tc.name, func(t *testing.T) { optimizationCheckDatasets(t, tc.q, tc.want) })
	}
	for _, width := range []int{0, 1, 16, 129} {
		for _, depth := range []int{0, 1, 8, 33} {
			t.Run(fmt.Sprintf("width=%d/depth=%d", width, depth), func(t *testing.T) {
				root := make([]query.Expression, 0, width+1)
				rootSQL := make([]goqu.Expression, 0, width+1)
				children := make([]query.Expression, 0, width)
				childSQL := make([]goqu.Expression, 0, width)
				for i := 0; i < width; i++ {
					root = append(root, query.NewExpressionCmp(query.OperatorEq, "root", i))
					rootSQL = append(rootSQL, goqu.C("root").Eq(i))
					children = append(children, query.NewExpressionCmp(query.OperatorEq, "child", fmt.Sprintf("child-%d", i)))
					childSQL = append(childSQL, goqu.C("child").Eq(fmt.Sprintf("child-%d", i)))
				}
				var nested query.Expression = &query.ExpressionLogic{Operator: query.OperatorOr, List: children}
				var nestedSQL goqu.Expression = goqu.Or(childSQL...)
				for level := 0; level < depth; level++ {
					op := query.OperatorAnd
					if level%2 == 1 {
						op = query.OperatorOr
					}
					list := []query.Expression{
						&query.ExpressionLogic{Operator: query.OperatorOr},
						query.NewExpressionCmp(query.OperatorEq, "before", level), nested,
						query.NewExpressionCmp(query.OperatorEq, "after", -level-1),
						&query.ExpressionLogic{Operator: query.OperatorAnd, List: []query.Expression{}},
					}
					sqlList := []goqu.Expression{goqu.Or(), goqu.C("before").Eq(level), nestedSQL, goqu.C("after").Eq(-level - 1), goqu.And()}
					nested = &query.ExpressionLogic{Operator: op, List: list}
					if op == query.OperatorAnd {
						nestedSQL = goqu.And(sqlList...)
					} else {
						nestedSQL = goqu.Or(sqlList...)
					}
				}
				root = append(root, nested)
				rootSQL = append(rootSQL, nestedSQL)
				optimizationCheckDatasets(t, &query.Query{Where: root}, goqu.And(rootSQL...))
			})
		}
	}
}

func FuzzOptimizationJSONLiteral(f *testing.F) {
	for _, seed := range [][2]string{
		{"", ""}, {"admin", "editor"}, {"'???''", `\'`},
		{"\u4e16\u754c\U0001f680", "e\u0301"}, {"']; DROP TABLE users;--", "?|'"},
		{"\xff\xfe", "a\xc0\xaf'?'\xe2\x82"},
		{strings.Repeat("'a?\\", 1024), "end"},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, first, second string) {
		// Go fuzzing does not accept []string parameters. Derive both fixed
		// and variable-length string slices from string inputs.
		for _, value := range []any{first, []string{first}, []string{first, second}, strings.Split(first, ",")} {
			for _, op := range []query.OperatorCmpType{query.OperatorJIn, query.OperatorNJIn} {
				q := &query.Query{Where: []query.Expression{query.NewExpressionCmp(op, "tags", value)}}
				optimizationCheckDatasets(t, q, optimizationOldJSONExpression(op, "payload.tags", value))
			}
		}
	})
}
