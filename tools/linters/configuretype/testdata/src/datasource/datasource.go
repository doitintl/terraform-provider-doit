// Package datasource stands in for terraform-plugin-framework/datasource.
package datasource

type ConfigureRequest struct{ ProviderData any }
type ConfigureResponse struct{}
