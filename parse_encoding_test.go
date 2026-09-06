package query

import (
	"net/url"
	"reflect"
	"testing"
)

func TestParseEncodedValues(t *testing.T) {
	for _, value := range []string{"R&D", "R&D&disabled=false", "a|b", "a=b", "100%", "%26", "C++", "hello world"} {
		for _, grouped := range []bool{false, true} {
			raw := "name=" + url.QueryEscape(value)
			if grouped {
				raw = "(name=" + url.QueryEscape(value) + "|name=other)"
			}
			t.Run(raw, func(t *testing.T) {
				q, err := Parse(raw + "&_limit=10")
				if err != nil {
					t.Fatal(err)
				}
				want := []string{value}
				if grouped {
					want = append(want, "other")
				}
				if got := q.GetValues("name"); !reflect.DeepEqual(got, want) || len(q.Values) != 1 || len(q.Where) != 1 || q.GetLimit() != 10 {
					t.Fatalf("Parse(%q) = %#v, name = %#v; want %#v", raw, q, got, want)
				}
			})
		}
	}
}

func TestParseEncodedValueRoundTrip(t *testing.T) {
	want := NewExpressionCmp(OperatorEq, "name", "R&D + 100% | x=y")
	q, err := Parse(want.String())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(q.Where, []Expression{want}) {
		t.Fatalf("round trip = %#v; want %#v", q.Where, want)
	}
}

func TestParseEncodedValueWithValidator(t *testing.T) {
	validator, err := NewValidator(WithValues(WithIn("name")))
	if err != nil {
		t.Fatal(err)
	}
	q, err := ParseWithValidator("name=R%26D&limit=10", validator, WithUnderscorePrefix(false))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(q.GetValues("name"), []string{"R&D"}) || q.GetLimit() != 10 {
		t.Fatalf("validated query: %#v", q)
	}
}

func TestParseEncodingOptions(t *testing.T) {
	q, err := Parse("n%61me%5Beq%5D=R%26D&%5Flimit=%31%30&_sort=%2Bname&_fields=name%2Cid",
		WithKeyValueTransform("name", func(value string) string { return "%" + value + "%" }))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(q.GetValues("name"), []string{"%R&D%"}) || q.GetLimit() != 10 ||
		!reflect.DeepEqual(q.Sort, []ExpressionSort{{Field: "name"}}) || !reflect.DeepEqual(q.Select, []string{"name", "id"}) {
		t.Fatalf("decoded options: %#v", q)
	}

	q, err = Parse("alias=ignored&n%61me%5Beq%5D=R%26D", WithKeyAlias("alias", "name[eq]"))
	if err != nil || !reflect.DeepEqual(q.GetValues("name"), []string{"R&D"}) {
		t.Fatalf("encoded alias priority: %#v, %v", q, err)
	}

	// Programmatic defaults and ParseExpression accept values, not URL input.
	q, err = Parse("", WithKeyDefault("name", "%26+100%"))
	if err != nil || !reflect.DeepEqual(q.GetValues("name"), []string{"%26+100%"}) {
		t.Fatalf("default decoded unexpectedly: %#v, %v", q, err)
	}

	q, err = Parse("%28name=R%26D|name=other%29")
	if err != nil || !reflect.DeepEqual(q.GetValues("name"), []string{"R&D", "other"}) || len(q.Values) != 1 {
		t.Fatalf("encoded grouping: %#v, %v", q, err)
	}
}

func TestParseMalformedEncoding(t *testing.T) {
	for _, raw := range []string{"name=%", "na%me=value", "name=a|other=%GG", "(name=a|other=%2)", "_limit=%GG", "_fields=%GG"} {
		t.Run(raw, func(t *testing.T) {
			if _, err := Parse(raw); err == nil {
				t.Fatal("expected invalid URL escape error")
			}
		})
	}
}
