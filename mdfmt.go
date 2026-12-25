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

// DefaultMaxInputBytes is the default maximum size of a single document.
const DefaultMaxInputBytes = format.DefaultMaxInputBytes

// Errors reported by Formatter.Format.
var (
	// ErrTooLarge is returned when an input exceeds MaxInputBytes.
	ErrTooLarge = format.ErrTooLarge
	// ErrNotText is returned when an input does not look like text.
	ErrNotText = format.ErrNotText
)

// Formatter holds formatting configuration.
type Formatter = format.Formatter

// File is a single Markdown document visited by Formatter.Walk.
type File = format.File

// WalkFunc is called for every Markdown file visited by Formatter.Walk.
type WalkFunc = format.WalkFunc

// WalkOptions configures Formatter.Walk.
type WalkOptions = format.WalkOptions

// TreeOptions configures Formatter.FormatTree.
type TreeOptions = format.TreeOptions

// New creates a Formatter that reflows prose to lineWidth.
func New(lineWidth int) *Formatter { return format.New(lineWidth) }
