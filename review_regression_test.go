package query

import (
	"reflect"
	"strings"
	"testing"
)

func TestValidateLimitMaxReplacesUnlimited(t *testing.T) {
	v, err := NewValidator(WithLimit(WithMax("100")))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		raw  string
		opts []OptionQuery
		want uint64
	}{
		{"_limit=0", nil, 100},
		{"_limit=0", []OptionQuery{WithDefaultLimit(20)}, 100},
		{"", nil, 100},
		{"", []OptionQuery{WithDefaultLimit(20)}, 20},
		{"_limit=50", nil, 50},
		{"_limit=100", nil, 100},
	} {
		q, err := ParseWithValidator(tc.raw, v, tc.opts...)
		if err != nil {
			t.Fatalf("%q: %v", tc.raw, err)
		}
		if q.GetLimit() != tc.want {
			t.Errorf("%q: limit = %d, want %d", tc.raw, q.GetLimit(), tc.want)
		}
	}
	if _, err := ParseWithValidator("_limit=101", v); err == nil {
		t.Error("limit above max must still be rejected")
	}

	// The lowest max wins when several are configured.
	v, err = NewValidator(WithLimit(WithMax("100"), WithMax("30")))
	if err != nil {
		t.Fatal(err)
	}
	if q, err := ParseWithValidator("_limit=0", v); err != nil || q.GetLimit() != 30 {
		t.Errorf("lowest max: %v, %v", q, err)
	}

	// Without a max, zero still means no limit.
	v, err = NewValidator(WithLimit(WithMin("0")))
	if err != nil {
		t.Fatal(err)
	}
	if q, err := ParseWithValidator("_limit=0", v); err != nil || q.GetLimit() != 0 {
		t.Errorf("no max: %v, %v", q, err)
	}

	// A max beyond the SQL bigint range is not injected as a limit.
	v, _ = NewValidator(WithLimit(WithMax("1e30")))
	if q, err := ParseWithValidator("_limit=0", v); err != nil || q.GetLimit() != 0 {
		t.Errorf("huge max: %v, %v", q, err)
	}

	// The shared parser default must not be modified.
	v, _ = NewValidator(WithLimit(WithMax("100")))
	p := NewParser(WithDefaultLimit(0))
	for range 2 {
		if q, err := p.ParseWithValidator("", v); err != nil || q.GetLimit() != 100 {
			t.Fatalf("parser default: %v, %v", q, err)
		}
	}
	if *p.options.DefaultLimit != 0 {
		t.Fatal("parser default limit changed")
	}
}

func TestValidateListRulesRejectOtherOperators(t *testing.T) {
	for _, rule := range []struct {
		name string
		opt  optionValidateFunc
	}{
		{"in", WithIn("active")},
		{"notin", WithNotIn("deleted")},
	} {
		v, err := NewValidator(WithValue("status", rule.opt))
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range []string{"status[ne]=active", "status[like]=%25", "status[nin]=active", "status[gt]=a", "status[is]=", "status=active|status[ilike]=%25"} {
			if _, err := ParseWithValidator(raw, v); err == nil {
				t.Errorf("%s: %q must be rejected", rule.name, raw)
			}
		}
		for _, raw := range []string{"status=active", "status[in]=active", "status[eq]=active", "status=active,active"} {
			if _, err := ParseWithValidator(raw, v); err != nil {
				t.Errorf("%s: %q: %v", rule.name, raw, err)
			}
		}
	}
}

func TestParseUnbalancedParentheses(t *testing.T) {
	for _, raw := range []string{"name=%28&tenant=1&_limit=5", "name=(&tenant=1&_limit=5", "name=%29&tenant=1&_limit=5", "name=a)(&tenant=1&_limit=5"} {
		q, err := Parse(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if q.GetValue("tenant") != "1" || q.GetLimit() != 5 {
			t.Errorf("%q: later parameters swallowed: where=%v limit=%d", raw, q.Where, q.GetLimit())
		}
	}

	q, err := Parse("(a=1)|(b=2)")
	if err != nil {
		t.Fatal(err)
	}
	if q.GetValue("a") != "1" || q.GetValue("b") != "2" {
		t.Errorf("(a=1)|(b=2): %v", q.Where)
	}

	// A stray parenthesis must not break a valid group elsewhere in the query.
	for _, raw := range []string{"(a=1&b=2)&name=%28", "name=%29&(a=1&b=2)", "name=%28&(a=1|b=2)&tenant=1"} {
		q, err := Parse(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if len(q.Where) < 2 || q.GetValue("a") != "1" || q.GetValue("b") != "2" {
			t.Errorf("%q: group broken: %v", raw, q.Where)
		}
		for _, w := range q.Where {
			if cmp, ok := w.(*ExpressionCmp); ok && cmp.Field == "name" && cmp.Value != "(" && cmp.Value != ")" {
				t.Errorf("%q: name = %#v", raw, cmp.Value)
			}
		}
	}

	// Balanced grouping keeps working, including encoded parentheses.
	for _, raw := range []string{"(name=foo|name=bar)&age=1", "%28name=foo|name=bar%29&age=1"} {
		q, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if len(q.Where) != 2 || !reflect.DeepEqual(q.GetValues("name"), []string{"foo", "bar"}) {
			t.Errorf("%q: %v", raw, q.Where)
		}
	}
}

func TestParseSortPlusPrefix(t *testing.T) {
	for _, raw := range []string{"_sort=+age,-name", "_sort=%2Bage,-name"} {
		q, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if want := []ExpressionSort{{Field: "age"}, {Field: "name", Desc: true}}; !reflect.DeepEqual(q.Sort, want) {
			t.Errorf("%q: %+v", raw, q.Sort)
		}
	}
}

func TestGetValuesNonStringNoPanic(t *testing.T) {
	q, err := Parse("", WithExpressionCmp("tenant", NewExpressionCmp(OperatorEq, "tenant", 42)))
	if err != nil {
		t.Fatal(err)
	}
	if got := q.GetValues("tenant"); !reflect.DeepEqual(got, []string{"42"}) {
		t.Errorf("GetValues = %v", got)
	}
	if got := q.GetValue("tenant"); got != "42" {
		t.Errorf("GetValue = %q", got)
	}
	v, _ := NewValidator(WithValue("tenant", WithRequired(), WithNotEmpty()))
	if err := q.Validate(v); err != nil {
		t.Error(err)
	}
}

func TestValidateErrorShowsNumber(t *testing.T) {
	v, _ := NewValidator(WithLimit(WithMax("100")), WithOffset(WithMin("5")))
	for raw, want := range map[string]string{"_limit=500": "limit [500]", "_offset=1": "offset [1]"} {
		if _, err := ParseWithValidator(raw, v); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", raw, err, want)
		}
	}
}
