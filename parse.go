package query

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	keyFields = "_fields"
	keySort   = "_sort"
	keyLimit  = "_limit"
	keyOffset = "_offset"

	keyFieldsNoPrefix = "fields"
	keySortNoPrefix   = "sort"
	keyLimitNoPrefix  = "limit"
	keyOffsetNoPrefix = "offset"
)

func ParseWithValidator(query string, validator *Validator, opts ...OptionQuery) (*Query, error) {
	q, err := Parse(query, opts...)
	if err != nil {
		return nil, err
	}

	if validator == nil {
		return q, nil
	}

	if err := q.Validate(validator); err != nil {
		return nil, err
	}

	return q, nil
}

// Parse parses a query string into a Query struct.
func Parse(query string, opts ...OptionQuery) (*Query, error) {
	o := &optionQuery{
		SkipUnderscore: true,
	}
	for _, opt := range opts {
		opt(o)
	}

	return parseQuery(query, o, false)
}

// copyValues isolates reusable parser results while preserving legacy Parse's
// pointer-sharing behavior for configured defaults and injected comparisons.
func parseQuery(query string, o *optionQuery, copyValues bool) (*Query, error) {
	// Determine the effective key names based on the underscore prefix option.
	kFields, kSort, kLimit, kOffset := keyFields, keySort, keyLimit, keyOffset
	if o.UnderscorePrefix != nil && !*o.UnderscorePrefix {
		kFields = keyFieldsNoPrefix
		kSort = keySortNoPrefix
		kLimit = keyLimitNoPrefix
		kOffset = keyOffsetNoPrefix
	}

	result := New()

	// Encoded parentheses have historically been accepted as grouping syntax.
	// Keep values encoded until after splitting logical operators so an escaped
	// ampersand or pipe cannot introduce another filter.
	query = strings.ReplaceAll(query, "%28", "(")
	query = strings.ReplaceAll(query, "%29", ")")

	pairs := split(query, '&')

	// Pre-scan the top-level keys so aliasing can give priority to an exact target
	// expression that is already present in the query.
	var presentKeys map[string]struct{}
	if len(o.Alias) > 0 {
		presentKeys = make(map[string]struct{}, len(pairs))
		for _, pair := range pairs {
			if pair == "" || isParenthesesAny(pair) {
				continue
			}

			key, _, _ := strings.Cut(pair, "=")
			key, err := url.QueryUnescape(key)
			if err != nil {
				return nil, err
			}
			presentKeys[key] = struct{}{}
		}
	}

	// Split the query by & to get key-value pairs
	for _, pair := range pairs {
		// Handle each parameter
		if pair == "" {
			continue
		}

		if isParenthesesAny(pair) {
			// Handle standalone parentheses expression
			exprs, err := parseFilter(pair, o.KeyType, o.KeyOperator, o.KeyValueTransform, o.CommaSplit)
			if err != nil {
				return nil, err
			}

			var expr Expression
			switch length := len(exprs); {
			case length > 1:
				expr = &ExpressionLogic{
					Operator: OperatorAnd,
					List:     exprs,
				}
			case length == 1:
				expr = exprs[0]
			default:
				continue
			}

			processed := resultAddExpr(result, expr, o)
			if processed != nil {
				result.Where = append(result.Where, processed)
			}

			continue
		}

		key, value, _ := strings.Cut(pair, "=")
		key, err := url.QueryUnescape(key)
		if err != nil {
			return nil, err
		}

		// Apply key aliasing: rewrite the alias key to its target key, unless the
		// exact target expression is already present in the query. An operator on
		// the alias target is fixed and takes priority over an operator in the input.
		if presentKeys != nil {
			field := getKey(key)
			if target, ok := o.Alias[field]; ok {
				targetKey := target
				if _, _, hasOperator := parseFieldWithOperator(target); !hasOperator {
					targetKey += key[len(field):]
				}

				if _, exists := presentKeys[targetKey]; exists {
					continue
				}

				key = targetKey
			}
		}

		// Match the reserved keys by their field name so that a bracket operator on
		// the key (typed directly as "_limit[eq]=10" or carried over from an alias
		// input such as "size[gte]=10") still routes to the special handling instead
		// of silently becoming a filter value.
		field := getKey(key)
		if field == kSort {
			// A raw "+" is the ascending prefix, not an encoded space.
			value = strings.ReplaceAll(value, "+", "%2B")
		}
		if field == kFields || field == kSort || field == kLimit || field == kOffset {
			value, err = url.QueryUnescape(value)
			if err != nil {
				return nil, err
			}
		}
		switch field {
		case kFields:
			// Handle field selection
			if value == "" {
				continue
			}

			for field := range strings.SplitSeq(value, ",") {
				if field != "" {
					result.Select = append(result.Select, field)
				}
			}
		case kSort:
			// Handle sorting
			if value == "" {
				continue
			}
			result.Sort = parseSort(value)
		case kLimit:
			// Handle limit
			if value == "" {
				continue
			}
			limit, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid limit value: %s", value)
			}
			result.Limit = &limit
		case kOffset:
			// Handle offset
			if value == "" {
				continue
			}
			offset, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid offset value: %s", value)
			}
			result.Offset = &offset
		default:
			// Handle filtering
			expr, err := parseFilterExpr(key, value, o.KeyType, o.KeyOperator, o.KeyValueTransform, o.CommaSplit, true)
			if err != nil {
				return nil, err
			}

			processed := resultAddExpr(result, expr, o)
			if processed != nil {
				result.Where = append(result.Where, processed)
			}
		}
	}

	if result.Offset == nil && o.DefaultOffset != nil {
		result.Offset = o.DefaultOffset
		if copyValues {
			offset := *result.Offset
			result.Offset = &offset
		}
	}
	if result.Limit == nil && o.DefaultLimit != nil {
		result.Limit = o.DefaultLimit
		if copyValues {
			limit := *result.Limit
			result.Limit = &limit
		}
	}

	// Apply per-key defaults for keys not present in the query (after alias resolution).
	for key, value := range o.Default {
		if _, ok := result.Values[getKey(key)]; ok {
			continue
		}

		expr, err := parseFilterExpr(key, value, o.KeyType, o.KeyOperator, o.KeyValueTransform, o.CommaSplit, false)
		if err != nil {
			return nil, err
		}

		processed := resultAddExpr(result, expr, o)
		if processed != nil {
			result.Where = append(result.Where, processed)
		}
	}

	for key, value := range o.Value {
		if copyValues {
			value = cloneParserComparison(value)
		}
		if result.Values == nil {
			result.Values = make(map[string][]*ExpressionCmp)
		}

		result.Values[key] = append(result.Values[key], value)
		result.Where = append(result.Where, value)
	}

	return result, nil
}

func resultAddExpr(result *Query, expr Expression, o *optionQuery) Expression {
	if expr == nil {
		return nil
	}

	if cmp, ok := expr.(*ExpressionCmp); ok {
		if result.Values == nil {
			result.Values = make(map[string][]*ExpressionCmp)
		}

		result.Values[cmp.Field] = append(result.Values[cmp.Field], cmp)

		if o.SkipUnderscore && strings.HasPrefix(cmp.Field, "_") {
			return nil
		}

		if _, ok := o.Skip[cmp.Field]; ok {
			return nil
		}

		return cmp
	}

	if exprLogic, ok := expr.(*ExpressionLogic); ok {
		// Filter in-place: reuse the existing slice to avoid allocating a new one.
		n := 0
		for _, e := range exprLogic.List {
			processed := resultAddExpr(result, e, o)
			if processed != nil {
				exprLogic.List[n] = processed
				n++
			}
		}

		// Clear trailing references to allow GC of removed expressions.
		for i := n; i < len(exprLogic.List); i++ {
			exprLogic.List[i] = nil
		}
		exprLogic.List = exprLogic.List[:n]

		if n == 0 {
			return nil
		}

		return exprLogic
	}

	// Other expression types
	return expr
}

// parseSort parses the sort parameter and returns the ordered expressions.
func parseSort(value string) []ExpressionSort {
	if value == "" {
		return nil
	}

	// Count commas to pre-size the result.
	n := 1 + strings.Count(value, ",")
	orderedExpressions := make([]ExpressionSort, 0, n)

	for field := range strings.SplitSeq(value, ",") {
		switch {
		case field == "":
			// Skip empty fields
		case field[0] == '+':
			orderedExpressions = append(orderedExpressions, ExpressionSort{
				Field: field[1:],
				Desc:  false,
			})
		case field[0] == '-':
			orderedExpressions = append(orderedExpressions, ExpressionSort{
				Field: field[1:],
				Desc:  true,
			})
		case strings.HasSuffix(field, ":asc"):
			orderedExpressions = append(orderedExpressions, ExpressionSort{
				Field: field[:len(field)-4],
				Desc:  false,
			})
		case strings.HasSuffix(field, ":desc"):
			orderedExpressions = append(orderedExpressions, ExpressionSort{
				Field: field[:len(field)-5],
				Desc:  true,
			})
		default:
			orderedExpressions = append(orderedExpressions, ExpressionSort{
				Field: field,
				Desc:  false,
			})
		}
	}

	return orderedExpressions
}

func parseFilter(value string, keyType map[string]ValueType, keyOperator map[string]operatorCmpType, keyValueTransform map[string]func(string) string, commaSplit map[string]struct{}) ([]Expression, error) {
	if isParentheses(value) {
		// Strip surrounding parentheses
		value = value[1 : len(value)-1]
	}

	// Handle & conditions
	parts := split(value, '&')
	exs := make([]Expression, 0, len(parts))

	for _, part := range parts {
		if part == "" {
			continue
		}

		if isParentheses(part) {
			// Nested parentheses
			nestedExpr, err := parseFilter(part, keyType, keyOperator, keyValueTransform, commaSplit)
			if err != nil {
				return nil, err
			}
			exs = append(exs, &ExpressionLogic{
				Operator: OperatorAnd,
				List:     nestedExpr,
			})

			continue
		}

		if parts := split(part, '|'); len(parts) > 1 {
			exsInternal := make([]Expression, 0, len(parts))
			for _, p := range parts {
				nestedExpr, err := parseFilter(p, keyType, keyOperator, keyValueTransform, commaSplit)
				if err != nil {
					return nil, err
				}

				switch length := len(nestedExpr); {
				case length > 1:
					exsInternal = append(exsInternal, &ExpressionLogic{
						Operator: OperatorAnd,
						List:     nestedExpr,
					})
				case length == 1:
					exsInternal = append(exsInternal, nestedExpr[0])
				default:
					continue
				}
			}

			exs = append(exs, &ExpressionLogic{
				Operator: OperatorOr,
				List:     exsInternal,
			})

			continue
		}

		partKey, partVal, _ := strings.Cut(part, "=")
		partKey, err := url.QueryUnescape(partKey)
		if err != nil {
			return nil, err
		}

		exp, err := parseFilterExpr(partKey, partVal, keyType, keyOperator, keyValueTransform, commaSplit, true)
		if err != nil {
			return nil, err
		}

		exs = append(exs, exp)
	}

	return exs, nil
}

// parseFilterExpr parses filter expressions from key-value pairs.
func parseFilterExpr(key, value string, keyType map[string]ValueType, keyOperator map[string]operatorCmpType, keyValueTransform map[string]func(string) string, commaSplit map[string]struct{}, encoded bool) (Expression, error) {
	parse := func(key, value string) (*ExpressionCmp, error) {
		if encoded {
			var err error
			value, err = url.QueryUnescape(value)
			if err != nil {
				return nil, err
			}
		}
		return parseExpression(key, value, keyType[getKey(key)], keyOperator, keyValueTransform, commaSplit)
	}
	switch {
	case strings.Contains(value, "|"):
		// Handle OR conditions
		parts := strings.Split(value, "|")
		exs := make([]Expression, 0, len(parts))

		exp, err := parse(key, parts[0])
		if err != nil {
			return nil, err
		}

		exs = append(exs, exp)

		for _, part := range parts[1:] {
			if pKey, pVal, ok := strings.Cut(part, "="); ok {
				// Different field
				if encoded {
					pKey, err = url.QueryUnescape(pKey)
					if err != nil {
						return nil, err
					}
				}
				exp, err := parse(pKey, pVal)
				if err != nil {
					return nil, err
				}

				exs = append(exs, exp)
			} else {
				// Same field
				exp, err := parse(key, part)
				if err != nil {
					return nil, err
				}

				exs = append(exs, exp)
			}
		}

		return &ExpressionLogic{
			Operator: OperatorOr,
			List:     exs,
		}, nil
	default:
		return parse(key, value)
	}
}

// isParentheses reports whether value is wrapped in a single pair of matching
// parentheses, so "(a=1)|(b=2)" is not stripped to "a=1)|(b=2".
func isParentheses(value string) bool {
	if !strings.HasPrefix(value, "(") || !strings.HasSuffix(value, ")") {
		return false
	}

	depth := 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i == len(value)-1
			}
		}
	}

	return false
}

func isParenthesesAny(value string) bool {
	return strings.Contains(value, "(") && strings.Contains(value, ")")
}

// split with & or | respecting parentheses depth.
// Uses index-based slicing to avoid allocating a strings.Builder per segment.
// Parentheses without a match cannot be grouping syntax, so they are treated
// as literal characters; otherwise a stray "(" in a value would swallow all
// following parameters.
func split(value string, delim byte) []string {
	// Count delimiters at depth 0 to pre-size the result slice.
	n := 1
	depth := 0
	balanced := true
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				balanced = false
			}
		case delim:
			if depth == 0 {
				n++
			}
		}
	}
	if depth != 0 {
		balanced = false
	}

	var literal []bool
	if !balanced {
		literal = unmatchedParentheses(value)
		n = strings.Count(value, string(delim)) + 1
	}

	result := make([]string, 0, n)
	start := 0
	depth = 0

	for i := 0; i < len(value); i++ {
		if literal != nil && literal[i] {
			continue
		}
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
		case delim:
			if depth == 0 {
				if i > start {
					result = append(result, value[start:i])
				}
				start = i + 1
			}
		}
	}

	if start < len(value) {
		result = append(result, value[start:])
	}

	return result
}

// unmatchedParentheses marks the positions of parentheses that have no match.
func unmatchedParentheses(value string) []bool {
	literal := make([]bool, len(value))
	open := make([]int, 0, 8)
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '(':
			open = append(open, i)
		case ')':
			if len(open) == 0 {
				literal[i] = true
				continue
			}
			open = open[:len(open)-1]
		}
	}
	for _, i := range open {
		literal[i] = true
	}

	return literal
}
