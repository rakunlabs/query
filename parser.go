package query

import "slices"

// Parser reuses options prepared by NewParser. Use NewParser to create a Parser.
// It supports concurrent parsing if its value transform callbacks are safe for
// concurrent use and any shared custom expression values remain immutable.
type Parser struct {
	options *optionQuery
}

// NewParser applies opts once. Each Parse call creates a new query without
// rebuilding the option maps. Value transforms still run on every parse.
//
// Injected comparisons and their []string and []bool values are copied at
// construction and on each parse. Other reference-valued ExpressionCmp.Value
// types remain shared and must not be mutated while the parser is in use.
func NewParser(opts ...OptionQuery) *Parser {
	o := &optionQuery{SkipUnderscore: true}
	for _, opt := range opts {
		opt(o)
	}
	if o.DefaultOffset != nil {
		offset := *o.DefaultOffset
		o.DefaultOffset = &offset
	}
	if o.DefaultLimit != nil {
		limit := *o.DefaultLimit
		o.DefaultLimit = &limit
	}
	for key, value := range o.Value {
		o.Value[key] = cloneParserComparison(value)
	}
	return &Parser{options: o}
}

// Parse parses a raw query string using the prepared options.
func (p *Parser) Parse(query string) (*Query, error) {
	return parseQuery(query, p.options, true)
}

// ParseWithValidator parses a raw query string and validates the result.
// A nil validator disables validation.
func (p *Parser) ParseWithValidator(query string, validator *Validator) (*Query, error) {
	q, err := p.Parse(query)
	if err != nil {
		return nil, err
	}
	if validator != nil {
		if err := q.Validate(validator); err != nil {
			return nil, err
		}
	}
	return q, nil
}

func cloneParserComparison(value *ExpressionCmp) *ExpressionCmp {
	if value == nil {
		return nil
	}
	copy := *value
	switch value := copy.Value.(type) {
	case []string:
		copy.Value = slices.Clone(value)
	case []bool:
		copy.Value = slices.Clone(value)
	}
	return &copy
}
