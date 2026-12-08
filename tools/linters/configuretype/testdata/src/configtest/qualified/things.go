// A file whose name says neither resource nor data source: the kind comes from
// the request parameter's package.
package qualified

import (
	"context"

	"datasource"
	"resource"
)

func resourceClients(data any) any   { return data }
func dataSourceClients(data any) any { return data }

type goodResource struct{ client any }

func (r *goodResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	r.client = resourceClients(req.ProviderData) // Correct for a resource ✓
}

type badResource struct{ client any }

func (r *badResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	r.client = dataSourceClients(req.ProviderData) // want "resource Configure method calls dataSourceClients"
}

type goodDataSource struct{ client any }

func (d *goodDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	d.client = dataSourceClients(req.ProviderData) // Correct for a data source ✓
}

type badDataSource struct{ client any }

func (d *badDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	d.client = resourceClients(req.ProviderData) // want "data source Configure method calls resourceClients"
}
