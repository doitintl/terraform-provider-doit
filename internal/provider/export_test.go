package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/oapi-codegen/nullable"
)

// This file exports helpers to the acceptance tests (package provider_test).
// It is compiled only into the test binary.

// CloudconnectV2AwsAccountIDForTest returns the id of the Cloud Connect v2
// connection of accountID. The id embeds the IAM role id, so a test that
// imports a connection created another way (the v1 resource) has to look it up.
func CloudconnectV2AwsAccountIDForTest(ctx context.Context, host, apiToken, customerContext, accountID string) (string, error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return "", err
	}
	listResp, err := clients.v2.ListAwsCloudConnectAccountsWithResponse(ctx,
		&modelsv2.ListAwsCloudConnectAccountsParams{Filter: new("accountId:" + accountID)})
	if err != nil {
		return "", err
	}
	if listResp.JSON200 == nil {
		return "", fmt.Errorf("listing AWS connections: status %d, body: %s", listResp.StatusCode(), string(listResp.Body))
	}
	for _, item := range listResp.JSON200.Items {
		if item.AccountId == accountID && item.Id != nil {
			return *item.Id, nil
		}
	}
	return "", fmt.Errorf("no Cloud Connect v2 connection for AWS account %s", accountID)
}

// CloudconnectV2AwsAccountEtagForTest returns the current ETag of the Cloud
// Connect v2 connection id.
func CloudconnectV2AwsAccountEtagForTest(ctx context.Context, host, apiToken, customerContext, id string) (string, error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return "", err
	}
	getResp, err := clients.v2.GetAwsCloudConnectAccountWithResponse(ctx, id, &modelsv2.GetAwsCloudConnectAccountParams{})
	if err != nil {
		return "", err
	}
	if getResp.JSON200 == nil || getResp.JSON200.Etag == nil {
		return "", fmt.Errorf("reading AWS connection %s: status %d, body: %s", id, getResp.StatusCode(), string(getResp.Body))
	}
	return *getResp.JSON200.Etag, nil
}

// DisconnectCloudconnectV2GcpConnectionForTest removes DoiT's record of the
// Google Cloud connection id and leaves Google Cloud as it is. A connection
// that does not exist is not an error.
func DisconnectCloudconnectV2GcpConnectionForTest(ctx context.Context, host, apiToken, customerContext, id string) error {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return err
	}
	getResp, err := clients.v2.GetGcpCloudConnectConnectionWithResponse(ctx, id, &modelsv2.GetGcpCloudConnectConnectionParams{})
	if err != nil {
		return err
	}
	if getResp.StatusCode() == 404 {
		return nil
	}
	if getResp.JSON200 == nil || getResp.JSON200.Etag == nil {
		return fmt.Errorf("reading GCP connection %s: status %d, body: %s", id, getResp.StatusCode(), string(getResp.Body))
	}
	r := &cloudconnectV2GcpConnectionResource{client: clients.v2}
	deleteResp, err := r.disconnect(ctx, id, *getResp.JSON200.Etag)
	if err != nil {
		return err
	}
	if deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		return fmt.Errorf("disconnecting GCP connection %s: status %d, body: %s", id, deleteResp.StatusCode(), string(deleteResp.Body))
	}
	return nil
}

// BillingV2GcpAccountStatusForTest returns the status of the connection of the
// Google Cloud billing account id, or "" when it is not connected.
func BillingV2GcpAccountStatusForTest(ctx context.Context, host, apiToken, customerContext, id string) (string, error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return "", err
	}
	getResp, err := clients.v2.GetGcpBillingAccountWithResponse(ctx, id, &modelsv2.GetGcpBillingAccountParams{})
	if err != nil {
		return "", err
	}
	if getResp.StatusCode() == 404 {
		return "", nil
	}
	if getResp.JSON200 == nil || getResp.JSON200.Status == nil {
		return "", fmt.Errorf("reading GCP billing account %s: status %d, body: %s", id, getResp.StatusCode(), string(getResp.Body))
	}
	return string(*getResp.JSON200.Status), nil
}

// DisconnectBillingV2GcpAccountForTest disconnects the Google Cloud billing
// account id. A billing account that is not connected is not an error.
func DisconnectBillingV2GcpAccountForTest(ctx context.Context, host, apiToken, customerContext, id string) error {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return err
	}
	deleteResp, err := clients.v2.DeleteGcpBillingAccountWithResponse(ctx, id,
		&modelsv2.DeleteGcpBillingAccountParams{IdempotencyKey: newIdempotencyKey()})
	if err != nil {
		return err
	}
	if deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		return fmt.Errorf("disconnecting GCP billing account %s: status %d, body: %s", id, deleteResp.StatusCode(), string(deleteResp.Body))
	}
	return nil
}

// CloudconnectV2AwsAccountsProbeForTest reads two AWS connections and returns
// the API's row count, and whether the API supplied it. When the API omits
// it, the items read stand in for it: two is enough for the pagination
// tests, which only need to know that there are at least two.
func CloudconnectV2AwsAccountsProbeForTest(ctx context.Context, host, apiToken, customerContext string) (count int, apiTotal bool, err error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return 0, false, err
	}
	return probeCloudconnectV2AwsAccounts(ctx, clients.v2)
}

func probeCloudconnectV2AwsAccounts(ctx context.Context, client *modelsv2.ClientWithResponses) (count int, apiTotal bool, err error) {
	// The retry client has no elapsed-time limit of its own, and the callers
	// pass the test's context, which has no deadline: bound the read.
	ctx, cancel := context.WithTimeout(ctx, DefaultReadTimeout)
	defer cancel()
	listResp, err := client.ListAwsCloudConnectAccountsWithResponse(ctx, &modelsv2.ListAwsCloudConnectAccountsParams{MaxResults: new(2)})
	if err != nil {
		return 0, false, err
	}
	if listResp.JSON200 == nil {
		return 0, false, fmt.Errorf("listing AWS connections: status %d, body: %s", listResp.StatusCode(), string(listResp.Body))
	}
	count, apiTotal = listProbeCount(listResp.JSON200.RowCount, len(listResp.JSON200.Items))
	return count, apiTotal, nil
}

// BillingV2AwsAccountExistsForTest reports whether the AWS billing account
// accountID is onboarding or active for the tenant of apiToken.
func BillingV2AwsAccountExistsForTest(ctx context.Context, host, apiToken, customerContext, accountID string) (bool, error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return false, err
	}
	getResp, err := clients.v2.GetAwsBillingAccountWithResponse(ctx, accountID, &modelsv2.GetAwsBillingAccountParams{})
	if err != nil {
		return false, err
	}
	switch getResp.StatusCode() {
	case 200:
		return true, nil
	case 404:
		return false, nil
	}
	return false, fmt.Errorf("reading AWS billing account %s: status %d, body: %s", accountID, getResp.StatusCode(), string(getResp.Body))
}

// DeleteBillingV2AwsAccountForTest deletes the billing onboarding of the AWS
// account accountID on the tenant of apiToken, as destroying the resource
// does. An account that is not onboarded is not an error.
func DeleteBillingV2AwsAccountForTest(ctx context.Context, host, apiToken, customerContext, accountID string) error {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return err
	}
	r := &billingV2AwsAccountResource{client: clients.v2}
	if diags := r.deleteAccount(ctx, accountID); diags.HasError() {
		var msgs []string
		for _, d := range diags.Errors() {
			msgs = append(msgs, d.Summary()+": "+d.Detail())
		}
		return errors.New(strings.Join(msgs, "; "))
	}
	return nil
}

// BillingV2AzureSubscriptionExistsForTest reports whether the Azure
// subscription subscriptionID has a billing connection for the tenant of
// apiToken.
func BillingV2AzureSubscriptionExistsForTest(ctx context.Context, host, apiToken, customerContext, subscriptionID string) (bool, error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return false, err
	}
	getResp, err := clients.v2.GetAzureBillingSubscriptionWithResponse(ctx, subscriptionID, &modelsv2.GetAzureBillingSubscriptionParams{})
	if err != nil {
		return false, err
	}
	switch getResp.StatusCode() {
	case 200:
		return true, nil
	case 404:
		return false, nil
	}
	return false, fmt.Errorf("reading the Azure billing connection of subscription %s: status %d, body: %s",
		subscriptionID, getResp.StatusCode(), string(getResp.Body))
}

// CloudconnectV2AzureManagementGroupsProbeForTest reads two Azure connections
// and returns the API's row count, and whether the API supplied it. When the
// API omits it, the items read stand in for it: two is enough for the
// pagination tests, which only need to know that there are at least two.
func CloudconnectV2AzureManagementGroupsProbeForTest(ctx context.Context, host, apiToken, customerContext string) (count int, apiTotal bool, err error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return 0, false, err
	}
	return probeCloudconnectV2AzureManagementGroups(ctx, clients.v2)
}

func probeCloudconnectV2AzureManagementGroups(ctx context.Context, client *modelsv2.ClientWithResponses) (count int, apiTotal bool, err error) {
	// The retry client has no elapsed-time limit of its own, and the callers
	// pass the test's context, which has no deadline: bound the read.
	ctx, cancel := context.WithTimeout(ctx, DefaultReadTimeout)
	defer cancel()
	listResp, err := client.ListAzureCloudConnectManagementGroupsWithResponse(ctx, &modelsv2.ListAzureCloudConnectManagementGroupsParams{MaxResults: new(2)})
	if err != nil {
		return 0, false, err
	}
	if listResp.JSON200 == nil {
		return 0, false, fmt.Errorf("listing Azure connections: status %d, body: %s", listResp.StatusCode(), string(listResp.Body))
	}
	count, apiTotal = listProbeCount(listResp.JSON200.RowCount, len(listResp.JSON200.Items))
	return count, apiTotal, nil
}

// CloudconnectV2GcpConnectionsProbeForTest reads two Google Cloud connections
// and returns the API's row count, and whether the API supplied it. When the
// API omits it, the items read stand in for it: two is enough for the
// pagination tests, which only need to know that there are at least two.
func CloudconnectV2GcpConnectionsProbeForTest(ctx context.Context, host, apiToken, customerContext string) (count int, apiTotal bool, err error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return 0, false, err
	}
	return probeCloudconnectV2GcpConnections(ctx, clients.v2)
}

func probeCloudconnectV2GcpConnections(ctx context.Context, client *modelsv2.ClientWithResponses) (count int, apiTotal bool, err error) {
	// The retry client has no elapsed-time limit of its own, and the callers
	// pass the test's context, which has no deadline: bound the read.
	ctx, cancel := context.WithTimeout(ctx, DefaultReadTimeout)
	defer cancel()
	listResp, err := client.ListGcpCloudConnectConnectionsWithResponse(ctx, &modelsv2.ListGcpCloudConnectConnectionsParams{MaxResults: new(2)})
	if err != nil {
		return 0, false, err
	}
	if listResp.JSON200 == nil {
		return 0, false, fmt.Errorf("listing Google Cloud connections: status %d, body: %s", listResp.StatusCode(), string(listResp.Body))
	}
	count, apiTotal = listProbeCount(listResp.JSON200.RowCount, len(listResp.JSON200.Items))
	return count, apiTotal, nil
}

// BillingV2AwsAccountsProbeForTest reads two AWS billing accounts and returns
// the API's row count, and whether the API supplied it. When the API omits
// it, the accounts read stand in for it: two is enough for the pagination
// test, which only needs to know that there are at least two.
func BillingV2AwsAccountsProbeForTest(ctx context.Context, host, apiToken, customerContext string) (count int, apiTotal bool, err error) {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return 0, false, err
	}
	return probeBillingV2AwsAccounts(ctx, clients.v2)
}

func probeBillingV2AwsAccounts(ctx context.Context, client *modelsv2.ClientWithResponses) (count int, apiTotal bool, err error) {
	// The retry client has no elapsed-time limit of its own, and the callers
	// pass the test's context, which has no deadline: bound the read.
	ctx, cancel := context.WithTimeout(ctx, DefaultReadTimeout)
	defer cancel()
	listResp, err := client.ListAwsBillingAccountsWithResponse(ctx, &modelsv2.ListAwsBillingAccountsParams{MaxResults: new(2)})
	if err != nil {
		return 0, false, err
	}
	if listResp.JSON200 == nil {
		return 0, false, fmt.Errorf("listing AWS billing accounts: status %d, body: %s", listResp.StatusCode(), string(listResp.Body))
	}
	count, apiTotal = listProbeCount(listResp.JSON200.RowCount, len(listResp.JSON200.Items))
	return count, apiTotal, nil
}

// listProbeCount returns the count of a list probe: the API's row count when it
// sent one (apiTotal), otherwise the number of items read.
func listProbeCount(rowCount nullable.Nullable[int64], items int) (count int, apiTotal bool) {
	if c := nullableToPointer(rowCount); c != nil {
		return int(*c), true
	}
	return items, false
}

// DeleteDatahubWarehouseIntegrationForTest simulates deletion outside Terraform.
func DeleteDatahubWarehouseIntegrationForTest(ctx context.Context, host, apiToken, customerContext, id, etag string) error {
	clients, err := newAPIClients(host, apiToken, customerContext, "test", "dev", DefaultRequestTimeout)
	if err != nil {
		return err
	}
	resp, err := clients.v2.DeleteDatahubWarehouseIntegrationWithResponse(ctx, id, &modelsv2.DeleteDatahubWarehouseIntegrationParams{
		IfMatch: etag, IdempotencyKey: newIdempotencyKey(),
	})
	if err != nil {
		return err
	}
	if resp.StatusCode() != 204 {
		return fmt.Errorf("deleting DataHub warehouse integration: status %d, body: %s", resp.StatusCode(), resp.Body)
	}
	return nil
}
