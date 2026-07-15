package query

type optionQuery struct {
	DefaultOffset *uint64
	DefaultLimit  *uint64

	Value          map[string]*ExpressionCmp
	Skip           map[string]struct{}
	SkipUnderscore bool

	UnderscorePrefix *bool

	KeyType           map[string]ValueType
	KeyOperator       map[string]operatorCmpType
	KeyValueTransform map[string]func(string) string
	CommaSplit        map[string]struct{}

	Alias   map[string]string
	Default map[string]string
}

type OptionQuery func(*optionQuery)

// WithDefaultOffset sets the default offset value.
func WithDefaultOffset(offset uint64) OptionQuery {
	return func(o *optionQuery) {
		o.DefaultOffset = &offset
	}
}

// WithDefaultLimit sets the default limit value.
func WithDefaultLimit(limit uint64) OptionQuery {
	return func(o *optionQuery) {
		o.DefaultLimit = &limit
	}
}

// WithExpressionCmp sets the expression comparison for a given key.
func WithExpressionCmp(key string, value *ExpressionCmp) OptionQuery {
	return func(o *optionQuery) {
		if o.Value == nil {
			o.Value = make(map[string]*ExpressionCmp)
		}

		o.Value[key] = value
	}
}

// WithSkipExpressionCmp sets the keys to be skipped in the query.
func WithSkipExpressionCmp(key ...string) OptionQuery {
	return func(o *optionQuery) {
		if o.Skip == nil {
			o.Skip = make(map[string]struct{})
		}

		for _, k := range key {
			o.Skip[k] = struct{}{}
		}
	}
}

// WithSkipUnderscore sets whether to skip keys starting with underscore.
//   - Default is true.
func WithSkipUnderscore(v bool) OptionQuery {
	return func(o *optionQuery) {
		o.SkipUnderscore = v
	}
}

// WithUnderscorePrefix sets whether the special query keys use an underscore prefix.
//   - Default is true: _limit, _offset, _sort, _fields.
//   - When set to false: limit, offset, sort, fields.
func WithUnderscorePrefix(v bool) OptionQuery {
	return func(o *optionQuery) {
		o.UnderscorePrefix = &v
	}
}

func WithKeyType(key string, valueType ValueType) OptionQuery {
	return func(o *optionQuery) {
		if o.KeyType == nil {
			o.KeyType = make(map[string]ValueType)
		}

		o.KeyType[key] = valueType
	}
}

// WithKeyValueTransform sets a value transform function for a given key.
// The function is applied to the raw value string before parsing, regardless of whether a bracket operator is present.
//   - For example, WithKeyValueTransform("name", func(v string) string { return "%" + v + "%" }) will parse "name=foo" as name=%foo%.
func WithKeyValueTransform(key string, fn func(string) string) OptionQuery {
	return func(o *optionQuery) {
		if o.KeyValueTransform == nil {
			o.KeyValueTransform = make(map[string]func(string) string)
		}

		o.KeyValueTransform[key] = fn
	}
}

// WithKeyOperator sets the default operator for a given key when no bracket operator is specified.
//   - For example, WithKeyOperator("name", OperatorLike) will parse "name=foo" as "name[like]=foo".
func WithKeyOperator(key string, operator operatorCmpType) OptionQuery {
	return func(o *optionQuery) {
		if o.KeyOperator == nil {
			o.KeyOperator = make(map[string]operatorCmpType)
		}

		o.KeyOperator[key] = operator
	}
}

// WithCommaSplit enables comma-separated value splitting for the given keys.
// When enabled, values containing commas are split and combined with OR (for positive operators)
// or AND (for negated operators like ne, nlike, nilike).
//
// This applies to all operators except in, nin, jin, njin (which already handle commas natively),
// and is, not, kv (which are single-value or special-format operators).
//
//   - For example, WithCommaSplit("name") will parse "name[ilike]=%foo%,%bar%" as
//     (name ILIKE '%foo%' OR name ILIKE '%bar%').
//   - For negated operators: "name[nlike]=%foo%,%bar%" becomes
//     (name NOT LIKE '%foo%' AND name NOT LIKE '%bar%').
func WithCommaSplit(keys ...string) OptionQuery {
	return func(o *optionQuery) {
		if o.CommaSplit == nil {
			o.CommaSplit = make(map[string]struct{})
		}

		for _, key := range keys {
			o.CommaSplit[key] = struct{}{}
		}
	}
}

// WithKeyAlias registers key aliases. Arguments are read in pairs of (alias, target):
// when the alias key appears in the query it is rewritten to the target key before
// parsing, as if the alias had never existed.
//
// This works for the special keys (limit, offset, sort, fields) and any custom key,
// e.g. mapping "total" to "_total".
//
// A target may include a fixed bracket operator. The target operator takes priority
// if the input alias also contains an operator. An exact target expression has
// priority when both the alias and its target are present in the same query.
//
//	query.WithKeyAlias("total", "_total", "size", "_limit", "insert_from", "insert_date[gte]")
//	// "total=true"       -> "_total=true"
//	// "size=10"          -> "_limit=10"
//	// "insert_from=date" -> "insert_date[gte]=date"
//	// "total=true&_total=false" -> "_total=false" (target wins)
func WithKeyAlias(pairs ...string) OptionQuery {
	return func(o *optionQuery) {
		if o.Alias == nil {
			o.Alias = make(map[string]string)
		}

		for i := 0; i+1 < len(pairs); i += 2 {
			o.Alias[pairs[i]] = pairs[i+1]
		}
	}
}

// WithKeyDefault sets a default value for a key. If the key is not present in the
// query after parsing (including alias resolution), the default value is applied as
// if it had been sent.
//
// The value is parsed the same way as a normal key=value pair, so per-key operators,
// value transforms and comma splitting also apply.
//
//	query.WithKeyDefault("_total", "true")
//	// ""            -> "_total=true" (default applied)
//	// "_total=false" -> "_total=false" (explicit value wins)
func WithKeyDefault(key, value string) OptionQuery {
	return func(o *optionQuery) {
		if o.Default == nil {
			o.Default = make(map[string]string)
		}

		o.Default[key] = value
	}
}

// KeyOption is a functional option scoped to a single key, used with WithKey.
type KeyOption func(key string, o *optionQuery)

// KeyOperator sets the default operator for the key when no bracket operator is specified.
//   - For example, KeyOperator(OperatorILike) will parse "name=foo" as "name[ilike]=foo".
func KeyOperator(op operatorCmpType) KeyOption {
	return func(key string, o *optionQuery) {
		if o.KeyOperator == nil {
			o.KeyOperator = make(map[string]operatorCmpType)
		}

		o.KeyOperator[key] = op
	}
}

// KeyValueTransform sets a value transform function for the key.
// The function is applied to the raw value string before parsing.
//   - For example, KeyValueTransform(func(v string) string { return "%" + v + "%" }) will parse "name=foo" as name=%foo%.
func KeyValueTransform(fn func(string) string) KeyOption {
	return func(key string, o *optionQuery) {
		if o.KeyValueTransform == nil {
			o.KeyValueTransform = make(map[string]func(string) string)
		}

		o.KeyValueTransform[key] = fn
	}
}

// KeyCommaSplit enables comma-separated value splitting for the key.
// When enabled, values containing commas are split and combined with OR (for positive operators)
// or AND (for negated operators like ne, nlike, nilike).
func KeyCommaSplit() KeyOption {
	return func(key string, o *optionQuery) {
		if o.CommaSplit == nil {
			o.CommaSplit = make(map[string]struct{})
		}

		o.CommaSplit[key] = struct{}{}
	}
}

// WithKey groups multiple key-scoped options for a single key.
// This is a convenience wrapper that applies each KeyOption to the given key.
//
//	query.WithKey("title",
//	    query.KeyOperator(query.OperatorILike),
//	    query.KeyValueTransform(func(v string) string { return "%" + v + "%" }),
//	    query.KeyCommaSplit(),
//	)
func WithKey(key string, opts ...KeyOption) OptionQuery {
	return func(o *optionQuery) {
		for _, opt := range opts {
			opt(key, o)
		}
	}
}
