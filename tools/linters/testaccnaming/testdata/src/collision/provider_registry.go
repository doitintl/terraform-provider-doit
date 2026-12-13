package collision // want package:"registered_entities\\(resources=1,datasources=1\\)"

type resource interface{}
type datasource interface{}

func NewAlertResource() resource         { return nil }
func NewFooDataSourceResource() resource { return nil }
func NewBad_NameResource() resource      { return nil }
func NewFooDataSource() datasource       { return nil }
func wrapper() func() resource           { return NewAlertResource }

type provider struct{}

func (*provider) DataSources() []func() datasource {
	return []func() datasource{
		NewFooDataSource,
	}
}

func (*provider) Resources() []func() resource {
	return []func() resource{
		NewAlertResource,
		NewFooDataSourceResource, // want `resource test prefix "TestAccFooDataSource" collides with a registered data source prefix`
		NewBad_NameResource,      // want `must be named New<Entity>Resource without underscores or Onboarding prefix`
		wrapper(),                // want `provider Resources registry entry must be a constructor identifier`
	}
}
