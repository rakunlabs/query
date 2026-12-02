package query

import "testing"

func TestValidationRegressionRepresentations(t *testing.T) {
	rules := []struct {
		name      string
		opt       optionValidateFunc
		good, bad string
	}{
		{"min", WithMin("2"), "3", "1"},
		{"max", WithMax("4"), "3", "5"},
		{"in", WithIn("X", "Y"), "X", "Z"},
		{"notin", WithNotIn("Z"), "X", "Z"},
	}
	for _, rule := range rules {
		v, err := NewValidator(WithValue("member", rule.opt))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, raw string
			opts      []OptionQuery
			wantErr   bool
		}{
			{"scalar_eq", "member=" + rule.good, nil, false},
			{"scalar_in", "member[in]=" + rule.good, nil, false},
			{"list_in", "member[in]=" + rule.good + "," + rule.good, nil, false},
			{"list_eq", "member=" + rule.good + "," + rule.good, []OptionQuery{WithCommaSplit("member")}, false},
			{"bad_scalar_in", "member[in]=" + rule.bad, nil, true},
			{"bad_list_in", "member[in]=" + rule.good + "," + rule.bad, nil, true},
			{"bad_list_eq", "member=" + rule.good + "," + rule.bad, []OptionQuery{WithCommaSplit("member")}, true},
			{"later_eq", "member=" + rule.good + "|member=" + rule.bad, nil, true},
			{"later_in", "member=" + rule.good + "," + rule.good + "|member=" + rule.bad, nil, true},
			{"all_valid", "member=" + rule.good + "|member=" + rule.good, nil, false},
		} {
			t.Run(rule.name+"/"+tc.name, func(t *testing.T) {
				q, err := Parse(tc.raw, tc.opts...)
				if err != nil {
					t.Fatal(err)
				}
				if err := q.Validate(v); (err != nil) != tc.wantErr {
					t.Errorf("Validate(%q) = %v, wantErr %v", tc.raw, err, tc.wantErr)
				}
			})
		}
	}
}

func TestValidationRegressionPresence(t *testing.T) {
	for _, tc := range []struct {
		name, raw             string
		opts                  []OptionQuery
		requiredErr, emptyErr bool
	}{
		{"missing", "", nil, true, true},
		{"empty", "member=", nil, false, true},
		{"null", "member[is]=null", nil, true, true},
		{"true", "member=true", []OptionQuery{WithKeyType("member", ValueTypeBoolean)}, false, false},
		{"false", "member=false", []OptionQuery{WithKeyType("member", ValueTypeBoolean)}, false, false},
		{"bool_list", "member=true,false", []OptionQuery{WithKeyType("member", ValueTypeBoolean)}, false, false},
	} {
		for _, rule := range []struct {
			name    string
			opt     optionValidateFunc
			wantErr bool
		}{
			{"required", WithRequired(), tc.requiredErr},
			{"notempty", WithNotEmpty(), tc.emptyErr},
		} {
			t.Run(tc.name+"/"+rule.name, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Errorf("Validate panicked: %v", p)
					}
				}()
				q, err := Parse(tc.raw, tc.opts...)
				if err != nil {
					t.Fatal(err)
				}
				v, err := NewValidator(WithValue("member", rule.opt))
				if err != nil {
					t.Fatal(err)
				}
				if err := q.Validate(v); (err != nil) != rule.wantErr {
					t.Errorf("Validate() = %v, wantErr %v", err, rule.wantErr)
				}
			})
		}
	}
}

func TestValidationRegressionExistingScope(t *testing.T) {
	for _, rule := range []struct {
		name string
		opt  optionValidateFunc
		// listRule rejects operators other than eq and in, which could match
		// values outside an allow list or inside a deny list.
		listRule bool
	}{
		{"min", WithMin("2"), false},
		{"max", WithMax("4"), false},
		{"in", WithIn("3"), true},
		{"notin", WithNotIn("5"), true},
	} {
		v, err := NewValidator(WithValue("member", rule.opt))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name    string
			op      operatorCmpType
			value   any
			wantErr bool
		}{
			{"null_eq", OperatorEq, nil, false},
			{"null_in", OperatorIn, nil, false},
			{"empty_eq", OperatorEq, []string{}, false},
			{"empty_in", OperatorIn, []string{}, false},
			{"bool_eq", OperatorEq, true, true},
			{"bool_in", OperatorIn, []bool{false}, true},
			{"unsupported_eq", OperatorEq, 3, true},
			{"unsupported_in", OperatorIn, 3, true},
			{"ne_ignored", OperatorNe, "invalid", false},
			{"nin_ignored", OperatorNIn, "invalid", false},
		} {
			t.Run(rule.name+"/"+tc.name, func(t *testing.T) {
				wantErr := tc.wantErr
				if rule.listRule && (tc.op == OperatorNe || tc.op == OperatorNIn) {
					wantErr = true
				}
				q := New().AddWhere(NewExpressionCmp(tc.op, "member", tc.value))
				if err := q.Validate(v); (err != nil) != wantErr {
					t.Errorf("Validate() = %v, wantErr %v", err, wantErr)
				}
			})
		}
	}
}
