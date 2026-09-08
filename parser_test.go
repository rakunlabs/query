package query

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestParserMatchesParse(t *testing.T) {
	for _, opts := range [][]OptionQuery{
		nil,
		{
			WithDefaultLimit(20), WithDefaultOffset(5),
			WithKeyAlias("q", "name", "size", "_limit", "from", "age[gte]"),
			WithKey("name", KeyOperator(OperatorILike), KeyCommaSplit(),
				KeyValueTransform(func(v string) string { return "%" + v + "%" })),
			WithKeyType("active", ValueTypeBoolean),
			WithKeyDefault("status", "active"),
			WithSkipExpressionCmp("secret"),
			WithExpressionCmp("tenant", NewExpressionCmp(OperatorEq, "tenant", "one")),
		},
		{WithUnderscorePrefix(false), WithSkipUnderscore(false)},
	} {
		p := NewParser(opts...)
		for _, raw := range []string{
			"", "name=foo&age=18", "q=foo,bar&from=18&size=10",
			"q=foo&name=bar&_limit=3&size=5", "active=true,false&secret=x&_total=true",
			"(name=foo|name=bar)&(age[gte]=18|active=true)",
			"name=R%26D%7Cx&_sort=-age&_fields=id,name&_offset=2",
			"%28name=foo%7Cbar%29", "limit=5&offset=1&sort=-age&fields=id",
			"name=%zz", "%zz=x", "_limit=bad", "active=not-a-bool",
		} {
			want, wantErr := Parse(raw, opts...)
			got, gotErr := p.Parse(raw)
			if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) {
				t.Fatalf("Parse(%q): got %#v, %v; want %#v, %v", raw, got, gotErr, want, wantErr)
			}
		}
	}
}

func TestParserOptionsRunOnce(t *testing.T) {
	options, transforms := 0, 0
	p := NewParser(func(o *optionQuery) {
		options++
		WithKeyDefault("name", "foo")(o)
		WithKeyValueTransform("name", func(v string) string {
			transforms++
			return v
		})(o)
	})
	if options != 1 || transforms != 0 {
		t.Fatalf("construction: options=%d transforms=%d", options, transforms)
	}
	for _, raw := range []string{"", "name=bar", ""} {
		if _, err := p.Parse(raw); err != nil {
			t.Fatal(err)
		}
	}
	if options != 1 || transforms != 3 {
		t.Fatalf("parsing: options=%d transforms=%d", options, transforms)
	}
}

func TestParserResultIsolation(t *testing.T) {
	for _, value := range []any{"one", []string{"one"}, []bool{true}, nil} {
		t.Run(fmt.Sprintf("%T", value), func(t *testing.T) {
			injected := NewExpressionCmp(OperatorEq, "tenant", value)
			opts := []OptionQuery{WithDefaultLimit(20), WithDefaultOffset(5), WithExpressionCmp("tenant", injected)}
			p := NewParser(opts...)
			// Legacy results retain the existing pointer-sharing behavior.
			legacy, err := Parse("", opts...)
			if err != nil {
				t.Fatal(err)
			}
			if legacy.Values["tenant"][0] != injected {
				t.Fatal("legacy injected comparison identity changed")
			}
			legacyAgain, err := Parse("", opts...)
			if err != nil {
				t.Fatal(err)
			}
			if legacyAgain.Limit != legacy.Limit || legacyAgain.Offset != legacy.Offset {
				t.Fatal("legacy default pointer identity changed")
			}
			*legacy.Limit, *legacy.Offset = 99, 99
			injected.Field = "changed"
			switch v := value.(type) {
			case []string:
				v[0] = "changed"
			case []bool:
				v[0] = false
			}
			first, err := p.Parse("")
			if err != nil {
				t.Fatal(err)
			}
			if first.GetLimit() != 20 || first.GetOffset() != 5 || first.Values["tenant"][0].Field != "tenant" {
				t.Fatal("parser configuration changed through option inputs")
			}
			if value != nil && first.GetValue("tenant") != "one" && first.GetValue("tenant") != "true" {
				t.Fatal("injected slice was not snapshotted")
			}
			cmp := first.Values["tenant"][0]
			if first.Where[0] != cmp {
				t.Fatal("Where and Values must reference the same result comparison")
			}
			*first.Limit, *first.Offset = 88, 88
			cmp.Field = "changed-again"
			switch v := cmp.Value.(type) {
			case []string:
				v[0] = "changed-again"
			case []bool:
				v[0] = false
			}
			second, err := p.Parse("")
			if err != nil {
				t.Fatal(err)
			}
			if second.GetLimit() != 20 || second.GetOffset() != 5 || second.Values["tenant"][0].Field != "tenant" {
				t.Fatal("parser configuration changed through a result")
			}
			if value != nil && second.GetValue("tenant") != "one" && second.GetValue("tenant") != "true" {
				t.Fatal("injected slice leaked between results")
			}
		})
	}
}

func TestParserConcurrent(t *testing.T) {
	v, err := NewValidator(WithLimit(WithMax("100")))
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser(
		WithDefaultLimit(20), WithDefaultOffset(5), WithKeyAlias("q", "name"),
		WithKeyDefault("status", "active"),
		WithKeyValueTransform("name", func(v string) string { return "%" + v + "%" }),
		WithExpressionCmp("tenant", NewExpressionCmp(OperatorIn, "tenant", []string{"one"})),
	)
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				q, err := p.ParseWithValidator("q=foo", v)
				if err != nil {
					t.Error(err)
					return
				}
				if q.GetLimit() != 20 || q.GetValue("name") != "%foo%" || q.GetValue("tenant") != "one" {
					t.Error("unexpected shared parser result")
					return
				}
				*q.Limit, *q.Offset = 99, 99
				q.Values["tenant"][0].Value.([]string)[0] = "changed"
				if q, err := p.ParseWithValidator("_limit=200", v); err == nil || q != nil {
					t.Error("expected validation failure")
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestParserWithValidator(t *testing.T) {
	v, err := NewValidator(WithLimit(WithMax("100")))
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser(WithDefaultLimit(20))
	for _, validator := range []*Validator{nil, v} {
		for _, raw := range []string{"", "_limit=10", "_limit=200", "_limit=bad", "name=%zz"} {
			want, wantErr := ParseWithValidator(raw, validator, WithDefaultLimit(20))
			got, gotErr := p.ParseWithValidator(raw, validator)
			if (gotErr == nil) != (wantErr == nil) || !reflect.DeepEqual(got, want) {
				t.Fatalf("ParseWithValidator(%q): got %#v, %v; want %#v, %v", raw, got, gotErr, want, wantErr)
			}
		}
	}
}
