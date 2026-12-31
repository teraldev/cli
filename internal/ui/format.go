package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Ago renders a Unix-millisecond timestamp relative to now, e.g. "3m ago".
func Ago(ms int64) string {
	if ms <= 0 {
		return "never"
	}
	return Relative(time.UnixMilli(ms), time.Now())
}

// Relative renders t relative to now.
func Relative(t, now time.Time) string {
	d := now.Sub(t)
	future := d < 0
	if future {
		d = -d
	}
	var s string
	switch {
	case d < 10*time.Second:
		return "just now"
	case d < time.Minute:
		s = fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		s = fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		s = fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		s = fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return t.Format("2006-01-02")
	}
	if future {
		return "in " + s
	}
	return s + " ago"
}

// Bytes renders a size, e.g. "1.4 MB".
func Bytes(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	exp := int(math.Log(float64(n)) / math.Log(unit))
	if exp > 4 {
		exp = 4
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/math.Pow(unit, float64(exp)), "kMGT"[exp-1])
}

// Duration renders an elapsed time, e.g. "1m 12s".
func Duration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
}

// ShortSHA shortens a commit SHA.
func ShortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// Number renders a count with thousands separators, e.g. "12,345".
func Number(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return sign + digits
}

// sparkBars are the bar heights of a sparkline, lowest first.
var sparkBars = []rune("▁▂▃▄▅▆▇█")

// Sparkline renders values as a row of bars scaled to the largest value. Zero
// gets the lowest bar and any other value at least the second, so a quiet
// stretch stays distinguishable from an empty one. More than width values are
// averaged in groups of neighbours so the line fits in width columns.
func Sparkline(values []int64, width int) string {
	points := resample(values, width)
	var peak float64
	for _, v := range points {
		peak = max(peak, v)
	}
	var b strings.Builder
	for _, v := range points {
		level := 0
		if v > 0 {
			level = 1 + int(math.Round(v/peak*float64(len(sparkBars)-2)))
		}
		b.WriteRune(sparkBars[level])
	}
	return b.String()
}

// resample averages values in groups of neighbours so at most width remain.
func resample(values []int64, width int) []float64 {
	group := 1
	if width > 0 && len(values) > width {
		group = (len(values) + width - 1) / width
	}
	out := make([]float64, 0, (len(values)+group-1)/group)
	for start := 0; start < len(values); start += group {
		end := min(start+group, len(values))
		var sum int64
		for _, v := range values[start:end] {
			sum += v
		}
		out = append(out, float64(sum)/float64(end-start))
	}
	return out
}
