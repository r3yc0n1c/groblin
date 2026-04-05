package crawler

// export_test.go — compiled only during `go test`.
// Exposes internal types and functions for white-box benchmarking
// without polluting the public API.

// NewProductFilterExported wraps the internal constructor so benchmark
// files in package crawler_test can create a productFilter directly.
func NewProductFilterExported(categoryPattern string) *productFilter {
	return newProductFilter(categoryPattern)
}

// IsProduct is already a method on *productFilter; re-exported via the
// type alias below so external test packages can call it.
// (Go lets _test files in the same directory call unexported methods.)
