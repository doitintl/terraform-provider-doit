package provider

import (
	"net/http"
	"net/url"
	"testing"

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
	if !state.Raw.Equal(want) {
		t.Errorf("state differs from expected mapping: %s\nwant %s", state.Raw, want)
	}
	if n := len(server.calls()); n != 1 {
		t.Errorf("got %d requests, want 1", n)
	}
}

func TestResourceDataSourceMapping(t *testing.T) {
	t.Parallel()
	for name, fixture := range map[string]mappingFixture{
		"Annotation": {NewAnnotationDataSource, `{"id":"1"}`,
			`{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T12:15:01.123+02:00","createTime":"2026-07-05T12:15:01.123+02:00"}`,
			`{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T10:15:01.123Z","create_time":"2026-07-05T10:15:01.123Z"}`},
		"Annotations": {NewAnnotationsDataSource, `{}`,
			`{"annotations":[{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T12:15:01.123+02:00","createTime":"2026-07-05T12:15:01.123+02:00"}]}`,
			`{"annotations":[{"id":"1","content":"note","labels":[{"id":"L","name":"label"}],"reports":[],"timestamp":"2026-07-05T12:15:01+02:00","create_time":"2026-07-05T12:15:01+02:00"}],"row_count":1}`},
		"Label": {NewLabelDataSource, `{"id":"1"}`,
			`{"id":"1","color":"blue","name":"hello","createTime":"2026-07-05T12:15:01.123+02:00"}`,
			`{"id":"1","color":"blue","name":"hello","create_time":"2026-07-05T10:15:01Z"}`},
		"Labels": {NewLabelsDataSource, `{}`,
			`{"labels":[{"id":"1","color":"blue","name":"hello","createTime":"2026-07-05T12:15:01.123+02:00"}]}`,
			`{"labels":[{"id":"1","color":"blue","name":"hello","create_time":"2026-07-05T12:15:01+02:00"}],"row_count":1}`},
		"Asset": {NewAssetDataSource, `{"id":"1"}`,
			`{"id":"1","properties":{"subscription":{"plan":{"planName":"p"}}}}`,
			`{"id":"1","properties":{"subscription":{"plan":{"plan_name":"p"}}}}`},
		"Assets": {NewAssetsDataSource, `{}`,
			`{"assets":[{"id":"1","support":{"tier":"basic"}},{"id":"2"}]}`,
			`{"assets":[{"id":"1","support":{"tier":"basic"}},{"id":"2"}],"row_count":2}`},
		"CustomTheme": {NewCustomThemeDataSource, `{"id":"1"}`,
			`{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primaryColor":"red","createTime":"2026-07-05T12:15:01.123+02:00"}`,
			`{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primary_color":"red","create_time":"2026-07-05T12:15:01.123+02:00"}`},
		"CustomThemes": {NewCustomThemesDataSource, `{}`,
			`{"themes":[{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primaryColor":"red"}]}`,
			`{"themes":[{"id":"1","colors":{"dark":[],"light":["#abcdef","#ffffff"]},"name":"theme","primary_color":"red"}],"row_count":1}`},
		"ActiveTheme": {NewActiveThemeDataSource, `{}`,
			`{"themeId":""}`,
			`{"theme_id":"default"}`},
		"Customer": {NewCustomerDataSource, `{"customer_id":"1"}`,
			`{"id":"1","settings":{}}`,
			`{"id":"1","customer_id":"1","domains":[],"settings":{"allowed_invite_domains":[]}}`},
		"DatahubDataset": {NewDatahubDatasetDataSource, `{"name":"a"}`,
			`{"name":"a","dimensions":[{"key":"k","type":"s"}],"metrics":[]}`,
			`{"name":"a","dimensions":[{"key":"k","type":"s"}],"metrics":[]}`},
		"DatahubDatasets": {NewDatahubDatasetsDataSource, `{}`,
			`{"datasets":[{"name":"a","dimensions":[{"key":"k","type":"s"}],"metrics":[]},{"name":"b"}]}`,
			`{"datasets":[{"name":"a","dimensions":[{"key":"k","type":"s"}],"metrics":[]},{"name":"b","metrics":[],"dimensions":[]}]}`},
		"Folder": {NewFolderDataSource, `{"id":"1"}`,
			`{"id":"1"}`,
			`{"id":"1"}`},
		"Folders": {NewFoldersDataSource, `{}`,
			`{"folders":[{"id":"1"}]}`,
			`{"folders":[{"id":"1"}],"row_count":1}`},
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
		"Sharing": {NewSharingDataSource, `{"resource_id":"1","resource_type":"report"}`,
			`{"id":"1","public":"","permissions":[{"user":"u","role":"owner"}]}`,
			`{"id":"1","resource_id":"1","resource_type":"report","permissions":[{"user":"u","role":"owner"}]}`},
		"Users": {NewUsersDataSource, `{}`,
			`{"users":[{"id":"1","email":"a@example.com","phone":"491","status":"ACTIVE"}]}`,
			`{"users":[{"id":"1","email":"a@example.com","phone":"491","status":"ACTIVE"}],"row_count":1}`},
		"CloudconnectAwsAccount": {NewCloudconnectAwsAccountDataSource, `{"account_id":"a"}`,
			`{"accountID":"a","supportedFeatures":[{"name":"compute","hasRequiredPermissions":false}]}`,
			`{"account_id":"a","supported_features":[{"name":"compute","has_required_permissions":false}],"enabled_features":[]}`},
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
