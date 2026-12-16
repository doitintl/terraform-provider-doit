package provider

import (
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/oapi-codegen/nullable"
)

func TestPreserveRFC3339Timestamp(t *testing.T) {
	t.Parallel()
	api := time.Date(2026, 8, 2, 0, 30, 0, 123456780, time.FixedZone("offset", 2*3600))
	const fallback = "2026-08-02T00:30:00.12345678+02:00"
	const prior = "2026-08-01T17:30:00.123456780-05:00"
	for _, tt := range []struct {
		name  string
		prior types.String
		want  string
	}{
		{"same instant and trailing zero", types.StringValue(prior), prior},
		{"changed by one nanosecond", types.StringValue("2026-08-01T22:30:00.123456781Z"), fallback},
		{"invalid", types.StringValue("yesterday"), fallback},
		{"unknown", types.StringUnknown(), fallback},
		{"null", types.StringNull(), fallback},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for variant, got := range map[string]types.String{
				"value":    preserveRFC3339Timestamp(tt.prior, api),
				"pointer":  preserveRFC3339TimestampPointer(tt.prior, &api),
				"nullable": preserveRFC3339TimestampNullable(tt.prior, valueToNullable(api)),
			} {
				if !got.Equal(types.StringValue(tt.want)) {
					t.Errorf("%s = %s, want %q", variant, got, tt.want)
				}
			}
		})
	}

	for variant, got := range map[string]types.String{
		"absent":                 preserveRFC3339TimestampPointer(types.StringValue(prior), nil),
		"unspecified":            preserveRFC3339TimestampNullable(types.StringValue(prior), nil),
		"null":                   preserveRFC3339TimestampNullable(types.StringValue(prior), nullable.NewNullNullable[time.Time]()),
		"nil API offset":         apiTimePointer(nil),
		"unspecified API offset": apiTimeNullable(nil),
		"null API offset":        apiTimeNullable(nullable.NewNullNullable[time.Time]()),
		"nil UTC":                timePointerToString(nil),
		"unspecified UTC":        nullableTimeToString(nil),
		"null UTC":               nullableTimeToString(nullable.NewNullNullable[time.Time]()),
	} {
		if !got.IsNull() {
			t.Errorf("%s = %s, want null", variant, got)
		}
	}
}

func TestComputedTimestampOffsets(t *testing.T) {
	t.Parallel()
	api := time.Date(2026, 8, 2, 0, 30, 0, 123456789, time.FixedZone("offset", 2*3600))
	const offset = "2026-08-02T00:30:00.123456789+02:00"
	const utc = "2026-08-01T22:30:00.123456789Z"
	for _, tt := range []struct {
		name string
		got  types.String
		want string
	}{
		{"value", apiTimestamp(api), offset},
		{"pointer", apiTimePointer(&api), offset},
		{"nullable", apiTimeNullable(valueToNullable(api)), offset},
		{"UTC pointer", timePointerToString(&api), utc},
		{"UTC nullable", nullableTimeToString(valueToNullable(api)), utc},
	} {
		if !tt.got.Equal(types.StringValue(tt.want)) {
			t.Errorf("%s = %s, want %q", tt.name, tt.got, tt.want)
		}
	}
}

func TestAnnotationTimestampMapping(t *testing.T) {
	t.Parallel()
	api := time.Date(2026, 8, 2, 0, 30, 0, 123456789, time.FixedZone("offset", 2*3600))
	item := &models.AnnotationListItem{Timestamp: api, CreateTime: &api}
	var state annotationResourceModel
	requireNoDiags(t, "import", mapAnnotationToModel(t.Context(), item, &state))
	if state.Timestamp.ValueString() != "2026-08-01T22:30:00.123456789Z" ||
		state.CreateTime.ValueString() != "2026-08-02T00:30:00.123456789+02:00" || !state.UpdateTime.IsNull() {
		t.Errorf("timestamp = %s, create = %s, update = %s", state.Timestamp, state.CreateTime, state.UpdateTime)
	}
	prior := types.StringValue("2026-08-01T17:30:00.123456789-05:00")
	state.Timestamp = prior
	requireNoDiags(t, "refresh", mapAnnotationToModel(t.Context(), item, &state))
	if !state.Timestamp.Equal(prior) {
		t.Errorf("timestamp = %s, want %s", state.Timestamp, prior)
	}
}

func TestReportTimestampMapping(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	midnight := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	next := midnight.AddDate(0, 0, 1)
	api := &models.ExternalReport{Config: &models.ExternalConfig{
		CustomTimeRange:    valueToNullable(models.ExternalConfigCustomTimeRange{From: &midnight}),
		SecondaryTimeRange: &models.TimeSettingsSecondary{CustomTimeRange: &models.TimeSettingsSecondaryCustomTimeRange{To: &midnight}},
		ForecastSettings: valueToNullable(models.ExternalForecastSettings{
			FutureCustomDateRange:     &models.ExternalForecastDateRange{From: &midnight, To: &next},
			HistoricalCustomDateRange: &models.ExternalForecastDateRange{To: &midnight},
		}),
	}}
	var state reportResourceModel
	requireNoDiags(t, "import", mapReportToModel(ctx, api, &state))
	prior := types.StringValue("2026-08-02T00:00:00+02:00")
	equal := types.StringValue("2026-08-01T02:00:00+02:00")
	state.Config.CustomTimeRange.From = prior
	state.Config.SecondaryTimeRange.CustomTimeRange.To = equal
	state.Config.ForecastSettings.FutureCustomDateRange.From = prior
	state.Config.ForecastSettings.FutureCustomDateRange.To = prior
	state.Config.ForecastSettings.HistoricalCustomDateRange.To = prior
	requireNoDiags(t, "refresh", mapReportToModel(ctx, api, &state))
	cfg := state.Config
	if cfg.CustomTimeRange.From.ValueString() != "2026-08-01T00:00:00Z" || !cfg.CustomTimeRange.To.IsNull() ||
		!cfg.SecondaryTimeRange.CustomTimeRange.To.Equal(equal) {
		t.Errorf("ordinary ranges must compare instants: %s, %s", cfg.CustomTimeRange, cfg.SecondaryTimeRange)
	}
	fs := cfg.ForecastSettings
	if !fs.FutureCustomDateRange.From.Equal(prior) || fs.FutureCustomDateRange.To.ValueString() != "2026-08-02T00:00:00Z" ||
		!fs.HistoricalCustomDateRange.From.IsNull() || !fs.HistoricalCustomDateRange.To.Equal(prior) {
		t.Errorf("forecast ranges must compare UTC dates: %s", fs)
	}
}
