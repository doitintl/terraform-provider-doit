package provider_test

import (
	"context"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
)

// Shared environment-backed fixture getters and helpers for acceptance tests.

func budgetStartPeriod() string {
	return `
locals {
  start_period = provider::time::rfc3339_parse("2025-10-01T00:00:00Z").unix * 1000
}

output "start_period" {
	value = local.start_period
}
`
}

func testUser() string {
	return os.Getenv("TEST_USER")
}

func testUser2() string {
	return os.Getenv("TEST_USER_2")
}

func testAttribution() string {
	return os.Getenv("TEST_ATTRIBUTION")
}

func testSlackChannel() string {
	return os.Getenv("TEST_SLACK_CHAN")
}

func testSlackWorkspace() string {
	return os.Getenv("TEST_SLACK_WORKSPACE")
}

func testSlackWorkspaceChannel() string {
	return os.Getenv("TEST_SLACK_WORKSPACE_CHAN")
}

func testCustomerID() string {
	return os.Getenv("TEST_CUSTOMER_ID")
}

func testProject() string {
	return os.Getenv("TEST_PROJECT")
}

func testAccInviteEmail(t *testing.T) string {
	t.Helper()
	v := os.Getenv("TEST_INVITE_EMAIL")
	if v == "" {
		t.Skip("TEST_INVITE_EMAIL must be set for this test")
	}
	return v
}

// deleteTestUser is a helper that removes a user by email via the API.
// Used by test cleanup to ensure idempotent test runs.
func deleteTestUser(t *testing.T, email string) {
	t.Helper()
	client := getAPIClient(t)

	// Cancellation is detached deliberately. Most callers invoke this from
	// t.Cleanup, and t.Context() is cancelled just before cleanups run — so a
	// plain t.Context() here would fail every cleanup call. It would do so
	// silently, too: every failure below only logs a warning, so the result
	// would be test users accumulating in the tenant with nothing going red.
	// This is also called directly from test bodies, so one context has to
	// serve both paths.
	ctx := context.WithoutCancel(t.Context())

	params := &models.ListUsersParams{Email: new(openapi_types.Email(email))}

	listResp, err := client.ListUsersWithResponse(ctx, params)
	if err != nil {
		t.Logf("Warning: could not list users for cleanup: %v", err)
		return
	}
	if listResp.StatusCode() != 200 || listResp.JSON200 == nil {
		t.Logf("Warning: ListUsers returned %d during cleanup", listResp.StatusCode())
		return
	}
	if listResp.JSON200.Users == nil || len(*listResp.JSON200.Users) == 0 {
		return // user doesn't exist, nothing to clean up
	}

	users := *listResp.JSON200.Users
	if users[0].Id == nil {
		t.Logf("Warning: user found but has no internal ID during cleanup")
		return
	}

	deleteResp, err := client.DeleteUserWithResponse(ctx, *users[0].Id)
	if err != nil {
		t.Logf("Warning: could not delete user during cleanup: %v", err)
		return
	}
	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		t.Logf("Warning: delete user returned %d during cleanup", deleteResp.StatusCode())
	}
}

var testAccEmptyList = knownvalue.ListExact([]knownvalue.Check{})
