# Goqu Adapter

## Identifier Safety And Errors

`Select` validates selected fields (including defaults), sort fields, and filter
fields before passing them to goqu. Validation applies after `WithRename`, so
rename targets must also be safe. Empty identifiers, quotes (`"`, `'`, and
backticks), brackets, backslashes, and Unicode control characters are rejected.
Goqu does not escape embedded identifier quotes; this restriction prevents
identifiers from escaping their quoting across dialects. Dotted identifiers,
`*`, qualified stars such as `users.*`, spaces, and hyphens remain supported.

Identifier safety is not authorization. Use query validators to allowlist the
fields clients may select, sort, and filter, and add access-control predicates
in trusted application code.

The public `Expression(q, opts...) []exp.Expression` signature is unchanged.
Invalid identifiers, unsupported comparison or logical operators, and unknown
expression types produce an error-bearing goqu expression rather than silently
omitting filters. When used in a dataset (including update and delete datasets),
its `ToSQL()` returns the conversion error and no SQL. Always check that error
before executing SQL. `Expression` does not validate selection or sorting fields,
which it does not consume.

`WithEdit` runs once per `Select` or direct `Expression` call. All clauses in
`Select` use the same edited query; an edit returning nil leaves the base dataset
unchanged.
