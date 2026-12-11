package provider

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ provider.Provider = (*doitProvider)(nil)
)

// HostURL is the default DoiT API URL.
const HostURL string = "https://api.doit.com"

// doitProviderModel maps provider schema data to a Go type.
type doitProviderModel struct {
	Host            types.String `tfsdk:"host"`
	DoiTAPITOken    types.String `tfsdk:"api_token"`
	CustomerContext types.String `tfsdk:"customer_context"`
	RequestTimeout  types.String `tfsdk:"request_timeout"`
}

// New is a helper function to simplify provider server and testing implementation.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &doitProvider{
			version: version,
		}
	}
}

// doitProvider is the provider implementation.
type doitProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// Metadata returns the provider type name.
func (p *doitProvider) Metadata(ctx context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	tflog.Debug(ctx, "provider Metadata")
	resp.TypeName = "doit"
	resp.Version = p.version
}

// Schema defines the provider-level schema for configuration data.
func (p *doitProvider) Schema(ctx context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	tflog.Debug(ctx, "provider Schema")
	resp.Schema = schema.Schema{
		Description: "The DoiT Cloud Intelligence Terraform Provider allows you to manage DoiT Cloud Intelligence resources using the DoiT API.",
		Attributes: map[string]schema.Attribute{
			"host": schema.StringAttribute{
				Description: "URI for DoiT API. May also be provided via DOIT_HOST environment variable. Defaults to " + HostURL + ".",
				Optional:    true,
			},
			"api_token": schema.StringAttribute{
				Description: "API Token to access DoiT API. May also be provided by DOIT_API_TOKEN " +
					"environment variable. Refer to " +
					"https://developer.doit.com/docs/start",
				Optional:  true,
				Sensitive: true,
			},
			"customer_context": schema.StringAttribute{
				Description: "Customer context. May also be provided by DOIT_CUSTOMER_CONTEXT " +
					"environment variable. This field is required for DoiT employees only.",
				Optional: true,
			},
			"request_timeout": schema.StringAttribute{
				// Durations are spelled out rather than interpolated from the
				// constants: Duration.String() would render 150s as "2m30s",
				// which is not how a user writes the value.
				Description: "Timeout for individual HTTP requests to the DoiT API, as a duration " +
					"string (e.g. \"150s\", \"4m\"). Defaults to \"150s\". " +
					"Must be greater than \"120s\" so that slow requests surface the API's own " +
					"timeout response instead of an opaque local deadline error, and should stay " +
					"below the operation timeouts so retries remain possible. " +
					"May also be provided via DOIT_REQUEST_TIMEOUT environment variable.",
				Optional: true,
				Validators: []validator.String{
					requestTimeoutValidator{},
				},
			},
		},
	}
}

// Configure prepares a doit API client for data sources and resources.
func (p *doitProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	tflog.Debug(ctx, "provider Configure")

	doiTAPIToken := ""
	host := ""
	customerContext := ""
	tflog.Info(ctx, "Configuring DoiT client")
	tflog.Trace(ctx, "[TRACE] Calling Program::")

	ctx = tflog.SetField(ctx, "doit_host", host)
	ctx = tflog.SetField(ctx, "doit_api_token", doiTAPIToken)
	ctx = tflog.SetField(ctx, "doit_customer_context", customerContext)
	ctx = tflog.MaskFieldValuesWithFieldKeys(ctx, "doit_api_token")

	tflog.Debug(ctx, "Creating DoiT Console client")

	// Retrieve provider data from configuration
	var config doitProviderModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// If practitioner provided a configuration value for any of the
	// attributes, it must be a known value.

	if config.Host.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Unknown DoiT API Host",
			"-The provider cannot create the DoiT API client as there is an unknown configuration value for the DoiT API host. "+
				"Either target apply the source of the value first, set the value statically in the configuration, or use the DOIT_HOST environment variable.",
		)
	}

	if config.DoiTAPITOken.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("doiTAPITOken"),
			"Unknown DoiT API DoiTAPITOken",
			"-The provider cannot create the DoiT API client as there is an unknown configuration value for the DoiT API doiTAPITOken. "+
				"Either target apply the source of the value first, set the value statically in the configuration, or use the DOIT_API_TOKEN environment variable.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	// Default values to environment variables, but override
	// with Terraform configuration value if set.
	doiTAPIToken = os.Getenv("DOIT_API_TOKEN")
	host = os.Getenv("DOIT_HOST")
	customerContext = os.Getenv("DOIT_CUSTOMER_CONTEXT")

	if !config.Host.IsNull() {
		host = config.Host.ValueString()
	}

	if !config.CustomerContext.IsNull() {
		customerContext = config.CustomerContext.ValueString()
	}

	if !config.DoiTAPITOken.IsNull() {
		doiTAPIToken = config.DoiTAPITOken.ValueString()
	}

	// If any of the expected configurations are missing, return
	// errors with provider-specific guidance.

	if host == "" {
		/*resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Missing DoiT API Host",
			"The provider cannot create the DoiT API client as there is a missing or empty value for the DoiT API host. "+
				"Set the host value in the configuration or use the DOIT_HOST environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)*/
		host = HostURL
	}

	if doiTAPIToken == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("doiTAPIToken"),
			"Missing DoiT API Token",
			"The provider cannot create the DoiT API client as there is a missing or empty value for the DoiT API token. "+
				"Set the doiTAPIToken value in the configuration or use the DOIT_API_TOKEN environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	// Parse request timeout
	requestTimeout := DefaultRequestTimeout
	if v := os.Getenv("DOIT_REQUEST_TIMEOUT"); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			requestTimeout = parsed
		} else {
			resp.Diagnostics.AddAttributeError(
				path.Root("request_timeout"),
				"Invalid DOIT_REQUEST_TIMEOUT",
				fmt.Sprintf("Could not parse DOIT_REQUEST_TIMEOUT environment variable %q as a duration: %s", v, err),
			)
		}
	}
	if !config.RequestTimeout.IsNull() && !config.RequestTimeout.IsUnknown() {
		if parsed, err := time.ParseDuration(config.RequestTimeout.ValueString()); err == nil {
			requestTimeout = parsed
		} else {
			resp.Diagnostics.AddAttributeError(
				path.Root("request_timeout"),
				"Invalid Request Timeout",
				fmt.Sprintf("Could not parse request_timeout %q as a duration: %s. Use Go duration format, e.g. \"150s\", \"4m\", \"1h\".", config.RequestTimeout.ValueString(), err),
			)
		}
	}

	if requestTimeout <= 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("request_timeout"),
			"Invalid Request Timeout",
			fmt.Sprintf("request_timeout must be a positive duration, got %q. Use Go duration format, e.g. \"150s\", \"4m\", \"1h\".", requestTimeout.String()),
		)
	} else {
		// Check the resolved value against the timeout ordering invariant. The
		// schema validator covers the HCL attribute at validate time; this is
		// the only path that also covers DOIT_REQUEST_TIMEOUT.
		resp.Diagnostics.Append(validateRequestTimeout(requestTimeout)...)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Request timeout configured", map[string]any{"timeout": requestTimeout.String()})

	// Create a new DoiT client using the configuration values
	clients, err := newAPIClients(host, doiTAPIToken, customerContext, req.TerraformVersion, p.version, requestTimeout)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Create DoiT API Client",
			"An unexpected error occurred when creating the DoiT API client. "+
				"If the error is not clear, please contact the provider developers.\n\n"+
				"DoiT Client Error: "+err.Error(),
		)
		return
	}

	// Make the DoiT clients available during DataSource and Resource
	// type Configure methods (see provider_data.go).
	resp.DataSourceData = clients
	resp.ResourceData = clients

	tflog.Info(ctx, "Configured DoiT client", map[string]any{"success": true})
}

// DataSources defines the data sources implemented in the provider.
func (p *doitProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewAllocationDataSource,
		NewBudgetDataSource,
		NewReportDataSource,
		NewAnnotationDataSource,
		NewLabelDataSource,
		NewLabelAssignmentsDataSource,
		NewAlertDataSource,
		NewAnomalyDataSource,
		NewAnomalyExplanationDataSource,
		NewInvoiceDataSource,
		NewInvoicePdfDataSource,
		NewBillingExplainerDataSource,
		NewCloudIncidentDataSource,
		NewCommitmentDataSource,
		NewAssetDataSource,
		NewDimensionDataSource,
		NewDimensionsDataSource,
		NewFolderDataSource,
		NewRoleDataSource,
		NewRolesDataSource,
		NewCurrentUserDataSource,
		NewCustomerDataSource,
		NewAccountTeamDataSource,
		NewUsersDataSource,
		NewReportResultDataSource,
		NewReportQueryDataSource,
		NewSupportRequestDataSource,
		NewDatahubDatasetDataSource,
		NewAvaDataSource,
		NewCustomThemeDataSource,
		NewActiveThemeDataSource,
		NewCloudconnectAwsAccountDataSource,
		NewCloudconnectSupportedFeaturesDataSource,
		NewCloudconnectV2AwsAccountDataSource,
		NewCloudconnectV2AwsAccountsDataSource,
		NewCloudconnectV2AwsRequirementsDataSource,
		NewCloudconnectV2AzureManagementGroupDataSource,
		NewCloudconnectV2AzureManagementGroupsDataSource,
		NewCloudconnectV2AzureRequirementsDataSource,
		NewBillingV2AwsRequirementsDataSource,
		NewBillingV2AwsAccountDataSource,
		NewBillingV2AwsAccountsDataSource,
		NewBillingV2AzureRequirementsDataSource,
		NewBillingV2AzureSubscriptionDataSource,
		NewBillingV2AzureSubscriptionsDataSource,
		NewCloudconnectV2GcpRequirementsDataSource,
		NewCloudconnectV2GcpConnectionDataSource,
		NewCloudconnectV2GcpConnectionsDataSource,
		NewBillingV2GcpRequirementsDataSource,
		NewBillingV2GcpAccountDataSource,
		NewPs4cAwsOrganizationDataSource,
		NewPs4cGcpBillingAccountDataSource,
		NewPs4cGcpRecommendationDataSource,
		NewPs4cCommitmentPolicyDataSource,
		// List data sources
		NewBudgetsDataSource,
		NewAllocationsDataSource,
		NewLabelsDataSource,
		NewAnnotationsDataSource,
		NewReportsDataSource,
		NewInvoicesDataSource,
		NewAnomaliesDataSource,
		NewAlertsDataSource,
		NewAlertSlackChannelsDataSource,
		NewCloudIncidentsDataSource,
		NewCommitmentsDataSource,
		NewAssetsDataSource,
		NewSupportRequestsDataSource,
		NewSupportRequestCommentsDataSource,
		NewPlatformsDataSource,
		NewProductsDataSource,
		NewOrganizationsDataSource,
		NewDatahubDatasetsDataSource,
		NewFoldersDataSource,
		NewCustomThemesDataSource,
		NewCloudDiagramsDataSource,
		NewCloudDiagramsSnapshotsDataSource,
		NewCloudDiagramsSnapshotDataSource,
		NewCloudDiagramsSearchDataSource,
		NewCloudDiagramsSchemesDataSource,
		NewCloudDiagramsStatsDataSource,
		NewCloudDiagramsActivityGroupsDataSource,
		NewCloudDiagramsStatussheetDataSource,
		NewCloudDiagramsExportDataSource,
		NewCloudDiagramsNodeActivitiesDataSource,
		NewCloudDiagramsRelationshipsDataSource,
		NewCloudDiagramsCostSnapshotDataSource,
		NewSharingDataSource,
		NewPs4cAwsOrganizationsDataSource,
		NewPs4cGcpBillingAccountsDataSource,
		NewPs4cGcpSettingsDataSource,
		NewPs4cGcpResourceCudsDataSource,
		NewPs4cGcpPlannedPurchasesDataSource,
		NewPs4cGcpSpendCudsDataSource,
		NewPs4cGcpRecommendationsDataSource,
		NewPs4cCommitmentPoliciesDataSource,
		NewServiceQuotasDataSource,
		NewBudgetSuggestionsDataSource,
		NewRbacCountriesDataSource,
		NewWidgetDataSource,
		NewWidgetsDataSource,
		NewServiceAccountDataSource,
		NewServiceAccountsDataSource,
		NewServiceAccountTokenDataSource,
		NewServiceAccountTokensDataSource,
		NewUserNotificationDataSource,
		NewUserNotificationsDataSource,
		NewCustomerNotificationDataSource,
		NewCustomerNotificationsDataSource,
		NewCustomerSubscriptionDataSource,
		NewCustomerSubscriptionsDataSource,
		NewCustomMetricDataSource,
		NewCustomMetricsDataSource,
		NewExtendedMetricsDataSource,
		NewComposerRecipesDataSource,
		NewComposerRecipeResultsDataSource,
	}
}

// Resources defines the resources implemented in the provider.
func (p *doitProvider) Resources(ctx context.Context) []func() resource.Resource {
	tflog.Debug(ctx, "provider Resources")
	return []func() resource.Resource{
		NewAlertResource,
		NewReportResource,
		NewBudgetResource,
		NewAllocationResource,
		NewAnnotationResource,
		NewAssetResource,
		NewLabelResource,
		NewFolderResource,
		NewDatahubDatasetResource,
		NewLabelAssignmentsResource,
		NewSharingResource,
		NewUserResource,
		NewCloudconnectAwsAccountResource,
		NewCloudconnectV2AwsAccountResource,
		NewCloudconnectV2AzureManagementGroupResource,
		NewBillingV2AwsAccountResource,
		NewBillingV2AzureSubscriptionResource,
		NewCloudconnectV2GcpConnectionResource,
		NewBillingV2GcpAccountResource,
		NewCustomThemeResource,
		NewActiveThemeResource,
		NewSupportRequestTagsResource,
		NewCustomerResource,
		NewServiceAccountResource,
		NewServiceAccountTokenResource,
		NewUserNotificationResource,
		NewCustomerNotificationResource,
		NewCustomerSubscriptionResource,
		NewRoleResource,
		NewCustomMetricResource,
	}
}
