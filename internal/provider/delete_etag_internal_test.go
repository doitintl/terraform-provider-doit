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
		fetch     []string // "gone" means 404, "error" means GET failed
		status    []int    // zero means the DELETE call failed
		wantCalls string
		wantError string
	}{
		{"stored", "old", nil, []int{200}, "DELETE:old", ""},
		{"missing", "", []string{"fresh"}, []int{204}, "GET DELETE:fresh", ""},
		{"already gone", "", []string{"gone"}, nil, "GET", ""},
		{"empty ETag", "", []string{""}, nil, "GET", "empty ETag"},
		{"gone on delete", "old", nil, []int{404}, "DELETE:old", ""},
		{"stale", "old", []string{"new"}, []int{412, 204}, "DELETE:old GET DELETE:new", ""},
		{"gone on refresh", "old", []string{"gone"}, []int{412}, "DELETE:old GET", ""},
		{"empty ETag on refresh", "old", []string{""}, []int{412}, "DELETE:old GET", "empty ETag"},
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
					if tag == "gone" {
						return "", false, nil
					}
					return tag, true, nil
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
	for _, tt := range []struct {
		name   string
		format func(error) string
		want   string
	}{
		{"default", nil, "Could not delete connection: context canceled"},
		{"custom", func(err error) string { return "Connection abc: " + err.Error() }, "Connection abc: context canceled"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d := deleteWithETagRetry(ctx, "id", "old", etagDelete{
				summary:     "Error Deleting Connection",
				detail:      "Could not delete connection",
				errorDetail: tt.format,
				currentEtag: func(context.Context, string) (string, bool, diag.Diagnostics) {
					t.Fatal("refetched after cancellation")
					return "", false, nil
				},
				deleteWith: func(string) (etagDeleteResponse, error) {
					cancel()
					return etagDeleteResponse{status: 412}, nil
				},
			})
			if d.ErrorsCount() != 1 || d.Errors()[0].Detail() != tt.want {
				t.Errorf("diagnostics = %v, want %q", d, tt.want)
			}
		})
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
