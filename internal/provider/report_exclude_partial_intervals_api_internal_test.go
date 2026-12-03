package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The tests in this file pair the exclude_partial_intervals validators with the API. Each
// case is sent to the API as an inline query and run through the validators as the
// configuration of a doit_report_query data source, which always runs.
//
//   - Soundness: whenever a validator rejects a case with the option on, the API does not
//     accept it. A validator must never block a request the API accepts.
//   - Parity: for the rules that hold on every day, the validators reject exactly the
//     cases the API rejects because of the option. The option's effect is separated from
//     other reasons for a rejection by sending the same case with the option off.
//
// They need the CI tenant (TF_ACC=1 and the API credentials) and are skipped otherwise.

type parityRange struct {
	mode           string
	unit           string
	amount         *int64
	includeCurrent *bool
}

type paritySecondary struct {
	// relative: an amount and unit; custom: from and to.
	amount   *int64
	unit     string
	from, to string
}

type parityCase struct {
	name      string
	interval  *string // nil: omitted
	primary   parityRange
	secondary *paritySecondary
}

func (c parityCase) apiConfig(excludeOn bool) map[string]any {
	timeRange := map[string]any{"mode": c.primary.mode, "unit": c.primary.unit}
	if c.primary.amount != nil {
		timeRange["amount"] = *c.primary.amount
	}
	if c.primary.includeCurrent != nil {
		timeRange["includeCurrent"] = *c.primary.includeCurrent
	}
	config := map[string]any{
		"metrics":                 []map[string]string{{"type": "basic", "value": "cost"}},
		"timeRange":               timeRange,
		"excludePartialIntervals": excludeOn,
	}
	if c.interval != nil {
		config["timeInterval"] = *c.interval
	}
	if c.secondary != nil {
		if c.secondary.from != "" {
			config["secondaryTimeRange"] = map[string]any{"customTimeRange": map[string]string{"from": c.secondary.from, "to": c.secondary.to}}
		} else {
			config["secondaryTimeRange"] = map[string]any{"amount": *c.secondary.amount, "unit": c.secondary.unit, "includeCurrent": false}
		}
	}
	return config
}

// terraformConfig builds the configuration of a doit_report_query data source.
func (c parityCase) terraformConfig(ctx context.Context, t *testing.T, excludeOn bool) (interval types.String, exclude types.Bool, timeRange resource_report.TimeRangeValue, secondary resource_report.SecondaryTimeRangeValue) {
	t.Helper()
	interval = types.StringNull()
	if c.interval != nil {
		interval = types.StringValue(*c.interval)
	}
	amount := types.Int64Null()
	if c.primary.amount != nil {
		amount = types.Int64Value(*c.primary.amount)
	}
	includeCurrent := types.BoolNull()
	if c.primary.includeCurrent != nil {
		includeCurrent = types.BoolValue(*c.primary.includeCurrent)
	}
	timeRange = excludePartialTimeRange(ctx, types.StringValue(c.primary.mode), types.StringValue(c.primary.unit), amount, includeCurrent)
	secondary = resource_report.NewSecondaryTimeRangeValueNull()
	if c.secondary != nil {
		if c.secondary.from != "" {
			secondary = secondaryTestCustom(ctx, secondaryTestCTR(ctx, types.StringValue(c.secondary.from), types.StringValue(c.secondary.to)))
		} else {
			secondary = secondaryTestRelative(ctx, types.Int64Value(*c.secondary.amount), types.StringValue(c.secondary.unit), types.BoolValue(false))
		}
	}
	return interval, types.BoolValue(excludeOn), timeRange, secondary
}

// validatorsReject runs the checks of a doit_report_query data source on the case.
func (c parityCase) validatorsReject(ctx context.Context, t *testing.T, excludeOn bool) (bool, diag.Diagnostics) {
	t.Helper()
	interval, exclude, timeRange, secondary := c.terraformConfig(ctx, t, excludeOn)
	config := excludePartialConfigWithSecondary(ctx, t, interval, exclude, timeRange, secondary)
	var diagnostics diag.Diagnostics
	validateReportExcludePartialIntervalsRange(ctx, config, false, &diagnostics)
	validateReportExcludePartialIntervalsCustomSecondary(ctx, config, &diagnostics)
	validateReportSecondaryTimeRange(ctx, config, nil, &diagnostics)
	return diagnostics.HasError(), diagnostics
}

type parityClient struct {
	host, token, tenant string
	http                *http.Client
}

func newParityClient(t *testing.T) *parityClient {
	t.Helper()
	if os.Getenv("TF_ACC") != "1" || os.Getenv("DOIT_API_TOKEN") == "" || os.Getenv("DOIT_HOST") == "" {
		t.Skip("needs TF_ACC=1 and the CI tenant credentials")
	}
	return &parityClient{
		host:   strings.TrimRight(os.Getenv("DOIT_HOST"), "/"),
		token:  os.Getenv("DOIT_API_TOKEN"),
		tenant: os.Getenv("DOIT_CUSTOMER_CONTEXT"),
		http:   &http.Client{Timeout: 2 * time.Minute},
	}
}

// query sends an inline query and returns the HTTP status and the start of the message.
func (p *parityClient) query(t *testing.T, config map[string]any) (int, string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"config": config})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var status int
	var message string
	for range 3 {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, p.host+"/analytics/v1/reports/query", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+p.token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "terraform-provider-doit-parity-test")
		if p.tenant != "" {
			req.Header.Set("X-Tenant-Id", p.tenant)
		}
		resp, err := p.http.Do(req)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		status, message = resp.StatusCode, string(raw)
		if status < 500 && status != http.StatusTooManyRequests {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if len(message) > 160 {
		message = message[:160]
	}
	return status, message
}

// runParity runs the cases concurrently and returns the API status with the option on
// and off, by case.
func runParity(t *testing.T, p *parityClient, cases []parityCase) (on, off map[string]int, msg map[string]string) {
	t.Helper()
	on, off, msg = map[string]int{}, map[string]int{}, map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for _, c := range cases {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			onStatus, onMessage := p.query(t, c.apiConfig(true))
			offStatus, _ := p.query(t, c.apiConfig(false))
			mu.Lock()
			on[c.name], off[c.name], msg[c.name] = onStatus, offStatus, onMessage
			mu.Unlock()
		}()
	}
	wg.Wait()
	return on, off, msg
}

func TestAccExcludePartialIntervalsAPIParity(t *testing.T) {
	p := newParityClient(t)
	// The matrix takes minutes of API calls, so it runs beside the other acceptance tests.
	t.Parallel()
	ctx := t.Context()
	units := []string{"day", "week", "month", "quarter", "year"}
	intervals := []string{"hour", "day", "week", "month", "quarter", "year"}
	yes, no := true, false

	// The primary ranges: the current period, "last" including the current period with an
	// amount of 1, 0 and none (all the current period), 2 (reaches back), and "last"
	// excluding it.
	primaries := func(unit string) []parityRange {
		return []parityRange{
			{mode: "current", unit: unit},
			{mode: "last", unit: unit, amount: new(int64(1)), includeCurrent: &yes},
			{mode: "last", unit: unit, amount: new(int64(0)), includeCurrent: &yes},
			{mode: "last", unit: unit, includeCurrent: &yes},
			{mode: "last", unit: unit, amount: new(int64(2)), includeCurrent: &yes},
			{mode: "last", unit: unit, amount: new(int64(1)), includeCurrent: &no},
		}
	}
	describe := func(r parityRange) string {
		amount := "none"
		if r.amount != nil {
			amount = fmt.Sprint(*r.amount)
		}
		current := "-"
		if r.includeCurrent != nil {
			current = fmt.Sprint(*r.includeCurrent)
		}
		return fmt.Sprintf("%s/%s/amount=%s/incl=%s", r.mode, r.unit, amount, current)
	}

	// check asserts soundness for every case and parity for those the rule says reject.
	check := func(t *testing.T, cases []parityCase, mustReject func(c parityCase) bool) {
		t.Helper()
		on, off, msg := runParity(t, p, cases)
		for _, c := range cases {
			rejects, diagnostics := c.validatorsReject(ctx, t, true)
			apiRejects := on[c.name] != http.StatusOK
			optionCauses := apiRejects && off[c.name] == http.StatusOK
			switch {
			case rejects && !apiRejects:
				t.Errorf("%s: the validator rejects a request the API accepts (HTTP %d): %v", c.name, on[c.name], diagnostics)
			case mustReject(c) && !rejects:
				t.Errorf("%s: the rule says reject but no validator did (API: %d %s)", c.name, on[c.name], msg[c.name])
			case mustReject(c) && !optionCauses:
				t.Errorf("%s: the rule says reject but the API does not reject because of the option (on %d, off %d)", c.name, on[c.name], off[c.name])
			}
		}
	}

	t.Run("no secondary range", func(t *testing.T) {
		var cases []parityCase
		for _, unit := range units {
			for _, interval := range intervals {
				for _, primary := range primaries(unit) {
					cases = append(cases, parityCase{name: fmt.Sprintf("%s interval=%s", describe(primary), interval), interval: new(interval), primary: primary})
				}
			}
		}
		check(t, cases, func(c parityCase) bool {
			current := c.primary.mode == "current" || (c.primary.includeCurrent != nil && *c.primary.includeCurrent && (c.primary.amount == nil || *c.primary.amount <= 1))
			return current && reportCurrentRangeHasNoCompleteInterval(c.primary.unit, *c.interval)
		})
	})

	t.Run("relative secondary range", func(t *testing.T) {
		var cases []parityCase
		for _, unit := range units {
			for _, interval := range intervals {
				for _, primary := range primaries(unit)[:3] {
					cases = append(cases, parityCase{
						name: fmt.Sprintf("%s interval=%s secondary=1y", describe(primary), interval), interval: new(interval), primary: primary,
						secondary: &paritySecondary{amount: new(int64(1)), unit: "year"},
					})
				}
			}
		}
		// Soundness only: whether the shifted secondary range is valid at all depends on the
		// primary range, and a month interval with a secondary range uses the daily rule.
		check(t, cases, func(parityCase) bool { return false })
	})

	t.Run("omitted time_interval defaults to day", func(t *testing.T) {
		cases := []parityCase{
			{name: "omitted interval, current day", primary: parityRange{mode: "current", unit: "day"}},
			{name: "omitted interval, current month", primary: parityRange{mode: "current", unit: "month"}},
			{name: "omitted interval, current year", primary: parityRange{mode: "current", unit: "year"}},
			{name: "omitted interval, last 0 days including current", primary: parityRange{mode: "last", unit: "day", amount: new(int64(0)), includeCurrent: &yes}},
		}
		check(t, cases, func(c parityCase) bool { return c.primary.unit == "day" })
	})

	// Dates six years back keep the secondary range clear of any primary range below.
	year := time.Now().UTC().Year() - 6
	date := func(month time.Month, day int) time.Time { return time.Date(year, month, day, 0, 0, 0, 0, time.UTC) }
	stamp := func(d time.Time) string { return d.Format("2006-01-02T15:04:05Z") }
	monday := date(time.March, 2)
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}
	type customRow struct {
		interval string
		primary  parityRange
		from, to time.Time
		reject   bool
	}
	primaryFor := func(interval string) parityRange {
		unit, amount := interval, int64(2)
		if interval == "hour" || interval == "day" {
			unit, amount = "day", 7
		}
		return parityRange{mode: "last", unit: unit, amount: &amount, includeCurrent: &yes}
	}
	rows := []customRow{
		{"day", primaryFor("day"), date(3, 10), date(3, 10), true},
		{"day", primaryFor("day"), date(3, 9), date(3, 10), false},
		{"hour", primaryFor("hour"), date(3, 10), date(3, 10), true},
		{"week", primaryFor("week"), monday, monday.AddDate(0, 0, 2), true},
		{"week", primaryFor("week"), monday.AddDate(0, 0, -1), monday, false},
		{"month", primaryFor("month"), date(3, 9), date(3, 10), true},
		{"month", primaryFor("month"), date(3, 8), date(3, 10), false},
		{"quarter", primaryFor("quarter"), date(2, 1), date(3, 15), true},
		{"quarter", primaryFor("quarter"), date(3, 15), date(4, 10), false},
		{"year", primaryFor("year"), date(2, 1), date(6, 1), true},
		{"year", primaryFor("year"), date(1, 1).AddDate(0, 0, -1), date(1, 2), false},
	}
	t.Run("custom secondary range, primary ends today", func(t *testing.T) {
		var cases []parityCase
		reject := map[string]bool{}
		for _, row := range rows {
			name := fmt.Sprintf("%s %s..%s", row.interval, row.from.Format("2006-01-02"), row.to.Format("2006-01-02"))
			cases = append(cases, parityCase{name: name, interval: new(row.interval), primary: row.primary, secondary: &paritySecondary{from: stamp(row.from), to: stamp(row.to)}})
			reject[name] = row.reject
		}
		check(t, cases, func(c parityCase) bool { return reject[c.name] })
	})

	t.Run("custom secondary range, primary does not end today: left to the API", func(t *testing.T) {
		cases := []parityCase{
			{name: "excluding the current month", interval: new("day"), primary: parityRange{mode: "last", unit: "month", amount: new(int64(3)), includeCurrent: &no}, secondary: &paritySecondary{from: stamp(date(3, 10)), to: stamp(date(3, 10))}},
			{name: "current month", interval: new("day"), primary: parityRange{mode: "current", unit: "month"}, secondary: &paritySecondary{from: stamp(date(3, 10)), to: stamp(date(3, 10))}},
		}
		check(t, cases, func(parityCase) bool { return false })
	})

	// Custom primary and secondary ranges that overlap by the days the API clips away are
	// accepted with the option on and rejected with it off.
	t.Run("overlap is checked after the clipping", func(t *testing.T) {
		today := time.Now().UTC().Truncate(24 * time.Hour)
		primary := parityRange{mode: "custom"}
		overlapping := parityCase{
			name: "overlapping custom ranges", interval: new("day"), primary: primary,
			secondary: &paritySecondary{from: stamp(today), to: stamp(today.AddDate(0, 0, 7))},
		}
		apiConfig := func(on bool) map[string]any {
			config := overlapping.apiConfig(on)
			config["timeRange"] = map[string]any{"mode": "custom"}
			config["customTimeRange"] = map[string]string{"from": stamp(today.AddDate(0, 0, -7)), "to": stamp(today)}
			return config
		}
		onStatus, onMessage := p.query(t, apiConfig(true))
		offStatus, offMessage := p.query(t, apiConfig(false))
		if onStatus != http.StatusOK || offStatus != http.StatusBadRequest {
			t.Fatalf("API: option on %d %s, option off %d %s; want 200 and 400", onStatus, onMessage, offStatus, offMessage)
		}
		for _, exclude := range []bool{true, false} {
			cfgMap := validCumulativeComparisonConfigMap(ctx, t)
			cfgMap["layout"] = types.StringValue("table")
			cfgMap["time_range"] = secondaryTestTimeRange(ctx, types.StringValue("custom"), types.StringNull(), types.Int64Null())
			cfgMap["custom_time_range"] = secondaryTestCTR(ctx, types.StringValue(stamp(today.AddDate(0, 0, -7))), types.StringValue(stamp(today)))
			cfgMap["secondary_time_range"] = secondaryTestCustom(ctx, secondaryTestCTR(ctx, types.StringValue(stamp(today)), types.StringValue(stamp(today.AddDate(0, 0, 7)))))
			cfgMap["exclude_partial_intervals"] = types.BoolValue(exclude)
			var diagnostics diag.Diagnostics
			validateReportSecondaryTimeRange(ctx, buildReportConfigWithMap(ctx, t, cfgMap), nil, &diagnostics)
			if got := diagnostics.HasError(); got != !exclude {
				t.Errorf("option %v: the overlap validator rejects = %v, want %v (API: %d)", exclude, got, !exclude, map[bool]int{true: onStatus, false: offStatus}[exclude])
			}
		}
	})
}
