package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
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
