package violations // want package:"registered_entities\\(resources=4,datasources=4\\)"

type resource interface{}
type datasource interface{}

func NewAlertResource() resource  { return nil }
func NewAssetResource() resource  { return nil }
func NewBudgetResource() resource { return nil }
func NewReportResource() resource { return nil }

func NewAlertDataSource() datasource        { return nil }
func NewAlertsDataSource() datasource       { return nil }
func NewReportQueryDataSource() datasource  { return nil }
func NewReportResultDataSource() datasource { return nil }

type provider struct{}

func (*provider) Resources() []func() resource {
	return []func() resource{
		NewAlertResource,
		NewAssetResource,
		NewBudgetResource,
		NewReportResource,
	}
}

func (*provider) DataSources() []func() datasource {
	return []func() datasource{
		NewAlertDataSource,
		NewAlertsDataSource,
		NewReportQueryDataSource,
		NewReportResultDataSource,
	}
}
