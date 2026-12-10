package provider

import (
	"encoding/json"
	"strings"
	"testing"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFailedCloudconnectV2FollowUps(t *testing.T) {
	rtdNotification := `{"bindingId": "b", "featureId": "real-time-data", "kind": "bucket_notification", "status": "failed",
	  "lastError": {"code": "access_denied", "message": "denied"}}`
	rtdRemoval := `{"bindingId": "b", "featureId": "real-time-data", "kind": "remove_bucket_notification", "status": "failed",
	  "lastError": {"code": "access_denied", "message": "denied"}}`
	rtdSucceeded := `{"bindingId": "b", "featureId": "real-time-data", "kind": "delete_realtime_records", "status": "succeeded"}`
	otherFeature := `{"bindingId": "b", "featureId": "security-hub-insights", "kind": "enable_feature_consumers", "status": "failed"}`
	noFeature := `{"bindingId": "b", "kind": "register_binding", "status": "failed"}`

	parse := func(items ...string) *[]modelsv2.FollowUp {
		var out []modelsv2.FollowUp
		if err := json.Unmarshal([]byte("["+strings.Join(items, ",")+"]"), &out); err != nil {
			t.Fatal(err)
		}
		return &out
	}
	set := func(ids ...string) types.Set {
		values := make([]attr.Value, 0, len(ids))
		for _, id := range ids {
			values = append(values, types.StringValue(id))
		}
		return types.SetValueMust(types.StringType, values)
	}

	tests := []struct {
		name       string
		response   *[]modelsv2.FollowUp
		featureIDs []types.Set
		want       []string // kinds
	}{
		{"create: failed steps of selected features", parse(rtdNotification, rtdSucceeded),
			[]types.Set{set("core", "real-time-data")}, []string{"bucket_notification"}},
		// The same failed entry as in state: the backend reran the step for
		// the still selected feature, so it is reported again.
		{"update, feature still selected", parse(rtdNotification),
			[]types.Set{set("core", "quotas", "real-time-data"), set("core", "real-time-data")}, []string{"bucket_notification"}},
		{"update deselects the feature: its removal steps", parse(rtdNotification, rtdRemoval),
			[]types.Set{set("core"), set("core", "real-time-data")}, []string{"bucket_notification", "remove_bucket_notification"}},
		{"feature deselected by an earlier write", parse(rtdRemoval, otherFeature),
			[]types.Set{set("core", "quotas"), set("core")}, nil},
		{"step without a feature", parse(noFeature), []types.Set{set("core")}, []string{"register_binding"}},
		{"unknown feature ids touch nothing", parse(rtdNotification), []types.Set{types.SetUnknown(types.StringType)}, nil},
		{"nothing failed", parse(rtdSucceeded), []types.Set{set("real-time-data")}, nil},
		{"no follow-ups", nil, []types.Set{set("real-time-data")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var kinds []string
			for _, f := range failedCloudconnectV2FollowUps(tt.response, tt.featureIDs...) {
				kinds = append(kinds, f.Kind)
			}
			if strings.Join(kinds, ",") != strings.Join(tt.want, ",") {
				t.Errorf("failed follow-ups = %v, want %v", kinds, tt.want)
			}
		})
	}
}
