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

	// Share the common JSON fields across each pair. Keep the expected state
	// independent of the API representation and the production mappers.
	const (
		commitment = `
			"name":"annual","currency":"USD","cloudProvider":"aws","createTime":101,"updateTime":202,
			"startDate":"2026-07-05T12:15:01.123+02:00","endDate":"2027-07-05T10:15:01Z",
			"totalCommitmentValue":100.1,"totalCurrentAttainment":40.2,"totalForecastValue":90.3,"totalMarketplaceSpend":20.4,
			"periods":[{"cashAttainment":0.1,"commitmentValue":10.2,"forecastValue":9.3,
				"marketplaceLimitAmount":4.4,"marketplaceLimitPercentage":5.5,"marketplaceSpend":3.6,
				"rolloverFromPrevPeriod":0.7,"shortfallRollover":0.8,
				"startDate":"2026-07-06T00:00:00Z","endDate":"2026-08-06T00:00:00Z"}]`
		commitmentState = `
			"name":"annual","currency":"USD","cloud_provider":"aws","create_time":101,"update_time":202,
			"start_date":"2026-07-05T10:15:01.123Z","end_date":"2027-07-05T10:15:01Z",
			"total_commitment_value":100.1,"total_current_attainment":40.2,"total_forecast_value":90.3,"total_marketplace_spend":20.4,
			"periods":[{"cash_attainment":0.1,"commitment_value":10.2,"forecast_value":9.3,
				"marketplace_limit_amount":4.4,"marketplace_limit_percentage":5.5,"marketplace_spend":3.6,
				"rollover_from_prev_period":0.7,"shortfall_rollover":0.8,
				"start_date":"2026-07-06T00:00:00Z","end_date":"2026-08-06T00:00:00Z"}]`

		anomaly = `
			"acknowledged":true,"acknowledgedAt":"2026-07-06T14:00:00.123+02:00","acknowledgedBy":"owner@example.com",
			"actualCost":12.3,"expectedMaxCost":8.2,"costOfAnomaly":4.1,"allocations":[{"id":"1","name":"n"}],
			"attribution":"team","billingAccount":"billing","deactivationReason":"expired","endTime":202,
			"entityLabel":"Project","entityName":"sample","monitorLevel":"service","platform":"gcp",
			"providerDisplayName":"Google Cloud","scope":"prod","serviceName":"compute","severityLevel":"warning",
			"startTime":101,"status":"inactive","timeFrame":"daily","linkedAnomalies":["b"],
			"initialNotifications":[{"channel":"slack","timestamp":"2026-07-05T09:00:00Z"}],
			"notifications":[{"channel":"email","timestamp":"2026-07-05T12:15:01.123+02:00"}],
			"resourceData":[{"cost":3.2,"operation":"run","resourceId":"vm","skuDescription":"cpu",
				"labels":[{"cost":1.4,"key":"k","value":"v"}]}],"top3SKUs":[{"name":"abc","cost":2.5}]`
		anomalyState = `
			"acknowledged":true,"acknowledged_at":"2026-07-06T12:00:00.123Z","acknowledged_by":"owner@example.com",
			"actual_cost":12.3,"expected_max_cost":8.2,"cost_of_anomaly":4.1,"allocations":[{"id":"1","name":"n"}],
			"attribution":"team","billing_account":"billing","deactivation_reason":"expired","end_time":202,
			"entity_label":"Project","entity_name":"sample","monitor_level":"service","platform":"gcp",
			"provider_display_name":"Google Cloud","scope":"prod","service_name":"compute","severity_level":"warning",
			"start_time":101,"status":"inactive","time_frame":"daily","linked_anomalies":["b"],
			"initial_notifications":[{"channel":"slack","timestamp":"2026-07-05T09:00:00Z"}],
			"notifications":[{"channel":"email","timestamp":"2026-07-05T10:15:01.123Z"}],
			"resource_data":[{"cost":3.2,"operation":"run","resource_id":"vm","sku_description":"cpu",
				"labels":[{"cost":1.4,"key":"k","value":"v"}]}],"top3skus":[{"name":"abc","cost":2.5}]`

		policy         = `"id":"a","name":"policy","targetCoverage":0.3,"lookbackDays":30,"ladderStepPercent":5.1,"bootstrapPercent":10.2,"isBuiltIn":true`
		policyState    = `"id":"a","name":"policy","target_coverage":0.3,"lookback_days":30,"ladder_step_percent":5.1,"bootstrap_percent":10.2,"is_built_in":true`
		recommendation = `{"service":"compute","currentCommitment":0.1,"estimatedAverageCoverage":0.2,
			"potentialAdditionalSavings":3.4,"policy":"balanced","recommendedCommitment":5.6}`
		recommendationState = `{"service":"compute","current_commitment":0.1,"estimated_average_coverage":0.2,
			"potential_additional_savings":3.4,"policy":"balanced","recommended_commitment":5.6}`

		invoice = `"id":"a","balanceAmount":0.3,"totalAmount":7.5,"currency":"USD","dueDate":202,"invoiceDate":101,
			"platform":"aws","status":"paid","url":"https://example.com/invoice"`
		invoiceState = `"id":"a","balance_amount":0.3,"total_amount":7.5,"currency":"USD","due_date":202,"invoice_date":101,
			"platform":"aws","status":"paid","url":"https://example.com/invoice"`
		ticket = `"id":2,"createTime":101,"updateTime":202,"is_public":true,"platform":"aws","product":"EC2",
			"requester":"a@example.com","severity":"high","status":"open","subject":"Question","tags":["z","a"],"urlUI":"https://example.com/ticket"`
		ticketState = `"id":2,"create_time":101,"update_time":202,"is_public":true,"platform":"aws","product":"EC2",
			"requester":"a@example.com","severity":"high","status":"open","subject":"Question","tags":["z","a"],"url_ui":"https://example.com/ticket"`
		incident      = `"id":"a","createTime":101,"product":"EC2","platform":"aws","title":"down","status":"open"`
		incidentState = `"id":"a","create_time":101,"product":"EC2","platform":"aws","title":"down","status":"open"`
	)

	for name, fixture := range map[string]mappingFixture{
		"Commitment": {NewCommitmentDataSource, `{"id":"a"}`,
			`{"id":"b",` + commitment + `}`,
			`{"id":"a",` + commitmentState + `}`},
		"Commitments": {NewCommitmentsDataSource, `{}`,
			`{"commitments":[{"id":"b",` + commitment + `},{}]}`,
			`{"commitments":[{"id":"b",` + commitmentState + `},{"periods":[]}],"row_count":2}`},
		"Anomaly": {NewAnomalyDataSource, `{"id":"a"}`,
			`{` + anomaly + `,"customerFeedback":{"reviewStatus":"RESOLVED","resolution":"NOT_ANOMALY",
				"resolutionNote":{"reason":"EXPECTED_COST_SPIKE"},"updatedAt":"2026-07-07T11:00:00+02:00","updatedBy":"admin@example.com"}}`,
			`{"id":"a",` + anomalyState + `,"customer_feedback":{"review_status":"RESOLVED","resolution":"NOT_ANOMALY",
				"resolution_note":{"reason":"EXPECTED_COST_SPIKE"},"updated_at":"2026-07-07T09:00:00Z","updated_by":"admin@example.com"}}`},
		"Anomalies": {NewAnomaliesDataSource, `{}`,
			`{"anomalies":[{"id":"api-id",` + anomaly + `}],"totalCount":4,"truncated":true}`,
			`{"anomalies":[{"id":"api-id",` + anomalyState + `}],
				"anomaly_summary":{"count_by_severity":{"critical":0,"information":0,"warning":0},"total_cost_of_anomaly":0},
				"row_count":1,"total_count":4,"total_count_exact":false,"truncated":false}`},
		"Ps4cAwsOrganization": {NewPs4cAwsOrganizationDataSource, `{"management_account_id":"a"}`,
			`{"managementAccountId":"a","savingsPlansSyncTime":"2026-07-05T12:15:01.123+02:00","onboardingStatus":{"compute":{"status":"pending"}}}`,
			`{"management_account_id":"a","savings_plans_sync_time":"2026-07-05T10:15:01.123Z","onboarding_status":{"compute":{"status":"pending"}}}`},
		"Ps4cAwsOrganizations": {NewPs4cAwsOrganizationsDataSource, `{}`,
			`{"items":[{"managementAccountId":"a","savingsPlansSyncTime":"2026-07-05T12:15:01.123+02:00","onboardingStatus":{"compute":{"status":"pending"}}}]}`,
			`{"items":[{"management_account_id":"a","savings_plans_sync_time":"2026-07-05T10:15:01.123Z","onboarding_status":{"compute":{"status":"pending"}}}],"row_count":1}`},
		"Ps4cGcpBillingAccount": {NewPs4cGcpBillingAccountDataSource, `{"billing_account_id":"a"}`,
			`{"billingAccountId":"a","commitmentsSyncTime":"2026-07-05T14:15:01.456+02:00","cudExportHealthy":false}`,
			`{"billing_account_id":"a","commitments_sync_time":"2026-07-05T12:15:01.456Z","cud_export_healthy":false,"onboarding_status":[],"stats30d":[],"savings_totals":[],"daily_coverage":[],"monthly_stats":[]}`},
		"Ps4cGcpBillingAccounts": {NewPs4cGcpBillingAccountsDataSource, `{}`,
			`{"items":[{"billingAccountId":"a","commitmentsSyncTime":"2026-07-05T14:15:01.456+02:00","cudExportHealthy":false}]}`,
			`{"items":[{"billing_account_id":"a","commitments_sync_time":"2026-07-05T12:15:01.456Z","cud_export_healthy":false,"onboarding_status":[],"stats30d":[],"savings_totals":[]}],"row_count":1}`},
		"Ps4cCommitmentPolicy": {NewPs4cCommitmentPolicyDataSource, `{"policy_id":"a"}`,
			`{` + policy + `}`,
			`{` + policyState + `,"policy_id":"a","assignments":[]}`},
		"Ps4cCommitmentPolicies": {NewPs4cCommitmentPoliciesDataSource, `{}`,
			`{"items":[{` + policy + `}],"rowCount":1}`,
			`{"items":[{` + policyState + `}],"row_count":1}`},
		"Ps4cGcpRecommendation": {NewPs4cGcpRecommendationDataSource, `{"billing_account_id":"a","gcp_service":"compute"}`,
			`{"recommendation":` + recommendation + `}`,
			`{"billing_account_id":"a","gcp_service":"compute","region":"global","granularity":"day",
				"eligible_usage":[],"recommendation":` + recommendationState + `}`},
		"Ps4cGcpRecommendations": {NewPs4cGcpRecommendationsDataSource, `{"billing_account_id":"a","gcp_service":"compute"}`,
			`{"items":[` + recommendation + `]}`,
			`{"billing_account_id":"a","gcp_service":"compute","items":[` + recommendationState + `],"row_count":1}`},
		"Invoice": {NewInvoiceDataSource, `{"id":"a"}`,
			`{` + invoice + `,"lineItems":[{"currency":"EUR","description":"Compute","details":"two cores","price":0.1,"qty":2.5,"type":"usage"}]}`,
			`{` + invoiceState + `,"line_items":[{"currency":"EUR","description":"Compute","details":"two cores","price":0.1,"qty":2.5,"type":"usage"}]}`},
		"InvoiceWithoutLineItems": {NewInvoiceDataSource, `{"id":"a"}`,
			`{"id":"a"}`,
			`{"id":"a","line_items":[]}`},
		"Invoices": {NewInvoicesDataSource, `{}`,
			`{"invoices":[{` + invoice + `}]}`,
			`{"invoices":[{` + invoiceState + `}],"row_count":1}`},
		"SupportRequest": {NewSupportRequestDataSource, `{"ticket_id":1}`,
			`{` + ticket + `,"description":"Issue","platform_info":"account"}`,
			`{"ticket_id":1,` + ticketState + `,"description":"Issue","platform_info":"account"}`},
		"SupportRequestWithoutTags": {NewSupportRequestDataSource, `{"ticket_id":1}`,
			`{"id":2}`,
			`{"ticket_id":1,"id":2,"tags":[]}`},
		"SupportRequests": {NewSupportRequestsDataSource, `{}`,
			`{"tickets":[{` + ticket + `},{"id":3}]}`,
			`{"tickets":[{` + ticketState + `},{"id":3,"tags":[]}],"row_count":2}`},
		"CloudIncident": {NewCloudIncidentDataSource, `{"id":"a"}`,
			`{` + incident + `,"summary":"Outage","description":"Region offline","symptoms":"Timeouts","workaround":"Fail over"}`,
			`{` + incidentState + `,"summary":"Outage","description":"Region offline","symptoms":"Timeouts","workaround":"Fail over"}`},
		"CloudIncidents": {NewCloudIncidentsDataSource, `{}`,
			`{"incidents":[{` + incident + `},{"id":"b"}],"pageToken":"next"}`,
			`{"incidents":[{` + incidentState + `},{"id":"b"}],"page_token":"next","row_count":2}`},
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
			`{"items":[{"id":"a","alias":"w","type":"metric","kind":"cost","name":"Spend","description":"Monthly costs"}],"rowCount":1}`,
			`{"items":[{"id":"a","alias":"w","type":"metric","kind":"cost","name":"Spend","description":"Monthly costs"}],"row_count":1}`},
		"CloudDiagramsSnapshot": {NewCloudDiagramsSnapshotDataSource, `{"id":"a","snapshot_id":"s"}`,
			`{"_id":"api-id","createdAt":"2026-07-05T12:15:01.123+02:00","prevState":"p","name":"Snapshot"}`,
			`{"id":"a","snapshot_id":"s","created_at":"2026-07-05T10:15:01.123Z","prev_state":"p","name":"Snapshot"}`},
		"CloudDiagramsSnapshots": {NewCloudDiagramsSnapshotsDataSource, `{"id":"a"}`,
			`[{"_id":"s","createdAt":"2026-07-05T12:15:01.123+02:00","prevState":"p","name":"Snapshot"}]`,
			`{"id":"a","cloud_diagrams_snapshots":[{"created_at":"2026-07-05T10:15:01.123Z","prev_state":"p","name":"Snapshot","_id":"s"}]}`},
	} {
		t.Run(name, fixture.check)
	}
}
