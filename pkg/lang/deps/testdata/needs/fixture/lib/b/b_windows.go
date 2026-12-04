// Package b holds only a platform file.
package b

import "example.com/needs/lib/d"

// B answers through d.
func B() int { return d.D }
