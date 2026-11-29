package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func parseHex(c string) (r, g, b float64, ok bool) {
	c = strings.TrimPrefix(strings.TrimSpace(c), "#")
	if len(c) == 3 {
		c = string([]byte{c[0], c[0], c[1], c[1], c[2], c[2]})
	}
	if len(c) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(c, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v >> 16 & 0xff), float64(v >> 8 & 0xff), float64(v & 0xff), true
}

func toHex(r, g, b float64) string {
	clip := func(v float64) int { return int(math.Round(math.Max(0, math.Min(255, v)))) }
	return fmt.Sprintf("#%02x%02x%02x", clip(r), clip(g), clip(b))
}

// luminance is the WCAG 2.x relative luminance.
func luminance(r, g, b float64) float64 {
	channel := func(c float64) float64 {
		c /= 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
}

func contrastRatio(a, b string) float64 {
	ar, ag, ab, okA := parseHex(a)
	br, bg, bb, okB := parseHex(b)
	if !okA || !okB {
		return 21
	}
	la, lb := luminance(ar, ag, ab), luminance(br, bg, bb)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// ensureContrast moves fg toward white (on a dark surface) or black (on a light one) in small
// steps until it reaches the ratio. A colour that already passes is returned unchanged.
func ensureContrast(fg, bg string, minimum float64) string {
	if contrastRatio(fg, bg) >= minimum {
		return fg
	}
	br, bgc, bb, ok := parseHex(bg)
	fr, fgc, fb, okF := parseHex(fg)
	if !ok || !okF {
		return fg
	}
	target := 0.0
	if luminance(br, bgc, bb) < 0.5 {
		target = 255
	}
	for step := 1; step <= 40; step++ {
		t := float64(step) * 0.025
		r, g, b := fr+(target-fr)*t, fgc+(target-fgc)*t, fb+(target-fb)*t
		candidate := toHex(r, g, b)
		if contrastRatio(candidate, bg) >= minimum {
			return candidate
		}
	}
	return toHex(target, target, target)
}

// readableOn picks black or white text, whichever reads better on the colour.
func readableOn(bg string) lipgloss.Color {
	if contrastRatio("#000000", bg) >= contrastRatio("#ffffff", bg) {
		return lipgloss.Color("#000000")
	}
	return lipgloss.Color("#ffffff")
}
