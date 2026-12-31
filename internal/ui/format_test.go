package ui

import (
	"math"
	"testing"
	"unicode/utf8"
)

func TestNumber(t *testing.T) {
	for in, want := range map[int64]string{
		0:             "0",
		999:           "999",
		1000:          "1,000",
		12345:         "12,345",
		1234567:       "1,234,567",
		-4200:         "-4,200",
		math.MinInt64: "-9,223,372,036,854,775,808",
	} {
		if got := Number(in); got != want {
			t.Errorf("Number(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestSparkline(t *testing.T) {
	for name, c := range map[string]struct {
		values []int64
		width  int
		want   string
	}{
		"scaled to the largest value":       {[]int64{1, 2, 4, 6, 8}, 60, "▃▄▅▇█"},
		"zero is the lowest bar":            {[]int64{0, 8, 0}, 60, "▁█▁"},
		"a small value stays visible":       {[]int64{1, 1000}, 60, "▂█"},
		"all zero":                          {[]int64{0, 0, 0}, 60, "▁▁▁"},
		"empty":                             {nil, 60, ""},
		"averages neighbours to fit":        {[]int64{0, 0, 4, 4, 8, 8}, 3, "▁▅█"},
		"a partial last group is not lower": {[]int64{8, 8, 8, 8, 8}, 2, "██"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := Sparkline(c.values, c.width); got != c.want {
				t.Errorf("Sparkline(%v, %d) = %q, want %q", c.values, c.width, got, c.want)
			}
		})
	}

	ninety := make([]int64, 90)
	for i := range ninety {
		ninety[i] = int64(i)
	}
	if n := utf8.RuneCountInString(Sparkline(ninety, 60)); n > 60 {
		t.Errorf("90 days rendered %d columns, more than 60", n)
	}
}
