package cmd

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"github.com/teraldev/cli/internal/api"
	"github.com/teraldev/cli/internal/client"
	"github.com/teraldev/cli/internal/ui"
)

const (
	// analyticsTopLimit is how many pages and referrers the command lists.
	analyticsTopLimit = 5
	// analyticsSparklineWidth keeps the 90 day sparkline inside an 80 column
	// terminal next to its label.
	analyticsSparklineWidth = 60
	// analyticsValueWidth caps how much of a long path or host is shown.
	analyticsValueWidth = 48
)

// analyticsRangeLabels names the ranges the API accepts.
var analyticsRangeLabels = map[api.AnalyticsRange]string{
	api.AnalyticsRange7d:  "Last 7 days",
	api.AnalyticsRange30d: "Last 30 days",
	api.AnalyticsRange90d: "Last 90 days",
}

func newAnalyticsCmd(a *App) *cobra.Command {
	var rangeFlag string
	cmd := &cobra.Command{
		Use:     "analytics",
		Aliases: []string{"stats"},
		Short:   "Show visitors, page views, top pages and referrers",
		Long: `Show an app's web analytics: visitors and page views with the change against
the period before, a daily sparkline, and the top pages and referrers. The
numbers match the dashboard's Analytics tab.

Days are UTC days, and a range includes today. Without --env or a linked
environment, it shows production.`,
		Example: `  teral analytics
  teral analytics --range 30d
  teral stats -a web -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			analyticsRange := api.AnalyticsRange(rangeFlag)
			if _, ok := analyticsRangeLabels[analyticsRange]; !ok {
				return &UserError{Message: fmt.Sprintf("Unknown range %q.", rangeFlag), Hint: "Use --range 7d, 30d, or 90d."}
			}
			c, _, err := a.Client()
			if err != nil {
				return err
			}
			t, err := a.ResolveTarget(ctx, c, NeedApp)
			if err != nil {
				return err
			}
			overview, err := getAnalyticsOverview(ctx, c, t, analyticsRange)
			if err != nil {
				return err
			}
			if a.IO.JSON {
				return a.IO.PrintJSON(overview)
			}
			if !overview.Enabled {
				a.IO.Info("Web analytics is off for %s.", t.App)
				a.IO.Hint("Turn it on in the dashboard under App settings → Web analytics. Nothing to install.")
				return nil
			}
			a.printAnalytics(overview)
			return nil
		},
	}
	cmd.Flags().StringVar(&rangeFlag, "range", string(api.AnalyticsRange7d), "Period to show: 7d, 30d, or 90d")
	return cmd
}

func getAnalyticsOverview(ctx context.Context, c *client.Client, t Target, analyticsRange api.AnalyticsRange) (api.V1AnalyticsGetOverviewResponseData, error) {
	res, err := client.Call[api.V1AnalyticsGetOverviewResponseBody](ctx, c, func(ctx context.Context, cl *api.Client) (*http.Response, error) {
		return cl.AnalyticsGetOverview(ctx, api.V1AnalyticsGetOverviewRequestBody{
			Project:     t.Project,
			App:         t.App,
			Environment: nonEmpty(t.Environment),
			Range:       &analyticsRange,
		})
	})
	if err != nil {
		return api.V1AnalyticsGetOverviewResponseData{}, err
	}
	return res.Data, nil
}

func (a *App) printAnalytics(o api.V1AnalyticsGetOverviewResponseData) {
	th := a.IO.Theme
	daily := make([]int64, len(o.Series))
	for i, p := range o.Series {
		daily[i] = p.Visitors
	}
	period := analyticsRangeLabels[o.Range]
	if len(o.Series) > 0 {
		period += th.Muted.Render(fmt.Sprintf(" (%s – %s, UTC)", utcDay(o.Series[0].Time), utcDay(o.Series[len(o.Series)-1].Time)))
	}
	a.IO.KV([][2]string{
		{"Range", period},
		{"Visitors", a.withChange(o.Visitors, o.Previous.Visitors)},
		{"Page views", a.withChange(o.PageViews, o.Previous.PageViews)},
		{"Daily visitors", th.Accent.Render(ui.Sparkline(daily, analyticsSparklineWidth))},
		{"Broken links", ui.Number(o.BrokenLinks)},
	})

	a.printTopList("Page", o.TopPages, "/")
	a.printTopList("Referrer", o.TopReferrers, "Direct")

	if o.BrokenLinks > 0 {
		a.IO.Hint("Find them in the dashboard under Analytics → Broken links.")
	}
}

// printTopList prints the first entries of a top list as a table. empty names
// the entry with an empty value, such as direct visits among referrers.
func (a *App) printTopList(title string, items []api.AnalyticsBreakdownItem, empty string) {
	if len(items) == 0 {
		return
	}
	rows := make([][]string, 0, analyticsTopLimit)
	for _, item := range items[:min(len(items), analyticsTopLimit)] {
		value := item.Value
		if value == "" {
			value = empty
		}
		rows = append(rows, []string{ellipsize(value, analyticsValueWidth), ui.Number(item.Visitors), ui.Number(item.PageViews)})
	}
	a.IO.Println()
	a.IO.Table([]string{title, "Visitors", "Views"}, rows)
}

// withChange renders a total and how much it moved against the period
// before, green for growth and red for a drop.
func (a *App) withChange(current, previous int64) string {
	text, direction := percentChange(current, previous)
	if text == "" {
		return ui.Number(current)
	}
	style := a.IO.Theme.Muted
	switch {
	case direction > 0:
		style = a.IO.Theme.Success
	case direction < 0:
		style = a.IO.Theme.Danger
	}
	return ui.Number(current) + "  " + style.Render(text)
}

// percentChange returns the change of current against previous in whole
// percent, e.g. "+12%" or "−4%", and its direction. Like the dashboard it
// returns "" without traffic in the period before, where a percentage means
// nothing, and rounds halves up as JavaScript's Math.round does.
func percentChange(current, previous int64) (string, int) {
	if previous == 0 {
		return "", 0
	}
	percent := int64(math.Floor(float64(current-previous)/float64(previous)*100 + 0.5))
	switch {
	case percent > 0:
		return "+" + ui.Number(percent) + "%", 1
	case percent < 0:
		return "−" + ui.Number(-percent) + "%", -1
	default:
		return "0%", 0
	}
}

// utcDay renders the UTC day starting at a Unix-millisecond timestamp.
func utcDay(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("Jan 2")
}

// ellipsize shortens s to n runes, ending it with "…" when cut.
func ellipsize(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}
