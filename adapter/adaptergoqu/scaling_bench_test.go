package adaptergoqu_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/rakunlabs/query"
	"github.com/rakunlabs/query/adapter/adaptergoqu"
)

var (
	benchExpressions []exp.Expression
	benchDataset     *goqu.SelectDataset
)

func BenchmarkAdapterStages(b *testing.B) {
	cases := []struct{ name, raw string }{
		{"simple", "name=foo"},
		{"full", "name=foo,bar|nick=bar&age[lt]=1&_sort=-age&_limit=10&_offset=5&_fields=id,name"},
		{"nested", "(name=foo|name=bar)&(age[gt]=18|age[lt]=5)&status=active&_sort=-age,name&_limit=20&_offset=0&_fields=id,name,age,status"},
	}
	for _, size := range []int{16, 128} {
		values := make([]string, size)
		filters := make([]string, size)
		for i := range size {
			values[i] = "value" + strconv.Itoa(i)
			filters[i] = "field" + strconv.Itoa(i) + "=foo"
		}
		cases = append(cases, struct{ name, raw string }{"filters/" + strconv.Itoa(size), strings.Join(filters, "&")})
		for _, op := range []string{"in", "ilike", "jin"} {
			cases = append(cases, struct{ name, raw string }{op + "/" + strconv.Itoa(size), "name[" + op + "]=" + strings.Join(values, ",")})
		}
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			q, err := query.Parse(tc.raw, query.WithCommaSplit("name"))
			if err != nil {
				b.Fatal(err)
			}
			// Reuse only the immutable base dataset; exclude parsing and From setup.
			base := goqu.From("test")
			dataset := adaptergoqu.Select(q, base)
			if _, _, err := dataset.ToSQL(); err != nil {
				b.Fatal(err)
			}
			b.Run("expression", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					benchExpressions = adaptergoqu.Expression(q)
				}
			})
			b.Run("select", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					benchDataset = adaptergoqu.Select(q, base)
				}
			})
			b.Run("sql", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					benchSQL, benchParams, benchE2EErr = dataset.ToSQL()
					if benchE2EErr != nil {
						b.Fatal(benchE2EErr)
					}
				}
			})
		})
	}
}

func BenchmarkAdapterRenameScaling(b *testing.B) {
	q, err := query.Parse("name=foo")
	if err != nil {
		b.Fatal(err)
	}
	for _, size := range []int{0, 20, 1000} {
		rename := make(map[string]string, size)
		for i := range size {
			key := "field" + strconv.Itoa(i)
			rename[key] = "test." + key
		}
		opts := []adaptergoqu.Option{adaptergoqu.WithRename(rename)}
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchExpressions = adaptergoqu.Expression(q, opts...)
			}
		})
	}
}

func BenchmarkDirectGoquSimple(b *testing.B) {
	base := goqu.From("test")
	b.Run("select", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchDataset = base.Where(goqu.I("name").Eq("foo")).Prepared(true)
		}
	})
	dataset := base.Where(goqu.I("name").Eq("foo")).Prepared(true)
	b.Run("sql", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchSQL, benchParams, benchE2EErr = dataset.ToSQL()
			if benchE2EErr != nil {
				b.Fatal(benchE2EErr)
			}
		}
	})
}

// Compare equivalent literal layouts without changing the production adapter.
func BenchmarkArrayLiteralLayout(b *testing.B) {
	values := make([]string, 128)
	for i := range values {
		values[i] = "'value" + strconv.Itoa(i) + "'"
	}
	array := "array[" + strings.Join(values, ",") + "]"
	base := goqu.From("test").Prepared(true)
	current := base.Where(goqu.L("? ?| "+array, goqu.I("name")))
	wantSQL, wantArgs, err := current.ToSQL()
	if err != nil || len(wantArgs) != 0 {
		b.Fatalf("invalid baseline: args=%v err=%v", wantArgs, err)
	}
	for _, tc := range []struct {
		name    string
		dataset *goqu.SelectDataset
	}{
		{"current", current},
		// The inner literal has no arguments, so goqu writes it as one string.
		{"separate_array_literal", base.Where(goqu.L("? ?", goqu.I("name"), goqu.L("?| "+array)))},
	} {
		b.Run(tc.name, func(b *testing.B) {
			gotSQL, args, err := tc.dataset.ToSQL()
			if err != nil || gotSQL != wantSQL || len(args) != 0 {
				b.Fatalf("SQL differs: %s args=%v err=%v", gotSQL, args, err)
			}
			b.ReportAllocs()
			for b.Loop() {
				benchSQL, benchParams, benchE2EErr = tc.dataset.ToSQL()
				if benchE2EErr != nil {
					b.Fatal(benchE2EErr)
				}
			}
		})
	}
}
