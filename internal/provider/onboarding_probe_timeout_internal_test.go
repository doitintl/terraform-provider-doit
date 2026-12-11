package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
)

// TestOnboardingListProbesGiveUpAtReadTimeout: the probes that size the
// tenant for the pagination acceptance tests are called with the test's
// context, which has no deadline, and the retry client has no elapsed-time
// limit of its own. Against an API that keeps answering 503, each probe must
// give up after DefaultReadTimeout instead of retrying until the test binary
// times out. The outer deadline is only a tripwire.
func TestOnboardingListProbesGiveUpAtReadTimeout(t *testing.T) {
	for name, probe := range map[string]func(context.Context, *modelsv2.ClientWithResponses) (int, bool, error){
		"billing_v2_aws_accounts":                 probeBillingV2AwsAccounts,
		"cloudconnect_v2_aws_accounts":            probeCloudconnectV2AwsAccounts,
		"cloudconnect_v2_azure_management_groups": probeCloudconnectV2AzureManagementGroups,
		"cloudconnect_v2_gcp_connections":         probeCloudconnectV2GcpConnections,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var requests atomic.Int32
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					requests.Add(1)
					writeCCV2Response(w, http.StatusServiceUnavailable, "application/problem+json",
						`{"title": "Unavailable", "status": 503, "code": "unavailable"}`)
				}))
				httpClient := server.Client() // starts the server and sets server.URL
				clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
				if err != nil {
					t.Fatal(err)
				}

				ctx, cancel := context.WithTimeout(t.Context(), 2*DefaultReadTimeout)
				defer cancel()
				start := time.Now()
				_, _, err = probe(ctx, clients.v2)
				elapsed := time.Since(start)

				if err == nil {
					t.Fatal("probe succeeded against an API that only answers 503")
				}
				if elapsed != DefaultReadTimeout {
					t.Errorf("probe gave up after %v, want %v", elapsed, DefaultReadTimeout)
				}
				if requests.Load() < 2 {
					t.Errorf("made %d requests, want the 503 retried", requests.Load())
				}
			})
		})
	}
}
