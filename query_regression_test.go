package query

import (
	"slices"
	"testing"
)

func TestGetValuesRegressionSupportedTypes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []any
		want   []string
	}{
		{"missing", nil, nil},
		{"null", []any{nil}, nil},
		{"true", []any{true}, []string{"true"}},
		{"false", []any{false}, []string{"false"}},
		{"bool_list", []any{[]bool{false, true}}, []string{"false", "true"}},
		{"empty_lists", []any{[]string{}, []bool{}}, nil},
		{"mixed", []any{nil, []string{}, []bool{}, false, []string{"X", "Y"}, nil, true}, []string{"false", "X", "Y", "true"}},
		{"empty_string_first", []any{"", "X"}, []string{"", "X"}},
	} {
		for _, getter := range []string{"GetValues", "GetValue"} {
			t.Run(tc.name+"/"+getter, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Errorf("%s panicked: %v", getter, p)
					}
				}()
				q := New()
				for _, value := range tc.values {
					q.AddWhere(NewExpressionCmp(OperatorEq, "member", value))
				}
				if getter == "GetValues" {
					if got := q.GetValues("member"); !slices.Equal(got, tc.want) {
						t.Errorf("GetValues() = %v, want %v", got, tc.want)
					}
				} else {
					want := ""
					if len(tc.want) > 0 {
						want = tc.want[0]
					}
					if got := q.GetValue("member"); got != want {
						t.Errorf("GetValue() = %q, want %q", got, want)
					}
				}
			})
		}
	}
}
