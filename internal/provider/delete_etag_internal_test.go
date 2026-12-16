package provider

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func TestDeleteWithETagRetry(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		initial   string
		fetch     []string // empty means gone, "error" means GET failed
		status    []int    // zero means the DELETE call failed
		wantCalls string
		wantError string
	}{
		{"stored", "old", nil, []int{200}, "DELETE:old", ""},
		{"missing", "", []string{"fresh"}, []int{204}, "GET DELETE:fresh", ""},
		{"already gone", "", []string{""}, nil, "GET", ""},
		{"gone on delete", "old", nil, []int{404}, "DELETE:old", ""},
		{"stale", "old", []string{"new"}, []int{412, 204}, "DELETE:old GET DELETE:new", ""},
		{"gone on refresh", "old", []string{""}, []int{412}, "DELETE:old GET", ""},
		{"gone on retry", "old", []string{"new"}, []int{412, 404}, "DELETE:old GET DELETE:new", ""},
		{"stale twice", "", []string{"one", "two"}, []int{412, 412}, "GET DELETE:one GET DELETE:two", "status: 412, body: refused"},
		{"unexpected status", "old", nil, []int{425}, "DELETE:old", "status: 425, body: refused"},
		{"initial GET error", "", []string{"error"}, nil, "GET", "lookup failed"},
		{"refresh error", "old", []string{"error"}, []int{412}, "DELETE:old GET", "lookup failed"},
		{"delete error", "old", nil, []int{0}, "DELETE:old", "delete failed"},
		{"retry error", "old", []string{"new"}, []int{412, 0}, "DELETE:old GET DELETE:new", "delete failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			gets, deletes := 0, 0
			ctx := t.Context()
			d := deleteWithETagRetry(ctx, "id", tt.initial, etagDelete{
				summary: "Error Deleting Connection",
				detail:  "Could not delete connection",
				currentEtag: func(got context.Context, id string) (string, bool, diag.Diagnostics) {
					calls = append(calls, "GET")
					if got != ctx || id != "id" || gets >= len(tt.fetch) {
						t.Fatalf("unexpected GET for %q: %v", id, calls)
					}
					tag := tt.fetch[gets]
					gets++
					if tag == "error" {
						return "", false, diag.Diagnostics{diag.NewErrorDiagnostic("Lookup", "lookup failed")}
					}
					return tag, tag != "", nil
				},
				deleteWith: func(tag string) (etagDeleteResponse, error) {
					calls = append(calls, "DELETE:"+tag)
					if deletes >= len(tt.status) {
						t.Fatalf("unexpected DELETE: %v", calls)
					}
					status := tt.status[deletes]
					deletes++
					if status == 0 {
						return etagDeleteResponse{}, errors.New("delete failed")
					}
					return etagDeleteResponse{status: status, body: []byte("refused")}, nil
				},
			})
			if got := strings.Join(calls, " "); got != tt.wantCalls {
				t.Errorf("calls = %q, want %q", got, tt.wantCalls)
			}
			if tt.wantError == "" {
				requireNoDiags(t, "delete", d)
			} else if d.ErrorsCount() != 1 || !strings.Contains(d.Errors()[0].Detail(), tt.wantError) {
				t.Errorf("diagnostics = %v, want error containing %q", d, tt.wantError)
			}
		})
	}
}

func TestDeleteWithETagRetryCanceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d := deleteWithETagRetry(ctx, "id", "old", etagDelete{
		summary: "Error Deleting Connection",
		detail:  "Could not delete connection",
		currentEtag: func(context.Context, string) (string, bool, diag.Diagnostics) {
			t.Fatal("refetched after cancellation")
			return "", false, nil
		},
		deleteWith: func(string) (etagDeleteResponse, error) {
			cancel()
			return etagDeleteResponse{status: 412}, nil
		},
	})
	if d.ErrorsCount() != 1 || !strings.Contains(d.Errors()[0].Detail(), context.Canceled.Error()) {
		t.Errorf("expected cancellation, got %v", d)
	}
}

func TestDeleteWithETagRetryPreservesDiagnostics(t *testing.T) {
	t.Parallel()
	d := deleteWithETagRetry(t.Context(), "id", "", etagDelete{
		summary: "Error Deleting Connection",
		currentEtag: func(context.Context, string) (string, bool, diag.Diagnostics) {
			return "fresh", true, diag.Diagnostics{diag.NewWarningDiagnostic("Lookup", "warning")}
		},
		deleteWith: func(string) (etagDeleteResponse, error) {
			return etagDeleteResponse{}, errors.New("refused")
		},
		errorDetail: func(err error) string { return "custom detail: " + err.Error() },
	})
	if len(d) != 2 || d.WarningsCount() != 1 || d[0].Detail() != "warning" || d[1].Summary() != "Error Deleting Connection" || d[1].Detail() != "custom detail: refused" {
		t.Errorf("diagnostics = %v", d)
	}
}
