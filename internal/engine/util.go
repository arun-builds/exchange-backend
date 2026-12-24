package engine

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
)

// floatToStr formats a price/quantity without trailing zeros (1000, not 1000.0).
func floatToStr(value float64) string {
	return fmt.Sprintf("%g", value)
}

func mustFloat(value string) float64 {
	f, _ := strconv.ParseFloat(value, 64)
	return f
}

func positiveNumber(value string) (float64, error) {
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number <= 0 {
		return 0, fmt.Errorf("expected a finite positive number")
	}
	return number, nil
}

func newOrderID() string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 24)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return string(b)
}
