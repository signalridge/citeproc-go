package citeproc

import (
	"errors"

	"github.com/signalridge/citeproc-go/csl"
)

// ErrMacroBudgetExceeded is returned when rendering a single item exceeds the
// per-render macro evaluation budget (for example, a deep exponential macro DAG).
var ErrMacroBudgetExceeded = errors.New("citeproc: macro evaluation budget exceeded")

// ErrMacroCycle is returned when a macro cycle is encountered during evaluation
// (for example, on a programmatically constructed Style AST that bypassed ParseStyle).
var ErrMacroCycle = errors.New("citeproc: macro cycle detected")

// ErrMaxDepthExceeded is returned when a CSL style XML or macro call graph
// exceeds the maximum supported nesting depth.
var ErrMaxDepthExceeded = csl.ErrMaxDepthExceeded

// ErrUndefinedMacro is returned when a CSL style references a macro that is
// not defined by any <macro name="..."> element.
var ErrUndefinedMacro = csl.ErrUndefinedMacro

// ErrUnknownItem is returned when a citation cluster references an item ID
// that has not been registered with AddItems.
var ErrUnknownItem = errors.New("citeproc: unknown item ID")
