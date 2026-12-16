package provider

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The expected JSON describes complete Terraform state. Attributes omitted
// from a typed object decode as null, so these tests distinguish [] from null.
type mappingFixture struct {
	source                 func() datasource.DataSource
	config, response, want string
}

func (f mappingFixture) check(t *testing.T) {
	t.Helper()
	ds := f.source()
	typ := listDataSourceSchema(t.Context(), t, ds).Type().TerraformType(t.Context())
	config, err := tfprotov6.DynamicValue{JSON: []byte(f.config)}.Unmarshal(typ)
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]tftypes.Value
	if inputErr := config.As(&input); inputErr != nil {
		t.Fatal(inputErr)
	}
	server := newRecordingServer(t, func(w http.ResponseWriter, _ url.Values) {
		writeJSON(w, http.StatusOK, f.response)
	})
	state, diags := readTestDataSource(t, ds, server.Server, input)
	requireNoDiags(t, "read", diags)
	want, err := tfprotov6.DynamicValue{JSON: []byte(f.want)}.Unmarshal(typ)
	if err != nil {
		t.Fatal(err)
	}
	diffs, err := state.Raw.Diff(want)
	if err != nil {
		t.Fatal(err)
	}
	for _, diff := range diffs {
		t.Errorf("state differs from expected mapping: %s", diff)
	}
	if n := len(server.calls()); n != 1 {
		t.Errorf("got %d requests, want 1", n)
	}
}

func TestResourceDataSourceMapping(t *testing.T) {
	t.Parallel()
	const dataset = `{"name":"a","description":"Source events","displayName":"Events","logoName":"logo","anomalyDetection":true,"records":42,"updatedBy":"a@example.com","lastUpdated":"2026-07-05T10:15:01Z","dimensions":[{"key":"k","type":"s"}],"metrics":[{"key":"cost","count":7}]}`
	const datasetState = `{"name":"a","description":"Source events","display_name":"Events","logo_name":"logo","anomaly_detection":true,"records":42,"updated_by":"a@example.com","last_updated":"2026-07-05T10:15:01Z","dimensions":[{"key":"k","type":"s"}],"metrics":[{"key":"cost","count":7}]}`
	for name, fixture := range map[string]mappingFixture{
		"Annotation": {NewAnnotationDataSource, `{"id":"1"}`,
			`{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T12:15:01.123+02:00","createTime":"2026-07-05T12:15:01.123+02:00"}`,
			`{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T10:15:01.123Z","create_time":"2026-07-05T10:15:01.123Z"}`},
		"Annotations": {NewAnnotationsDataSource, `{}`,
			`{"annotations":[{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T12:15:01.123+02:00","createTime":"2026-07-05T12:15:01.123+02:00"},{"id":"2","content":"another","timestamp":"2026-07-06T10:15:01Z","reports":["r"]}]}`,
			`{"annotations":[{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T12:15:01+02:00","create_time":"2026-07-05T12:15:01+02:00"},{"id":"2","content":"another","timestamp":"2026-07-06T10:15:01Z","labels":[],"reports":["r"]}],"row_count":2}`},
		"AnnotationWithoutLabels": {NewAnnotationDataSource, `{"id":"2"}`,
			`{"id":"2","content":"another","timestamp":"2026-07-06T10:15:01Z","reports":["r"]}`,
			`{"id":"2","content":"another","timestamp":"2026-07-06T10:15:01Z","labels":[],"reports":["r"]}`},
		"Label": {NewLabelDataSource, `{"id":"1"}`,
			`{"id":"1","color":"blue","type":"custom","name":"hello","createTime":"2026-07-05T12:15:01.123+02:00"}`,
			`{"id":"1","color":"blue","type":"custom","name":"hello","create_time":"2026-07-05T10:15:01Z"}`},
		"Labels": {NewLabelsDataSource, `{}`,
			`{"labels":[{"id":"1","color":"blue","type":"custom","name":"hello","createTime":"2026-07-05T12:15:01.123+02:00"}]}`,
			`{"labels":[{"id":"1","color":"blue","type":"custom","name":"hello","create_time":"2026-07-05T12:15:01+02:00"}],"row_count":1}`},
		"Asset": {NewAssetDataSource, `{"id":"1"}`,
			`{"id":"1","properties":{"subscription":{"plan":{"planName":"p"}}}}`,
			`{"id":"1","properties":{"subscription":{"plan":{"plan_name":"p"}}}}`},
		"Assets": {NewAssetsDataSource, `{}`,
			`{"assets":[{"id":"1","name":"Project","url":"https://example.com/asset","type":"google-cloud","quantity":3,"createTime":1783246501000,"support":{"tier":"basic"}},{"id":"2"}]}`,
			`{"assets":[{"id":"1","name":"Project","url":"https://example.com/asset","type":"google-cloud","quantity":3,"create_time":1783246501000,"support":{"tier":"basic"}},{"id":"2"}],"row_count":2}`},
		"CustomTheme": {NewCustomThemeDataSource, `{"id":"1"}`,
			`{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primaryColor":"red","createTime":"2026-07-05T12:15:01.123+02:00"}`,
			`{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primary_color":"red","create_time":"2026-07-05T12:15:01.123+02:00"}`},
		"CustomThemes": {NewCustomThemesDataSource, `{}`,
			`{"themes":[{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primaryColor":"red"}]}`,
			`{"themes":[{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primary_color":"red"}],"row_count":1}`},
		"ActiveTheme": {NewActiveThemeDataSource, `{}`,
			`{"themeId":""}`,
			`{"theme_id":"default"}`},
		"ActiveThemeExplicit": {NewActiveThemeDataSource, `{}`,
			`{"themeId":"custom"}`,
			`{"theme_id":"custom"}`},
		"CustomerContact": {NewCustomerDataSource, `{"customer_id":"1"}`,
			`{"id":"1","contact":{"emails":["a@example.com"]},"settings":{"currency":"USD","mfaRequired":true}}`,
			`{"id":"1","customer_id":"1","domains":[],"contact":{"emails":["a@example.com"]},"settings":{"allowed_invite_domains":[],"currency":"USD","mfa_required":true}}`},
		"Customer": {NewCustomerDataSource, `{"customer_id":"1"}`,
			`{"id":"1","settings":{}}`,
			`{"id":"1","customer_id":"1","domains":[],"settings":{"allowed_invite_domains":[]}}`},
		"DatahubDataset": {NewDatahubDatasetDataSource, `{"name":"a"}`, dataset, datasetState},
		"DatahubDatasets": {NewDatahubDatasetsDataSource, `{}`,
			`{"datasets":[` + dataset + `,{"name":"b"}]}`,
			`{"datasets":[` + datasetState + `,{"name":"b","metrics":[],"dimensions":[]}]}`},
		"Folder": {NewFolderDataSource, `{"id":"1"}`,
			`{"id":"1"}`,
			`{"id":"1"}`},
		"FolderWithParent": {NewFolderDataSource, `{"id":"2"}`,
			`{"id":"2","name":"Child","description":"Nested folder","parentFolderId":"1"}`,
			`{"id":"2","name":"Child","description":"Nested folder","parent_folder_id":"1"}`},
		"Folders": {NewFoldersDataSource, `{}`,
			`{"folders":[{"id":"1"},{"id":"2","name":"Child","description":"Nested folder","parentFolderId":"1"}]}`,
			`{"folders":[{"id":"1"},{"id":"2","name":"Child","description":"Nested folder","parent_folder_id":"1"}],"row_count":2}`},
		"Role": {NewRoleDataSource, `{"id":"1"}`,
			`{"id":"1","customer":"c","name":"me","description":"","type":"custom","permissions":[]}`,
			`{"id":"1","customer":"c","name":"me","description":"","type":"custom","permissions":[],"child_tenant_eligible":false}`},
		"Roles": {NewRolesDataSource, `{}`,
			`{"roles":[{"id":"1","customer":"c","name":"me","description":"","type":"custom","permissions":[]}]}`,
			`{"roles":[{"id":"1","customer":"c","name":"me","description":"","type":"custom","permissions":[],"child_tenant_eligible":false}],"row_count":1}`},
		"ServiceAccount": {NewServiceAccountDataSource, `{"id":"1"}`,
			`{"id":"1","name":"app","description":"","permissions":[]}`,
			`{"id":"1","name":"app","description":"","permissions":[]}`},
		"ServiceAccounts": {NewServiceAccountsDataSource, `{}`,
			`{"items":[{"id":"1","name":"app","description":"","permissions":[]}]}`,
			`{"items":[{"id":"1","name":"app","description":"","permissions":[]}]}`},
		"ServiceAccountToken": {NewServiceAccountTokenDataSource, `{"id":"1","service_account_id":"sa"}`,
			`{"id":"1","name":"token","state":"active","createTime":"2026-07-05T12:15:01.123+02:00"}`,
			`{"id":"1","name":"token","state":"active","service_account_id":"sa","create_time":"2026-07-05T10:15:01Z"}`},
		"ServiceAccountTokens": {NewServiceAccountTokensDataSource, `{"service_account_id":"sa"}`,
			`{"items":[{"id":"1","name":"token","state":"active"},{"id":"2","name":"token","state":"active","serviceAccountId":"other"}]}`,
			`{"service_account_id":"sa","items":[{"id":"1","name":"token","state":"active","service_account_id":"sa"},{"id":"2","name":"token","state":"active","service_account_id":"other"}]}`},
		"Sharing": {NewSharingDataSource, `{"resource_id":"1","resource_type":"reports"}`,
			`{"id":"1","public":"","permissions":[{"user":"u","role":"owner"}]}`,
			`{"id":"1","resource_id":"1","resource_type":"reports","permissions":[{"user":"u","role":"owner"}]}`},
		"SharingPublic": {NewSharingDataSource, `{"resource_id":"1","resource_type":"reports"}`,
			`{"id":"1","public":"viewer"}`,
			`{"id":"1","resource_id":"1","resource_type":"reports","public":"viewer","permissions":[]}`},
		"Users": {NewUsersDataSource, `{}`,
			`{"users":[{"id":"1","email":"a@example.com","displayName":"Alex P","firstName":"Alex","lastName":"Park","jobTitle":"Founder","language":"en","phone":"491","phoneExtension":"123","organizationId":"org","roleId":"role","status":"ACTIVE"}]}`,
			`{"users":[{"id":"1","email":"a@example.com","display_name":"Alex P","first_name":"Alex","last_name":"Park","job_title":"Founder","language":"en","phone":"491","phone_extension":"123","organization_id":"org","role_id":"role","status":"ACTIVE"}],"row_count":1}`},
		"CloudconnectAwsAccount": {NewCloudconnectAwsAccountDataSource, `{"account_id":"a"}`,
			`{"accountID":"a","supportedFeatures":[{"name":"compute","hasRequiredPermissions":false}]}`,
			`{"account_id":"a","supported_features":[{"name":"compute","has_required_permissions":false}],"enabled_features":[]}`},
		"CloudconnectAwsAccountWithBucket": {NewCloudconnectAwsAccountDataSource, `{"account_id":"a"}`,
			`{"accountID":"a","s3Bucket":"bucket","s3BucketRegion":"us-east-1","roleArn":"arn:aws:iam::123456789012:role/DoiTRole","timeLinked":"2026-07-05T10:15:01Z","enabledFeatures":["compute"]}`,
			`{"account_id":"a","s3bucket":"bucket","s3bucket_region":"us-east-1","role_arn":"arn:aws:iam::123456789012:role/DoiTRole","time_linked":"2026-07-05T10:15:01Z","enabled_features":["compute"],"supported_features":[]}`},
		"CloudconnectSupportedFeatures": {NewCloudconnectSupportedFeaturesDataSource, `{"account_id":"a"}`,
			`{"supportedFeatures":[{"name":"compute","hasRequiredPermissions":false}]}`,
			`{"account_id":"a","supported_features":[{"name":"compute","has_required_permissions":false}]}`},
		"LabelAssignments": {NewLabelAssignmentsDataSource, `{"id":"1"}`,
			`{"assignments":[{"objectId":"r","objectType":"report"}]}`,
			`{"id":"1","assignments":[{"object_id":"r","object_type":"report"}]}`},
	} {
		t.Run(name, fixture.check)
	}
}

func TestResourceMappingDefaults(t *testing.T) {
	t.Parallel()
	var folder folderResourceModel
	mapFolderToModel(&models.Folder{}, &folder)
	if !folder.ParentFolderId.Equal(types.StringValue("root")) {
		t.Errorf("parent folder = %s, want root", folder.ParentFolderId)
	}
	var account cloudconnectAwsAccountResourceModel
	requireNoDiags(t, "account", mapCloudConnectAwsAccountToModel(t.Context(), &models.AwsAccountResponse{}, &account))
	if !account.S3bucket.Equal(types.StringValue("")) || !account.S3bucketRegion.Equal(types.StringValue("")) {
		t.Errorf("omitted bucket and region must be empty strings, got %s and %s", account.S3bucket, account.S3bucketRegion)
	}
}

func TestLabelResourceTimestamp(t *testing.T) {
	t.Parallel()
	created := time.Date(2026, 7, 5, 12, 15, 1, 123456789, time.FixedZone("UTC+2", 2*60*60))
	var state labelResourceModel
	mapLabelToModel(&models.LabelListItem{CreateTime: &created}, &state)
	if got := state.CreateTime.ValueString(); got != "2026-07-05T12:15:01.123456789+02:00" {
		t.Errorf("resource create_time lost precision or offset: %q", got)
	}
}

func TestPairedDataSourceMapping(t *testing.T) {
	t.Parallel()
	for name, fixture := range map[string]mappingFixture{
		"Commitment": {NewCommitmentDataSource, `{"id":"a"}`,
			`{"id":"b","cloudProvider":"aws","startDate":"2026-07-05T12:15:01.123+02:00","periods":[{"cashAttainment":0.1}]}`,
			`{"id":"a","cloud_provider":"aws","start_date":"2026-07-05T10:15:01.123Z","periods":[{"cash_attainment":0.1}]}`},
		"Commitments": {NewCommitmentsDataSource, `{}`,
			`{"commitments":[{"id":"b","cloudProvider":"aws","startDate":"2026-07-05T12:15:01.123+02:00","periods":[{"cashAttainment":0.1}]},{}]}`,
			`{"commitments":[{"id":"b","cloud_provider":"aws","start_date":"2026-07-05T10:15:01.123Z","periods":[{"cash_attainment":0.1}]},{"periods":[]}],"row_count":2}`},
		"Anomaly": {NewAnomalyDataSource, `{"id":"a"}`,
			`{
				"acknowledged":false,"actualCost":0.3,"allocations":[{"id":"1","name":"n"}],
				"notifications":[{"channel":"email","timestamp":"2026-07-05T12:15:01.123+02:00"}],
				"resourceData":[{"labels":[{"key":"k","value":"v"}]}],"top3SKUs":[{"name":"abc"}],
				"linkedAnomalies":["b"],"status":"open","customerFeedback":{"reviewStatus":"new"}
			}`,
			`{
				"id":"a","acknowledged":false,"actual_cost":0.3,"allocations":[{"id":"1","name":"n"}],"attribution":"",
				"billing_account":"","cost_of_anomaly":0,"initial_notifications":[],"linked_anomalies":["b"],
				"monitor_level":"","notifications":[{"channel":"email","timestamp":"2026-07-05T10:15:01.123Z"}],
				"platform":"","resource_data":[{"labels":[{"key":"k","value":"v"}]}],"scope":"","service_name":"",
				"severity_level":"","start_time":0,"status":"open","time_frame":"","top3skus":[{"name":"abc"}],
				"customer_feedback":{"review_status":"new"}
			}`},
		"Anomalies": {NewAnomaliesDataSource, `{}`,
			`{
				"anomalies":[{
					"acknowledged":false,"actualCost":0.3,"allocations":[{"id":"1","name":"n"}],
					"notifications":[{"channel":"email","timestamp":"2026-07-05T12:15:01.123+02:00"}],
					"resourceData":[{"labels":[{"key":"k","value":"v"}]}],"top3SKUs":[{"name":"abc"}],
					"linkedAnomalies":["b"],"status":"open"
				}],
				"totalCount":4,"truncated":true
			}`,
			`{
				"anomalies":[{
					"acknowledged":false,"actual_cost":0.3,"allocations":[{"id":"1","name":"n"}],"attribution":"",
					"billing_account":"","cost_of_anomaly":0,"initial_notifications":[],"linked_anomalies":["b"],
					"monitor_level":"","notifications":[{"channel":"email","timestamp":"2026-07-05T10:15:01.123Z"}],
					"platform":"","resource_data":[{"labels":[{"key":"k","value":"v"}]}],"scope":"","service_name":"",
					"severity_level":"","start_time":0,"status":"open","time_frame":"","top3skus":[{"name":"abc"}]
				}],
				"anomaly_summary":{"count_by_severity":{"critical":0,"information":0,"warning":0},"total_cost_of_anomaly":0},
				"row_count":1,"total_count":4,"total_count_exact":false,"truncated":false
			}`},
		"Ps4cAwsOrganization": {NewPs4cAwsOrganizationDataSource, `{"management_account_id":"a"}`,
			`{"managementAccountId":"a","onboardingStatus":{"compute":{"status":"pending"}}}`,
			`{"management_account_id":"a","onboarding_status":{"compute":{"status":"pending"}}}`},
		"Ps4cAwsOrganizations": {NewPs4cAwsOrganizationsDataSource, `{}`,
			`{"items":[{"managementAccountId":"a","onboardingStatus":{"compute":{"status":"pending"}}}]}`,
			`{"items":[{"management_account_id":"a","onboarding_status":{"compute":{"status":"pending"}}}],"row_count":1}`},
		"Ps4cGcpBillingAccount": {NewPs4cGcpBillingAccountDataSource, `{"billing_account_id":"a"}`,
			`{"billingAccountId":"a","cudExportHealthy":false}`,
			`{"billing_account_id":"a","cud_export_healthy":false,"onboarding_status":[],"stats30d":[],"savings_totals":[],"daily_coverage":[],"monthly_stats":[]}`},
		"Ps4cGcpBillingAccounts": {NewPs4cGcpBillingAccountsDataSource, `{}`,
			`{"items":[{"billingAccountId":"a","cudExportHealthy":false}]}`,
			`{"items":[{"billing_account_id":"a","cud_export_healthy":false,"onboarding_status":[],"stats30d":[],"savings_totals":[]}],"row_count":1}`},
		"Ps4cCommitmentPolicy": {NewPs4cCommitmentPolicyDataSource, `{"policy_id":"a"}`,
			`{"id":"a","name":"policy","targetCoverage":0.3}`,
			`{
				"id":"a","name":"policy","target_coverage":0.3,"lookback_days":0,"ladder_step_percent":0,
				"bootstrap_percent":0,"is_built_in":false,"policy_id":"a","assignments":[]
			}`},
		"Ps4cCommitmentPolicies": {NewPs4cCommitmentPoliciesDataSource, `{}`,
			`{"items":[{"id":"a","name":"policy","targetCoverage":0.3}],"rowCount":1}`,
			`{"items":[{"id":"a","name":"policy","target_coverage":0.3,"lookback_days":0,"ladder_step_percent":0,"bootstrap_percent":0,"is_built_in":false}],"row_count":1}`},
		"Ps4cGcpRecommendation": {NewPs4cGcpRecommendationDataSource, `{"billing_account_id":"a","gcp_service":"compute"}`,
			`{"recommendation":{"service":"compute","currentCommitment":0.1}}`,
			`{
				"billing_account_id":"a","gcp_service":"compute","region":"global","granularity":"day",
				"eligible_usage":[],"recommendation":{"service":"compute","current_commitment":0.1}
			}`},
		"Ps4cGcpRecommendations": {NewPs4cGcpRecommendationsDataSource, `{"billing_account_id":"a","gcp_service":"compute"}`,
			`{"items":[{"service":"compute","currentCommitment":0.1}]}`,
			`{"billing_account_id":"a","gcp_service":"compute","items":[{"service":"compute","current_commitment":0.1}],"row_count":1}`},
		"Invoice": {NewInvoiceDataSource, `{"id":"a"}`,
			`{"id":"a","balanceAmount":0.3,"status":"paid","lineItems":[{"price":0.1}]}`,
			`{"id":"a","balance_amount":0.3,"status":"paid","line_items":[{"price":0.1}]}`},
		"Invoices": {NewInvoicesDataSource, `{}`,
			`{"invoices":[{"id":"a","balanceAmount":0.3,"status":"paid"}]}`,
			`{"invoices":[{"id":"a","balance_amount":0.3,"status":"paid"}],"row_count":1}`},
		"SupportRequest": {NewSupportRequestDataSource, `{"ticket_id":1}`,
			`{"id":2,"platform":"aws","severity":"high","description":"desc","tags":["z","a"]}`,
			`{"ticket_id":1,"id":2,"platform":"aws","severity":"high","description":"desc","tags":["z","a"]}`},
		"SupportRequests": {NewSupportRequestsDataSource, `{}`,
			`{"tickets":[{"id":2,"platform":"aws","severity":"high"}]}`,
			`{"tickets":[{"id":2,"platform":"aws","severity":"high","tags":[]}],"row_count":1}`},
		"CloudIncident": {NewCloudIncidentDataSource, `{"id":"a"}`,
			`{"id":"a","platform":"aws","title":"down","status":"open","summary":"s"}`,
			`{"id":"a","platform":"aws","title":"down","status":"open","summary":"s"}`},
		"CloudIncidents": {NewCloudIncidentsDataSource, `{}`,
			`{"incidents":[{"id":"a","platform":"aws","title":"down","status":"open"}],"pageToken":"next"}`,
			`{"incidents":[{"id":"a","platform":"aws","title":"down","status":"open"}],"page_token":"next","row_count":1}`},
		"Widget": {NewWidgetDataSource, `{"widget_id":"q"}`,
			`{
				"id":"a","alias":"w","type":"metric","kind":"cost","generateTime":"2026-07-05T12:15:01.123+02:00",
				"result":{
					"monetaryMetric":{
						"value":{"amount":"1.2","currency":"EUR"},
						"period":{"startTime":"2026-07-05T12:15:01.123+02:00","endTime":"2026-07-05T12:15:01.123+02:00"}
					}
				}
			}`,
			`{
				"id":"a","alias":"w","type":"metric","kind":"cost","widget_id":"q",
				"generate_time":"2026-07-05T10:15:01.123Z",
				"result":{
					"monetary_metric":{
						"value":{"amount":"1.2","currency":"EUR"},
						"period":{"start_time":"2026-07-05T10:15:01.123Z","end_time":"2026-07-05T10:15:01.123Z"}
					}
				}
			}`},
		"Widgets": {NewWidgetsDataSource, `{}`,
			`{"items":[{"id":"a","alias":"w","type":"metric","kind":"cost"}],"rowCount":1}`,
			`{"items":[{"id":"a","alias":"w","type":"metric","kind":"cost","name":"","description":""}],"row_count":1}`},
		"CloudDiagramsSnapshot": {NewCloudDiagramsSnapshotDataSource, `{"id":"a","snapshot_id":"s"}`,
			`{"_id":"s","createdAt":"2026-07-05T12:15:01.123+02:00","prevState":"p"}`,
			`{"id":"a","snapshot_id":"s","created_at":"2026-07-05T10:15:01.123Z","prev_state":"p"}`},
		"CloudDiagramsSnapshots": {NewCloudDiagramsSnapshotsDataSource, `{"id":"a"}`,
			`[{"_id":"s","createdAt":"2026-07-05T12:15:01.123+02:00","prevState":"p"}]`,
			`{"id":"a","cloud_diagrams_snapshots":[{"created_at":"2026-07-05T10:15:01.123Z","prev_state":"p","_id":"s"}]}`},
	} {
		t.Run(name, fixture.check)
	}
}
