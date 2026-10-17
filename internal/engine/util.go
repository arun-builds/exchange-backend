package engine

import "fmt"

// floatToStr converts a float64 price/qty to its string representation.
// Strips unnecessary trailing zeros (e.g. 1000, not 1000.0).
func floatToStr(f float64) string {
	// Use %g to drop trailing zeros; %v would do the same.
	return fmt.Sprintf("%g", f)
}
