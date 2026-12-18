package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// Validate the same nested configuration twice. Terraform sends an omitted
// input as a typed null, whereas [] must reach the list validators.
func TestListConfiguration(t *testing.T) {
	server, err := testUnitProvidersProtoV6Factories["doit"]()
	if err != nil {
		t.Fatal(err)
	}
	const (
		required   = "Missing Configuration for Required Attribute"
		invalid    = "Invalid Attribute Value"
		single     = `{"name":"test","description":"test","rule":{"formula":"A",%s}}`
		group      = `{"name":"test","description":"test","unallocated_costs":"other","rules":[{"action":"create","name":"rule","formula":"A",%s}]}`
		components = `"components":[{"type":"fixed","key":"country","mode":"is","values":%s}]`
		extraction = `"components":[{"type":"fixed","key":"country","mode":"is","values":["JP"]}],"value_extraction":{"fallback":"other","sources":%s}`
		metric     = `{"type":"basic","value":"cost"}`
		limit      = `{"config":{"metrics":[` + metric + `],"limit_by_change":{
            "change_type":"percentage","include_incomplete_data":false,
            "operator":"gte","metric":` + metric + `,"values":%s
        }}}`
		filter = `{"config":{"metric_filter":{"operator":"gt","metric":` + metric + `,"values":%s}}}`
	)

	check := func(entity, attr, config, missing, empty string) {
		t.Helper()
		for _, tc := range []struct{ value, want string }{{"null", missing}, {"[]", empty}} {
			t.Run(entity+"/"+attr+"/"+tc.value, func(t *testing.T) {
				value := &tfprotov6.DynamicValue{JSON: []byte(fmt.Sprintf(config, tc.value))}
				var diagnostics []*tfprotov6.Diagnostic
				if name, ok := strings.CutPrefix(entity, "data."); ok {
					resp, err := server.ValidateDataResourceConfig(t.Context(), &tfprotov6.ValidateDataResourceConfigRequest{TypeName: "doit_" + name, Config: value})
					if err != nil {
						t.Fatal(err)
					}
					diagnostics = resp.Diagnostics
				} else {
					resp, err := server.ValidateResourceConfig(t.Context(), &tfprotov6.ValidateResourceConfigRequest{TypeName: "doit_" + entity, Config: value})
					if err != nil {
						t.Fatal(err)
					}
					diagnostics = resp.Diagnostics
				}
				if len(diagnostics) == 0 && tc.want == "" {
					return
				}
				if len(diagnostics) != 1 {
					t.Fatalf("got %v, want %q at %s", diagnostics, tc.want, attr)
				}
				got := diagnostics[0]
				var gotPath string
				if got.Attribute != nil {
					gotPath = tfPath("", got.Attribute)
				}
				if got.Severity != tfprotov6.DiagnosticSeverityError || got.Summary != tc.want || gotPath != attr {
					t.Errorf("got %s %q at %s (%s), want error %q at %s", got.Severity, got.Summary, gotPath, got.Detail, tc.want, attr)
				}
			})
		}
	}
	check("allocation", "rule.components", fmt.Sprintf(single, `"components":%s`), required, "")
	check("allocation", "rule.components[0].values", fmt.Sprintf(single, components), required, "")
	check("allocation", "rules[0].components[0].values", fmt.Sprintf(group, components), required, "")
	check("allocation", "rule.value_extraction.sources", fmt.Sprintf(single, extraction), required, invalid)
	check("allocation", "rules[0].value_extraction.sources", fmt.Sprintf(group, extraction), required, invalid)
	check("allocation", "splits[0].targets", `{
        "name":"test","description":"test","unallocated_costs":"other",
        "rules":[{"action":"select","id":"rule"}],
        "splits":[{"mode":"even","origin":{"type":"unallocated"},"targets":%s}]
    }`, required, invalid)
	providers := fmt.Sprintf(extraction, `[{"key":"team","type":"label","providers":%s}]`)
	check("allocation", "rules[0].components", fmt.Sprintf(group, `"components":%s`), "", "")
	check("allocation", "rule.value_extraction.sources[0].providers", fmt.Sprintf(single, providers), "", "")
	check("allocation", "rules[0].value_extraction.sources[0].providers", fmt.Sprintf(group, providers), "", "")

	check("cloudconnect_aws_account", "enabled_features", `{"account_id":"123456789012","role_arn":"arn:aws:iam::123456789012:role/test","enabled_features":%s}`, required, "")
	check("custom_metric", "variables", `{"name":"test","formula":"A","variables":%s}`, required, invalid)
	check("custom_theme", "colors.dark", `{"name":"test","primary_color":"#123456","colors":{"light":["#123456"],"dark":%s}}`, required, invalid)
	check("custom_theme", "colors.light", `{"name":"test","primary_color":"#123456","colors":{"dark":["#123456"],"light":%s}}`, required, invalid)
	check("sharing", "permissions", `{"resource_id":"test","resource_type":"reports","permissions":%s}`, required, "Missing Owner")

	check("report", "config.metrics", `{"config":{"metrics":%s}}`, "", "Empty Metrics List Not Supported")
	for _, entity := range []string{"report", "data.report_query"} {
		check(entity, "config.limit_by_change.values", limit, required, "")
		check(entity, "config.metric_filter.values", filter, required, "")
	}

	check("data.cloud_diagrams", "resources", `{"resources":%s}`, required, "")
	for _, key := range []string{"node_ids", "element_ids", "group_ids", "link_ids", "attachment_ids", "combiner_ids", "note_ids"} {
		other := "node_ids"
		if key == other {
			other = "group_ids"
		}
		// Keep one sibling populated to isolate the per-list minimum.
		check("data.cloud_diagrams_statussheet", key, `{"id":"test","`+other+`":["a"],"`+key+`":%s}`, "", invalid)
	}

	check("budget", "scopes", `{"name":"test","currency":"USD","type":"recurring","time_interval":"month","start_period":1759276800000,"amount":100,"scopes":%s}`, required, invalid)
	const (
		customer     = `{"name":"test","destinations":{"emails":["a@example.com"],"slack_channels":[],"teams_channels":[]},"settings":%s}`
		user         = `{"name":"test","user_id":"test","settings":%s}`
		cost         = `{"cost_anomalies":{"min_severity":"warning","min_excess_cost":{"amount":"100.00","currency":"USD"},"allocations":{"mode":"all","ids":%s}}}`
		notification = `{"name":"test","settings":{"monthly_digest":{}},"destinations":%s}`
		subscription = `{
            "subscriptions":[{
                "type":"report-subscription","source":{"id":"report"},
                "schedule":{"frequency":"Weekly","start_date":"2030-01-07T00:00:00Z","time":"2030-01-07T08:00:00Z","time_zone":"UTC"}
            }],
            "recipients":%s
        }`
	)
	for entity, template := range map[string]string{"customer_notification": customer, "user_notification": user} {
		check(entity, "settings.cost_anomalies.allocations.ids", fmt.Sprintf(template, cost), required, "")
		for _, frequency := range []string{"daily_digest", "weekly_digest"} {
			check(entity, "settings."+frequency+".allocation_ids", fmt.Sprintf(template, `{"`+frequency+`":{"allocation_ids":%s}}`), required, invalid)
		}
	}
	check("customer_notification", "destinations.emails", fmt.Sprintf(notification, `{"emails":%s,"slack_channels":["C123"],"teams_channels":[]}`), required, "")
	check("customer_notification", "destinations.slack_channels", fmt.Sprintf(notification, `{"emails":["a@example.com"],"slack_channels":%s,"teams_channels":[]}`), required, "")
	check("customer_notification", "destinations.teams_channels", fmt.Sprintf(notification, `{"emails":["a@example.com"],"slack_channels":[],"teams_channels":%s}`), required, "")
	check("customer_subscription", "recipients.emails", fmt.Sprintf(subscription, `{"emails":%s,"slack_channels":["C123"]}`), required, "")
	check("customer_subscription", "recipients.slack_channels", fmt.Sprintf(subscription, `{"emails":["a@example.com"],"slack_channels":%s}`), required, "")
}
