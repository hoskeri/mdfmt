// Package mdrender renders a goldmark AST back to Markdown.
//
// It is derived from github.com/Kunde21/markdownfmt/v3 (markdown package),
// Copyright (c) 2014 Dmitri Shuralyov, licensed under the MIT License. See the
// LICENSE file in this directory. The local fork adds width-aware prose
// reflow, safe handling of code spans/fences, table-cell pipe escaping,
// autolink and nested-emphasis fixes, and tight-list block separation.
package mdrender
