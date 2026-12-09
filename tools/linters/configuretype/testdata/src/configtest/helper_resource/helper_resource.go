// Resource file that gets its clients through the provider data helpers.
package helper_resource

import "context"

type configureRequest struct{ ProviderData interface{} }
type configureResponse struct{}

func resourceClients(data any) any   { return data }
func dataSourceClients(data any) any { return data }

type goodResource struct{ client any }

func (r *goodResource) Configure(_ context.Context, req configureRequest, _ *configureResponse) {
	r.client = resourceClients(req.ProviderData) // Correct for a resource ✓
}

type badResource struct{ client any }

func (r *badResource) Configure(_ context.Context, req configureRequest, _ *configureResponse) {
	r.client = dataSourceClients(req.ProviderData) // want "resource Configure method calls dataSourceClients"
}
