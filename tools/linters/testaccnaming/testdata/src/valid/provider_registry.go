package valid // want package:"registered_entities\\(resources=4,datasources=5\\)"

type resource interface{}
type datasource interface{}

func NewAlertResource() resource                              { return nil }
func NewBudgetResource() resource                             { return nil }
func NewBillingV2AwsAccountResource() resource                { return nil }
func NewCloudconnectV2AzureManagementGroupResource() resource { return nil }

func NewAlertDataSource() datasource                              { return nil }
func NewAlertsDataSource() datasource                             { return nil }
func NewBudgetDataSource() datasource                             { return nil }
func NewBillingV2AwsAccountDataSource() datasource                { return nil }
func NewCloudconnectV2AzureManagementGroupDataSource() datasource { return nil }

type provider struct{}

func (*provider) Resources() []func() resource {
	return []func() resource{
		NewAlertResource,
		NewBudgetResource,
		NewBillingV2AwsAccountResource,
		NewCloudconnectV2AzureManagementGroupResource,
	}
}

func (*provider) DataSources() []func() datasource {
	return []func() datasource{
		NewAlertDataSource,
		NewAlertsDataSource,
		NewBudgetDataSource,
		NewBillingV2AwsAccountDataSource,
		NewCloudconnectV2AzureManagementGroupDataSource,
	}
}
