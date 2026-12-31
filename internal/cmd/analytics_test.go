package cmd

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// analyticsOverview is the fake API's answer for an app with analytics on: a
// week from Dec 17 to Dec 23, 2026.
var analyticsOverview = map[string]any{
	"enabled":   true,
	"range":     "7d",
	"visitors":  1240,
	"pageViews": 3891,
	"previous":  map[string]any{"visitors": 1105, "pageViews": 4050},
	"series": func() []map[string]any {
		start := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
		var points []map[string]any
		for i, v := range []int{120, 0, 180, 210, 260, 230, 240} {
			points = append(points, map[string]any{"time": start.AddDate(0, 0, i).UnixMilli(), "visitors": v, "pageViews": v * 3})
		}
		return points
	}(),
	"topPages": []map[string]any{
		{"value": "/", "visitors": 812, "pageViews": 1430},
		{"value": "/pricing", "visitors": 301, "pageViews": 402},
		{"value": "/docs/getting-started/installation/with-a-very-long-path-that-goes-on", "visitors": 120, "pageViews": 233},
		{"value": "/blog/launch", "visitors": 96, "pageViews": 110},
		{"value": "/changelog", "visitors": 54, "pageViews": 61},
		{"value": "/careers", "visitors": 12, "pageViews": 12},
	},
	"topReferrers": []map[string]any{
		{"value": "", "visitors": 702, "pageViews": 2210},
		{"value": "news.ycombinator.com", "visitors": 288, "pageViews": 611},
		{"value": "google.com", "visitors": 140, "pageViews": 402},
	},
	"brokenLinks": 3,
}

func TestPercentChange(t *testing.T) {
	for _, c := range []struct {
		current, previous int64
		want              string
		direction         int
	}{
		{1240, 1105, "+12%", 1},
		{3891, 4050, "−4%", -1},
		{100, 100, "0%", 0},
		{5, 0, "", 0},
		{0, 0, "", 0},
		{0, 40, "−100%", -1},
		{30000, 100, "+29,900%", 1},
		// Halves round up, as Math.round does in the dashboard.
		{1025, 1000, "+3%", 1},
		{975, 1000, "−2%", -1},
	} {
		got, direction := percentChange(c.current, c.previous)
		if got != c.want || direction != c.direction {
			t.Errorf("percentChange(%d, %d) = %q, %d, want %q, %d", c.current, c.previous, got, direction, c.want, c.direction)
		}
	}
}

func TestEllipsize(t *testing.T) {
	if got := ellipsize("/pricing", 10); got != "/pricing" {
		t.Errorf("short value changed: %q", got)
	}
	if got := ellipsize("/über/straße", 6); got != "/über…" {
		t.Errorf("got %q", got)
	}
}

func TestAnalytics(t *testing.T) {
	api := newFakeAPI(t)
	t.Setenv("TERAL_CONFIG_DIR", t.TempDir())
	t.Setenv("TERAL_API_URL", api.srv.URL)
	t.Setenv("TERAL_API_KEY", fakeToken)
	for _, name := range []string{"TERAL_PROJECT", "TERAL_APP", "TERAL_ENVIRONMENT", "TERAL_OUTPUT"} {
		t.Setenv(name, "")
	}
	t.Chdir(t.TempDir())

	r := run(t, "analytics", "-p", "acme", "-a", "web")
	if r.code != 0 {
		t.Fatalf("analytics: %+v", r)
	}
	for _, want := range []string{
		"Last 7 days (Dec 17 – Dec 23, UTC)",
		"1,240  +12%",
		"3,891  −4%",
		"▅▁▆▇█▇█",
		"Broken links    3",
		"/pricing",
		"/docs/getting-started/installation/with-a-very-…",
		"Direct",
		"news.ycombinator.com",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "/careers") {
		t.Errorf("only the top 5 pages should be listed:\n%s", r.stdout)
	}
	if !strings.Contains(r.err, "Broken links") {
		t.Errorf("broken links should point at the dashboard:\n%s", r.err)
	}
	if api.analytics["range"] != "7d" || api.analytics["project"] != "acme" || api.analytics["app"] != "web" || api.analytics["environment"] != nil {
		t.Errorf("request body: %v", api.analytics)
	}

	r = run(t, "stats", "-p", "acme", "-a", "web", "--range", "30d", "-e", "staging", "-o", "json")
	if r.code != 0 {
		t.Fatalf("stats -o json: %+v", r)
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &data); err != nil || data["visitors"] != float64(1240) || data["enabled"] != true {
		t.Errorf("json output: %v\n%s", err, r.stdout)
	}
	if api.analytics["range"] != "30d" || api.analytics["environment"] != "staging" {
		t.Errorf("request body: %v", api.analytics)
	}

	r = run(t, "analytics", "-p", "acme", "-a", "off")
	if r.code != 0 || r.stdout != "" || !strings.Contains(r.err, "Web analytics is off") || !strings.Contains(r.err, "App settings → Web analytics") {
		t.Errorf("analytics off: %+v", r)
	}

	r = run(t, "analytics", "-p", "acme", "-a", "web", "--range", "1y")
	if r.code != 1 || !strings.Contains(r.err, "--range 7d, 30d, or 90d") {
		t.Errorf("unknown range: %+v", r)
	}
}
