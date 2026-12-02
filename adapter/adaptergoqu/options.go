package adaptergoqu

import "github.com/rakunlabs/query"

type option struct {
	Edit          func(q *query.Query) *query.Query
	Rename        map[string]string
	DefaultSelect []string
	Parameterized bool
}

type Option func(*option)

func WithEdit(edit func(q *query.Query) *query.Query) Option {
	return func(o *option) {
		o.Edit = edit
	}
}

func WithRename(rename map[string]string) Option {
	return func(o *option) {
		o.Rename = rename
	}
}

func WithDefaultSelect(selects ...string) Option {
	return func(o *option) {
		o.DefaultSelect = selects
	}
}

// WithParameterized sets whether to use parameterized queries.
//   - Default is true.
//   - Non-parameterized SQL inlines values and is intended for logging and
//     debugging. Its safety depends on the dialect's escaping: on PostgreSQL it
//     requires standard_conforming_strings = on, otherwise a backslash in a
//     value can break out of the string literal.
func WithParameterized(parameterized bool) Option {
	return func(o *option) {
		o.Parameterized = parameterized
	}
}
