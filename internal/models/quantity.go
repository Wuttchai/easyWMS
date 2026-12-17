package models

import "math"

// Keep arithmetic exact in both Go and the browser, including unit conversions.
const MaxStockQuantity = 1<<53 - 1

func WholeQuantity(n float64) bool {
	return n >= 0 && n <= MaxStockQuantity && math.Trunc(n) == n
}
