package query

import (
	"reflect"
	"testing"
)

func TestMarshalText(t *testing.T) {
	q := &Query{
		Select: []string{"id", "name"},
		Where: []Expression{
			&ExpressionLogic{
				Operator: OperatorOr,
				List: []Expression{
					NewExpressionCmp(OperatorEq, "name", "foo"),
					NewExpressionCmp(OperatorEq, "nick", "bar"),
					&ExpressionLogic{
						Operator: OperatorAnd,
						List: []Expression{
							NewExpressionCmp(OperatorEq, "test", "1"),
							NewExpressionCmp(OperatorEq, "test2", "2"),
						},
					},
				},
			},
			NewExpressionCmp(OperatorEq, "age", "1"),
			NewExpressionCmp(OperatorKV, "meta", `{"a":1,"b":2}`),
		},
		Sort: []ExpressionSort{
			{
				Field: "age",
				Desc:  true,
			},
		},
		Offset: ptr(5),
		Limit:  ptr(10),
	}

	b, err := q.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText error: %v", err)
	}

	expected := "_fields=id,name&_sort=age:desc&_limit=10&_offset=5&(name=foo|nick=bar|(test=1&test2=2))&age=1&meta[kv]=eyJhIjoxLCJiIjoyfQ"
	if string(b) != expected {
		t.Fatalf("MarshalText = %s, want %s", string(b), expected)
	}

	unmarshaled, err := Parse(string(b))
	if err != nil {
		t.Fatalf("UnmarshalText error: %v", err)
	}

	if unmarshaled.Limit != nil && q.Limit != nil {
		if *unmarshaled.Limit != *q.Limit {
			t.Fatalf("UnmarshalText() Limit = %d, want %d", *unmarshaled.Limit, *q.Limit)
		}
	}
	if unmarshaled.Offset != nil && q.Offset != nil {
		if *unmarshaled.Offset != *q.Offset {
			t.Fatalf("UnmarshalText() Offset = %d, want %d", *unmarshaled.Offset, *q.Offset)
		}
	}

	if !reflect.DeepEqual(unmarshaled.Where, q.Where) {
		t.Fatalf("UnmarshalText() Where = %v, want %v", unmarshaled.Where, q.Where)
	}

	if !reflect.DeepEqual(unmarshaled.Sort, q.Sort) {
		t.Fatalf("UnmarshalText() Sort = %v, want %v", unmarshaled.Sort, q.Sort)
	}

	if !reflect.DeepEqual(unmarshaled.Select, q.Select) {
		t.Fatalf("UnmarshalText() Select = %v, want %v", unmarshaled.Select, q.Select)
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    *Query
		wantErr bool
	}{
		{
			name:  "test 1",
			value: "(amount=50.12|method=CARD)|name=test",
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"amount": {NewExpressionCmp(OperatorEq, "amount", "50.12")},
					"method": {NewExpressionCmp(OperatorEq, "method", "CARD")},
					"name":   {NewExpressionCmp(OperatorEq, "name", "test")},
				},
				Where: []Expression{
					&ExpressionLogic{
						Operator: OperatorOr,
						List: []Expression{
							&ExpressionLogic{
								Operator: OperatorOr,
								List: []Expression{
									NewExpressionCmp(OperatorEq, "amount", "50.12"),
									NewExpressionCmp(OperatorEq, "method", "CARD"),
								},
							},
							NewExpressionCmp(OperatorEq, "name", "test"),
						},
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseLimitKey(t *testing.T) {
	tests := []struct {
		name  string
		value string
		opts  []OptionQuery
		want  *Query
	}{
		{
			name:  "default mode _limit",
			value: "_limit=10",
			want:  &Query{Limit: ptr(10)},
		},
		{
			name:  "default mode _limit with ignored operator",
			value: "_limit[eq]=10",
			want:  &Query{Limit: ptr(10)},
		},
		{
			name:  "default mode plain limit is a filter, not the limit key",
			value: "limit=10",
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"limit": {NewExpressionCmp(OperatorEq, "limit", "10")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "limit", "10"),
				},
			},
		},
		{
			name:  "no-prefix mode limit",
			value: "limit=10",
			opts:  []OptionQuery{WithUnderscorePrefix(false)},
			want:  &Query{Limit: ptr(10)},
		},
		{
			name:  "no-prefix mode limit with ignored operator",
			value: "limit[eq]=10",
			opts:  []OptionQuery{WithUnderscorePrefix(false)},
			want:  &Query{Limit: ptr(10)},
		},
		{
			name:  "no-prefix mode _limit is a filter, not the limit key",
			value: "_limit=10",
			opts:  []OptionQuery{WithUnderscorePrefix(false)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"_limit": {NewExpressionCmp(OperatorEq, "_limit", "10")},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseWithKeyOperator(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		opts    []OptionQuery
		want    *Query
		wantErr bool
	}{
		{
			name:  "key operator like",
			value: "name=foo",
			opts:  []OptionQuery{WithKeyOperator("name", OperatorLike)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorLike, "name", "foo")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorLike, "name", "foo"),
				},
			},
		},
		{
			name:  "key operator kv with json",
			value: `meta={"a":1}`,
			opts:  []OptionQuery{WithKeyOperator("meta", OperatorKV)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"meta": {NewExpressionCmp(OperatorKV, "meta", `{"a":1}`)},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorKV, "meta", `{"a":1}`),
				},
			},
		},
		{
			name:  "key operator does not override explicit bracket operator",
			value: "name[eq]=foo",
			opts:  []OptionQuery{WithKeyOperator("name", OperatorLike)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", "foo")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", "foo"),
				},
			},
		},
		{
			name:  "key operator only applies to configured key",
			value: "name=foo&age=30",
			opts:  []OptionQuery{WithKeyOperator("name", OperatorILike)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", "foo")},
					"age":  {NewExpressionCmp(OperatorEq, "age", "30")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", "foo"),
					NewExpressionCmp(OperatorEq, "age", "30"),
				},
			},
		},
		{
			name:  "key operator lt with numeric type",
			value: "age=30",
			opts: []OptionQuery{
				WithKeyOperator("age", OperatorLt),
				WithKeyType("age", ValueTypeNumber),
			},
			want: func() *Query {
				expr := NewExpressionCmp(OperatorLt, "age", "30")
				return &Query{
					Values: map[string][]*ExpressionCmp{
						"age": {expr},
					},
					Where: []Expression{expr},
				}
			}(),
		},
		{
			name:  "key operator in parenthesized expression",
			value: "(name=foo|name=bar)",
			opts:  []OptionQuery{WithKeyOperator("name", OperatorLike)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {
						NewExpressionCmp(OperatorLike, "name", "foo"),
						NewExpressionCmp(OperatorLike, "name", "bar"),
					},
				},
				Where: []Expression{
					&ExpressionLogic{
						Operator: OperatorOr,
						List: []Expression{
							NewExpressionCmp(OperatorLike, "name", "foo"),
							NewExpressionCmp(OperatorLike, "name", "bar"),
						},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseWithKeyValueTransform(t *testing.T) {
	wrapPercent := func(v string) string { return "%" + v + "%" }

	tests := []struct {
		name    string
		value   string
		opts    []OptionQuery
		want    *Query
		wantErr bool
	}{
		{
			name:  "value transform alone",
			value: "name=test",
			opts:  []OptionQuery{WithKeyValueTransform("name", wrapPercent)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", "%test%")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", "%test%"),
				},
			},
		},
		{
			name:  "value transform with key operator",
			value: "name=test",
			opts: []OptionQuery{
				WithKeyOperator("name", OperatorLike),
				WithKeyValueTransform("name", wrapPercent),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorLike, "name", "%test%")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorLike, "name", "%test%"),
				},
			},
		},
		{
			name:  "value transform with explicit bracket operator",
			value: "name[like]=test",
			opts:  []OptionQuery{WithKeyValueTransform("name", wrapPercent)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorLike, "name", "%test%")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorLike, "name", "%test%"),
				},
			},
		},
		{
			name:  "value transform only affects configured key",
			value: "name=test&age=30",
			opts:  []OptionQuery{WithKeyValueTransform("name", wrapPercent)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", "%test%")},
					"age":  {NewExpressionCmp(OperatorEq, "age", "30")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", "%test%"),
					NewExpressionCmp(OperatorEq, "age", "30"),
				},
			},
		},
		{
			name:  "value transform in parenthesized expression",
			value: "(name=foo|name=bar)",
			opts: []OptionQuery{
				WithKeyOperator("name", OperatorLike),
				WithKeyValueTransform("name", wrapPercent),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {
						NewExpressionCmp(OperatorLike, "name", "%foo%"),
						NewExpressionCmp(OperatorLike, "name", "%bar%"),
					},
				},
				Where: []Expression{
					&ExpressionLogic{
						Operator: OperatorOr,
						List: []Expression{
							NewExpressionCmp(OperatorLike, "name", "%foo%"),
							NewExpressionCmp(OperatorLike, "name", "%bar%"),
						},
					},
				},
			},
		},
		{
			name:  "value transform with suffix function",
			value: "key=test",
			opts: []OptionQuery{
				WithKeyValueTransform("key", func(v string) string { return v + "x" }),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"key": {NewExpressionCmp(OperatorEq, "key", "testx")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "key", "testx"),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseWithJInOperator(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		opts    []OptionQuery
		want    *Query
		wantErr bool
	}{
		{
			name:  "explicit jin with multiple values",
			value: "tags[jin]=admin,editor",
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"}),
				},
			},
		},
		{
			name:  "explicit jin with single value",
			value: "tags[jin]=admin",
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorJIn, "tags", []string{"admin"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorJIn, "tags", []string{"admin"}),
				},
			},
		},
		{
			name:  "explicit njin with multiple values",
			value: "tags[njin]=admin,editor",
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorNJIn, "tags", []string{"admin", "editor"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorNJIn, "tags", []string{"admin", "editor"}),
				},
			},
		},
		{
			name:  "jin via WithKeyOperator",
			value: "tags=admin,editor",
			opts:  []OptionQuery{WithKeyOperator("tags", OperatorJIn)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"}),
				},
			},
		},
		{
			name:  "njin via WithKeyOperator",
			value: "tags=admin",
			opts:  []OptionQuery{WithKeyOperator("tags", OperatorNJIn)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorNJIn, "tags", []string{"admin"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorNJIn, "tags", []string{"admin"}),
				},
			},
		},
		{
			name:  "jin with other filters",
			value: "tags[jin]=admin,editor&name=foo",
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"})},
					"name": {NewExpressionCmp(OperatorEq, "name", "foo")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"}),
					NewExpressionCmp(OperatorEq, "name", "foo"),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func Test_split(t *testing.T) {
	tests := []struct {
		name  string
		value string
		split byte
		want  []string
	}{
		{
			name:  "test 1",
			value: "name=foo|(test=2&age=1)&nick=bar",
			split: '&',
			want:  []string{"name=foo|(test=2&age=1)", "nick=bar"},
		},
		{
			name:  "test 2",
			value: "(name=foo|nick=bar)&age=1",
			split: '&',
			want:  []string{"(name=foo|nick=bar)", "age=1"},
		},
		{
			name:  "test 3",
			value: "name=foo|(test=2&(age=1|age=2))&nick=bar",
			split: '&',
			want:  []string{"name=foo|(test=2&(age=1|age=2))", "nick=bar"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := split(tt.value, tt.split)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("split() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseWithKey(t *testing.T) {
	wrapPercent := func(v string) string { return "%" + v + "%" }

	tests := []struct {
		name    string
		value   string
		opts    []OptionQuery
		want    *Query
		wantErr bool
	}{
		{
			name:  "WithKey operator only",
			value: "name=foo",
			opts:  []OptionQuery{WithKey("name", KeyOperator(OperatorLike))},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorLike, "name", "foo")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorLike, "name", "foo"),
				},
			},
		},
		{
			name:  "WithKey value transform only",
			value: "name=test",
			opts:  []OptionQuery{WithKey("name", KeyValueTransform(wrapPercent))},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", "%test%")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", "%test%"),
				},
			},
		},
		{
			name:  "WithKey operator and value transform",
			value: "name=test",
			opts: []OptionQuery{
				WithKey("name",
					KeyOperator(OperatorILike),
					KeyValueTransform(wrapPercent),
				),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", "%test%")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", "%test%"),
				},
			},
		},
		{
			name:  "WithKey all three options",
			value: "name=foo,bar",
			opts: []OptionQuery{
				WithKey("name",
					KeyOperator(OperatorILike),
					KeyValueTransform(wrapPercent),
					KeyCommaSplit(),
				),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", []string{"%foo%", "%bar%"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", []string{"%foo%", "%bar%"}),
				},
			},
		},
		{
			name:  "WithKey comma split only",
			value: "name=foo,bar",
			opts:  []OptionQuery{WithKey("name", KeyCommaSplit())},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "WithKey mixed with standalone options",
			value: "name=foo&age=30",
			opts: []OptionQuery{
				WithKey("name", KeyOperator(OperatorILike), KeyValueTransform(wrapPercent)),
				WithKeyOperator("age", OperatorGt),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", "%foo%")},
					"age":  {NewExpressionCmp(OperatorGt, "age", "30")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", "%foo%"),
					NewExpressionCmp(OperatorGt, "age", "30"),
				},
			},
		},
		{
			name:  "WithKey in parenthesized expression",
			value: "(name=foo|name=bar)",
			opts: []OptionQuery{
				WithKey("name",
					KeyOperator(OperatorLike),
					KeyValueTransform(wrapPercent),
				),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {
						NewExpressionCmp(OperatorLike, "name", "%foo%"),
						NewExpressionCmp(OperatorLike, "name", "%bar%"),
					},
				},
				Where: []Expression{
					&ExpressionLogic{
						Operator: OperatorOr,
						List: []Expression{
							NewExpressionCmp(OperatorLike, "name", "%foo%"),
							NewExpressionCmp(OperatorLike, "name", "%bar%"),
						},
					},
				},
			},
		},
		{
			name:  "WithKey multiple keys",
			value: "title=hello&description=world",
			opts: []OptionQuery{
				WithKey("title",
					KeyOperator(OperatorILike),
					KeyValueTransform(wrapPercent),
				),
				WithKey("description",
					KeyOperator(OperatorILike),
					KeyValueTransform(wrapPercent),
				),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"title":       {NewExpressionCmp(OperatorILike, "title", "%hello%")},
					"description": {NewExpressionCmp(OperatorILike, "description", "%world%")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "title", "%hello%"),
					NewExpressionCmp(OperatorILike, "description", "%world%"),
				},
			},
		},
		{
			name:  "WithKey jin operator",
			value: "tags=admin,editor",
			opts:  []OptionQuery{WithKey("tags", KeyOperator(OperatorJIn))},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"}),
				},
			},
		},
		{
			name:  "WithKey does not override explicit bracket operator",
			value: "name[eq]=foo",
			opts:  []OptionQuery{WithKey("name", KeyOperator(OperatorLike))},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", "foo")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", "foo"),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// TestParseWithKeyEquivalence verifies that WithKey produces identical results
// to using the standalone WithKeyOperator, WithKeyValueTransform, and WithCommaSplit functions.
func TestParseWithKeyEquivalence(t *testing.T) {
	wrapPercent := func(v string) string { return "%" + v + "%" }

	tests := []struct {
		name       string
		value      string
		withKey    []OptionQuery
		standalone []OptionQuery
	}{
		{
			name:  "operator equivalence",
			value: "name=foo",
			withKey: []OptionQuery{
				WithKey("name", KeyOperator(OperatorILike)),
			},
			standalone: []OptionQuery{
				WithKeyOperator("name", OperatorILike),
			},
		},
		{
			name:  "value transform equivalence",
			value: "name=foo",
			withKey: []OptionQuery{
				WithKey("name", KeyValueTransform(wrapPercent)),
			},
			standalone: []OptionQuery{
				WithKeyValueTransform("name", wrapPercent),
			},
		},
		{
			name:  "comma split equivalence",
			value: "name=foo,bar",
			withKey: []OptionQuery{
				WithKey("name", KeyCommaSplit()),
			},
			standalone: []OptionQuery{
				WithCommaSplit("name"),
			},
		},
		{
			name:  "all three combined equivalence",
			value: "name=foo,bar",
			withKey: []OptionQuery{
				WithKey("name",
					KeyOperator(OperatorILike),
					KeyValueTransform(wrapPercent),
					KeyCommaSplit(),
				),
			},
			standalone: []OptionQuery{
				WithKeyOperator("name", OperatorILike),
				WithKeyValueTransform("name", wrapPercent),
				WithCommaSplit("name"),
			},
		},
		{
			name:  "multiple keys equivalence",
			value: "title=hello&description=world",
			withKey: []OptionQuery{
				WithKey("title", KeyOperator(OperatorILike), KeyValueTransform(wrapPercent)),
				WithKey("description", KeyOperator(OperatorILike), KeyValueTransform(wrapPercent)),
			},
			standalone: []OptionQuery{
				WithKeyOperator("title", OperatorILike),
				WithKeyValueTransform("title", wrapPercent),
				WithKeyOperator("description", OperatorILike),
				WithKeyValueTransform("description", wrapPercent),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotWithKey, err := Parse(tt.value, tt.withKey...)
			if err != nil {
				t.Fatalf("Parse() with WithKey error = %v", err)
			}

			gotStandalone, err := Parse(tt.value, tt.standalone...)
			if err != nil {
				t.Fatalf("Parse() with standalone error = %v", err)
			}

			if !reflect.DeepEqual(gotWithKey, gotStandalone) {
				t.Errorf("WithKey result = %#v, standalone result = %#v", gotWithKey, gotStandalone)
			}
		})
	}
}

func TestParseWithCommaSplit(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		opts    []OptionQuery
		want    *Query
		wantErr bool
	}{
		{
			name:  "ilike with comma split",
			value: "name[ilike]=foo,bar",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "like with comma split",
			value: "name[like]=foo,bar",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorLike, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorLike, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "nlike with comma split",
			value: "name[nlike]=foo,bar",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorNLike, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorNLike, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "nilike with comma split",
			value: "name[nilike]=foo,bar",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorNILike, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorNILike, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "eq with comma split",
			value: "name=foo,bar",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "ne with comma split",
			value: "name[ne]=foo,bar",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorNe, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorNe, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "comma split does not affect non-configured key",
			value: "name[ilike]=foo,bar&age=1,2",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"})},
					"age":  {NewExpressionCmp(OperatorIn, "age", []string{"1", "2"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"}),
					NewExpressionCmp(OperatorIn, "age", []string{"1", "2"}),
				},
			},
		},
		{
			name:  "comma split with single value stays string",
			value: "name[ilike]=foo",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", "foo")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", "foo"),
				},
			},
		},
		{
			name:  "comma split does not affect in operator",
			value: "name[in]=foo,bar",
			opts:  []OptionQuery{WithCommaSplit("name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorIn, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorIn, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "comma split does not affect jin operator",
			value: "tags[jin]=admin,editor",
			opts:  []OptionQuery{WithCommaSplit("tags")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"tags": {NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorJIn, "tags", []string{"admin", "editor"}),
				},
			},
		},
		{
			name:  "comma split with key operator ilike",
			value: "name=foo,bar",
			opts: []OptionQuery{
				WithKeyOperator("name", OperatorILike),
				WithCommaSplit("name"),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"}),
				},
			},
		},
		{
			name:  "comma split with key operator and value transform",
			value: "name=foo,bar",
			opts: []OptionQuery{
				WithKeyOperator("name", OperatorILike),
				WithKeyValueTransform("name", func(v string) string { return "%" + v + "%" }),
				WithCommaSplit("name"),
			},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorILike, "name", []string{"%foo%", "%bar%"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", []string{"%foo%", "%bar%"}),
				},
			},
		},
		{
			name:  "comma split with multiple configured keys",
			value: "name[ilike]=foo,bar&title[like]=baz,qux",
			opts:  []OptionQuery{WithCommaSplit("name", "title")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name":  {NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"})},
					"title": {NewExpressionCmp(OperatorLike, "title", []string{"baz", "qux"})},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorILike, "name", []string{"foo", "bar"}),
					NewExpressionCmp(OperatorLike, "title", []string{"baz", "qux"}),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseKeyAlias(t *testing.T) {
	tests := []struct {
		name  string
		value string
		opts  []OptionQuery
		want  *Query
	}{
		{
			name:  "alias to underscore custom key",
			value: "total=5",
			opts:  []OptionQuery{WithKeyAlias("total", "_total")},
			want: &Query{
				// alias is rewritten to _total: stored in Values but skipped from Where.
				Values: map[string][]*ExpressionCmp{
					"_total": {NewExpressionCmp(OperatorEq, "_total", "5")},
				},
			},
		},
		{
			name:  "alias to limit key",
			value: "limit=10",
			opts:  []OptionQuery{WithKeyAlias("limit", "_limit")},
			want: &Query{
				Limit: ptr(10),
			},
		},
		{
			name:  "alias to special sort key",
			value: "order=age:desc",
			opts:  []OptionQuery{WithKeyAlias("order", "_sort")},
			want: &Query{
				Sort: []ExpressionSort{{Field: "age", Desc: true}},
			},
		},
		{
			name:  "target key has priority over alias",
			value: "total=5&_total=9",
			opts:  []OptionQuery{WithKeyAlias("total", "_total")},
			want: &Query{
				// _total is present, so the alias is ignored and only _total is kept.
				Values: map[string][]*ExpressionCmp{
					"_total": {NewExpressionCmp(OperatorEq, "_total", "9")},
				},
			},
		},
		{
			name:  "alias preserves bracket operator",
			value: "total[gte]=3",
			opts:  []OptionQuery{WithKeyAlias("total", "_total")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"_total": {NewExpressionCmp(OperatorGte, "_total", "3")},
				},
			},
		},
		{
			name:  "alias preserves input operator for date field",
			value: "insert[gte]=2026-01-01",
			opts:  []OptionQuery{WithKeyAlias("insert", "insert_date")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"insert_date": {NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01"),
				},
			},
		},
		{
			name:  "alias to non-underscore key stays in where",
			value: "q=foo",
			opts:  []OptionQuery{WithKeyAlias("q", "name")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"name": {NewExpressionCmp(OperatorEq, "name", "foo")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "name", "foo"),
				},
			},
		},
		{
			name:  "multiple alias pairs",
			value: "size=10&from=5",
			opts:  []OptionQuery{WithKeyAlias("size", "_limit", "from", "_offset")},
			want: &Query{
				Limit:  ptr(10),
				Offset: ptr(5),
			},
		},
		{
			name:  "no-prefix mode alias to limit",
			value: "size=10",
			opts:  []OptionQuery{WithUnderscorePrefix(false), WithKeyAlias("size", "limit")},
			want: &Query{
				Limit: ptr(10),
			},
		},
		{
			name:  "alias to _limit and _offset in default mode",
			value: "size=10&from=5",
			opts: []OptionQuery{WithKeyAlias(
				"size", "_limit",
				"from", "_offset",
			)},
			want: &Query{
				Limit:  ptr(10),
				Offset: ptr(5),
			},
		},
		{
			name:  "no-prefix alias to limit and offset with operator carry",
			value: "size[gte]=10&from[lt]=5",
			opts: []OptionQuery{WithUnderscorePrefix(false), WithKeyAlias(
				"size", "limit",
				"from", "offset",
			)},
			want: &Query{
				Limit:  ptr(10),
				Offset: ptr(5),
			},
		},
		{
			name:  "alias input operator routes to limit",
			value: "size[gte]=10",
			opts:  []OptionQuery{WithKeyAlias("size", "_limit")},
			want: &Query{
				Limit: ptr(10),
			},
		},
		{
			name:  "alias input operator routes to offset",
			value: "from[lt]=5",
			opts:  []OptionQuery{WithKeyAlias("from", "_offset")},
			want: &Query{
				Offset: ptr(5),
			},
		},
		{
			name:  "alias input operator routes to fields",
			value: "cols[in]=a,b",
			opts:  []OptionQuery{WithKeyAlias("cols", "_fields")},
			want: &Query{
				Select: []string{"a", "b"},
			},
		},
		{
			name:  "alias input operator routes to sort",
			value: "order[eq]=age:desc",
			opts:  []OptionQuery{WithKeyAlias("order", "_sort")},
			want: &Query{
				Sort: []ExpressionSort{{Field: "age", Desc: true}},
			},
		},
		{
			name:  "operator on special key is ignored",
			value: "_limit[eq]=10",
			want: &Query{
				Limit: ptr(10),
			},
		},
		{
			name:  "aliases with fixed operators",
			value: "insert_from=2026-01-01&insert_to=2026-01-31",
			opts: []OptionQuery{WithKeyAlias(
				"insert_from", "insert_date[gte]",
				"insert_to", "insert_date[lte]",
			)},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"insert_date": {
						NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01"),
						NewExpressionCmp(OperatorLte, "insert_date", "2026-01-31"),
					},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01"),
					NewExpressionCmp(OperatorLte, "insert_date", "2026-01-31"),
				},
			},
		},
		{
			name:  "fixed alias operator overrides input operator",
			value: "insert_from[lt]=2026-01-01",
			opts:  []OptionQuery{WithKeyAlias("insert_from", "insert_date[gte]")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"insert_date": {NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01"),
				},
			},
		},
		{
			name:  "exact operator target has priority over alias",
			value: "insert_from=2026-01-01&insert_date[gte]=2026-02-01",
			opts:  []OptionQuery{WithKeyAlias("insert_from", "insert_date[gte]")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"insert_date": {NewExpressionCmp(OperatorGte, "insert_date", "2026-02-01")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorGte, "insert_date", "2026-02-01"),
				},
			},
		},
		{
			name:  "different target operator coexists with alias",
			value: "insert_from=2026-01-01&insert_date[lte]=2026-01-31",
			opts:  []OptionQuery{WithKeyAlias("insert_from", "insert_date[gte]")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"insert_date": {
						NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01"),
						NewExpressionCmp(OperatorLte, "insert_date", "2026-01-31"),
					},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorGte, "insert_date", "2026-01-01"),
					NewExpressionCmp(OperatorLte, "insert_date", "2026-01-31"),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseKeyDefault(t *testing.T) {
	tests := []struct {
		name  string
		value string
		opts  []OptionQuery
		want  *Query
	}{
		{
			name:  "default applied when key missing",
			value: "",
			opts:  []OptionQuery{WithKeyDefault("_total", "true")},
			want: &Query{
				// underscore key: stored in Values, skipped from Where.
				Values: map[string][]*ExpressionCmp{
					"_total": {NewExpressionCmp(OperatorEq, "_total", "true")},
				},
			},
		},
		{
			name:  "explicit value wins over default",
			value: "_total=false",
			opts:  []OptionQuery{WithKeyDefault("_total", "true")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"_total": {NewExpressionCmp(OperatorEq, "_total", "false")},
				},
			},
		},
		{
			name:  "alias value wins over default",
			value: "total=false",
			opts:  []OptionQuery{WithKeyAlias("total", "_total"), WithKeyDefault("_total", "true")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"_total": {NewExpressionCmp(OperatorEq, "_total", "false")},
				},
			},
		},
		{
			name:  "default on non-underscore key stays in where",
			value: "",
			opts:  []OptionQuery{WithKeyDefault("status", "active")},
			want: &Query{
				Values: map[string][]*ExpressionCmp{
					"status": {NewExpressionCmp(OperatorEq, "status", "active")},
				},
				Where: []Expression{
					NewExpressionCmp(OperatorEq, "status", "active"),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.value, tt.opts...)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
