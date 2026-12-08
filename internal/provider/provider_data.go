package provider

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// resourceClients returns the API clients from a resource's provider data.
//
// It returns nil without diagnostics while the provider is not configured yet
// (data is nil, as during validation), and nil with an error when data is not
// the *apiClients that the provider's Configure sets. A resource's Configure
// appends the diagnostics and stops when the result is nil:
//
//	clients, diags := resourceClients(req.ProviderData)
//	resp.Diagnostics.Append(diags...)
//	if clients == nil {
//		return
//	}
//	r.client = clients.v1 // or clients.v2 for a v2 endpoint
//
// Data sources use dataSourceClients; the configuretype linter checks that
// each file calls the helper of its kind.
func resourceClients(data any) (*apiClients, diag.Diagnostics) {
	return clientsFromProviderData(data, "Unexpected Resource Configure Type")
}

// dataSourceClients returns the API clients from a data source's provider
// data. See resourceClients.
func dataSourceClients(data any) (*apiClients, diag.Diagnostics) {
	return clientsFromProviderData(data, "Unexpected Data Source Configure Type")
}

func clientsFromProviderData(data any, summary string) (*apiClients, diag.Diagnostics) {
	var diags diag.Diagnostics
	if data == nil {
		return nil, diags
	}
	clients, ok := data.(*apiClients)
	if !ok || clients == nil {
		got := fmt.Sprintf("%T", data)
		if ok {
			got = "nil " + got
		}
		diags.AddError(summary,
			fmt.Sprintf("Expected *provider.apiClients, got: %s. Please report this issue to the provider developers.", got))
		return nil, diags
	}
	return clients, diags
}
