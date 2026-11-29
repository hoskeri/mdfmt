// Package mdfmt formats Markdown documents to a deterministic, human-readable
// layout: prose is reflowed to a configurable width, tables are aligned, and
// lists/blockquotes/emphasis are normalized. Formatting is idempotent and
// preserves document semantics.
//
// This package is the stable public interface. The implementation lives in
// github.com/hoskeri/mdfmt/pkg/format.
package mdfmt

import "github.com/hoskeri/mdfmt/pkg/format"

// DefaultWidth is the default prose wrap width.
const DefaultWidth = format.DefaultWidth

// Formatter holds formatting configuration.
type Formatter = format.Formatter

// New creates a Formatter that reflows prose to lineWidth.
func New(lineWidth int) *Formatter { return format.New(lineWidth) }
