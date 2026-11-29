package main

import (
	"regexp"
	"strings"
	"testing"
)

var ansiSeq = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plain(s string) string { return ansiSeq.ReplaceAllString(s, "") }

func fptr(v float64) *float64 { return &v }

func barCase(lift, lo, hi float64) *Case {
	return &Case{
		State: "winner",
		Verdict: &Verdict{
			Winner:    "red",
			Inference: map[string]Inference{"red": {Lift: fptr(lift), CILow: fptr(lo), CIHigh: fptr(hi)}},
		},
	}
}

func position(bar string, r rune) int {
	for i, c := range []rune(bar) {
		if c == r {
			return i
		}
	}
	return -1
}

// The bar used to map lift to (value + 0.5) * width, which only works between -50% and +50%.
// The recorded demo's own lift is +127% with an interval of +71% to +183%, so every mark piled
// onto the right edge and the bar showed nothing.
func TestIntervalBarShowsZeroIntervalAndLiftForRealisticLifts(t *testing.T) {
	m := demoModel(t)
	bar := plain(m.intervalBar(barCase(1.272, 0.710, 1.834), 40))
	if got := len([]rune(bar)); got != 40 {
		t.Fatalf("bar is %d cells, want 40: %q", got, bar)
	}
	zero, point := position(bar, '┆'), position(bar, '│')
	firstBlock, lastBlock := position(bar, '█'), strings.LastIndex(bar, "█")
	if zero < 0 || point < 0 || firstBlock < 0 {
		t.Fatalf("bar is missing a mark (zero %d, lift %d, interval %d): %q", zero, point, firstBlock, bar)
	}
	if !(zero < point) {
		t.Fatalf("zero effect must sit left of an all-positive lift: %q", bar)
	}
	if lastBlock <= firstBlock {
		t.Fatalf("the interval has no width: %q", bar)
	}
	if bar[len(bar)-3:] == "│" && strings.Count(bar, "░") > 30 {
		t.Fatalf("every mark piled onto the right edge: %q", bar)
	}
}

func TestIntervalBarWhenTheIntervalCrossesZero(t *testing.T) {
	m := demoModel(t)
	bar := plain(m.intervalBar(barCase(0.05, -0.10, 0.20), 36))
	zero, first, last := position(bar, '┆'), position(bar, '█'), strings.LastIndex(bar, "█")
	if zero < 0 {
		t.Fatalf("no zero marker: %q", bar)
	}
	runes := []rune(bar)
	firstRune, lastRune := 0, 0
	for i, r := range runes {
		if r == '█' {
			if firstRune == 0 {
				firstRune = i
			}
			lastRune = i
		}
	}
	_ = first
	_ = last
	if !(firstRune < zero && zero < lastRune) {
		t.Fatalf("an interval that crosses zero must straddle the zero marker: %q", bar)
	}
}

func TestIntervalBarSurvivesNonsenseAndTinyWidths(t *testing.T) {
	m := demoModel(t)
	for _, c := range []*Case{
		barCase(1e308, -1e308, 1e308),
		barCase(0, 0, 0),
		{State: "collecting"},
		{Verdict: &Verdict{}},
	} {
		for _, width := range []int{0, 1, 3, 8, 40, 120} {
			if got := plainWidth(m.intervalBar(c, width)); got > max(8, width) {
				t.Fatalf("width %d produced a %d-cell bar", width, got)
			}
		}
	}
}

func plainWidth(s string) int { return len([]rune(plain(s))) }
