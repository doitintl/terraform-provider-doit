package provider_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// Shared acceptance test helpers for tests that manage a resource through a
// second provider configured with a service account token.

// testAccServiceAccountProviderFactories serves the provider under test twice:
// as "doit", with the test credentials, and as "doitsa", for the service
// account token. terraform-plugin-testing starts one provider server per
// factory name and connects every configuration of that name to it, so an
// aliased "doit" configuration would share a server with the default one, and
// the last ConfigureProvider call would set the client of every resource. A
// separate name gets its own server, like google-beta next to google.
var testAccServiceAccountProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"doit":   providerserver.NewProtocol6WithError(provider.New("dev")()),
	"doitsa": providerserver.NewProtocol6WithError(provider.New("dev")()),
}

// testAccServiceAccountIdentityCheck asserts that the "doitsa" provider calls
// the API as the service account: its current user has no email, while the
// test credentials belong to a user.
func testAccServiceAccountIdentityCheck() statecheck.StateCheck {
	return statecheck.ExpectKnownValue("data.doit_current_user.sa", tfjsonpath.New("email"), knownvalue.StringExact(""))
}

// cleanupLeftovers registers a cleanup that runs fn with the main API client,
// to delete what a failed step left behind. fn gets a context that is not
// canceled, because t.Context() is canceled before cleanup functions run.
func cleanupLeftovers(t *testing.T, fn func(ctx context.Context, client *models.ClientWithResponses)) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 2*time.Minute)
		defer cancel()
		fn(ctx, getAPIClient(t))
	})
}

// deleteLeftoverServiceAccount deletes a service account a failed test left
// behind, which also revokes its tokens. The delete needs the current ETag.
func deleteLeftoverServiceAccount(ctx context.Context, t *testing.T, client *models.ClientWithResponses, id string) {
	t.Helper()
	got, err := client.GetServiceAccountWithResponse(ctx, id)
	if err != nil {
		t.Logf("checking for leftover service account %s: %v", id, err)
		return
	}
	if got.StatusCode() != http.StatusOK || got.JSON200 == nil {
		return // destroyed, or not readable: nothing to delete
	}
	params := &models.DeleteServiceAccountParams{IdempotencyKey: uuid.NewV4().String()}
	if got.JSON200.Etag.IsSpecified() && !got.JSON200.Etag.IsNull() {
		params.IfMatch = got.JSON200.Etag.MustGet()
	}
	deleted, err := client.DeleteServiceAccountWithResponse(ctx, id, params)
	switch {
	case err != nil:
		t.Logf("deleting leftover service account %s: %v", id, err)
	case deleted.StatusCode() != http.StatusNoContent && deleted.StatusCode() != http.StatusOK:
		t.Logf("deleting leftover service account %s: status %d: %s", id, deleted.StatusCode(), deleted.Body)
	default:
		t.Logf("deleted leftover service account %s", id)
	}
}

// testAccServiceAccountProviderConfig renders a service account with the
// given permissions (an HCL list) and a token for it, both managed by the
// default provider. With viaServiceAccount, it also renders the "doitsa"
// provider configured with the token (see
// testAccServiceAccountProviderFactories) and data.doit_current_user.sa read
// through it (see testAccServiceAccountIdentityCheck); providerArg is the
// argument that puts a resource on that provider.
//
// The "doitsa" provider block may only appear once the token is in state:
// the provider rejects an unknown api_token, so the first step of a test
// creates the token with viaServiceAccount = false.
func testAccServiceAccountProviderConfig(name, permissions string, viaServiceAccount bool) (hcl, providerArg string) {
	providerBlock := ""
	if viaServiceAccount {
		providerBlock = `
provider "doitsa" {
  api_token = doit_service_account_token.this.access_token
}

data "doit_current_user" "sa" {
  provider = doitsa
}
`
		providerArg = "provider = doitsa"
	}
	hcl = fmt.Sprintf(`
%[1]s
resource "doit_service_account" "this" {
  name        = %[2]q
  permissions = %[3]s
}

resource "doit_service_account_token" "this" {
  service_account_id = doit_service_account.this.id
  name               = %[2]q
}
`, providerBlock, name, permissions)
	return hcl, providerArg
}
