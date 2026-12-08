// Data source file that gets its clients through the provider data helpers.
package helper_data_source

import "context"

type configureRequest struct{ ProviderData interface{} }
type configureResponse struct{}

func resourceClients(data any) any   { return data }
func dataSourceClients(data any) any { return data }

type goodDataSource struct{ client any }

func (d *goodDataSource) Configure(_ context.Context, req configureRequest, _ *configureResponse) {
	d.client = dataSourceClients(req.ProviderData) // Correct for a data source ✓
}

type badDataSource struct{ client any }

func (d *badDataSource) Configure(_ context.Context, req configureRequest, _ *configureResponse) {
	d.client = resourceClients(req.ProviderData) // want "data source Configure method calls resourceClients"
}
