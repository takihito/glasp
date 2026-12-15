// Package iostreams holds the process-wide writers for user-facing output.
//
// Stdout carries only command results (so output can be piped), while Stderr
// carries progress, warnings and guidance such as browser login instructions.
// Every package that prints user-facing text writes through these variables,
// so redirecting them in one place (for example in tests) captures all of it.
// Diagnostic logs go through log/slog instead.
package iostreams

import (
	"io"
	"os"
)

var (
	// Stdout receives command results.
	Stdout io.Writer = os.Stdout
	// Stderr receives progress, warnings and guidance.
	Stderr io.Writer = os.Stderr
)
