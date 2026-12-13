package provider

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// captureUserAgent returns an httptest.Server that records the User-Agent
// header of the first request it receives, the *http.Client that reaches it,
// and a function to retrieve the header.
//
// The client is returned rather than left to the caller because
// httptest.NewTestServer starts lazily: Server.Client() is the call that starts
// it and assigns Server.URL. Go does not specify a plain field read's order
// against a method call in the same argument list, so `f(server.URL,
// server.Client())` is not guaranteed to see a started server. Returning both
// from here keeps every caller on the safe ordering.
func captureUserAgent(t *testing.T) (*httptest.Server, *http.Client, func() string) {
	t.Helper()
	var (
		mu sync.Mutex
		ua string
	)
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ua = r.Header.Get("User-Agent")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"email":"test@example.com"}`))
	}))
	return server, server.Client(), func() string {
		mu.Lock()
		defer mu.Unlock()
		return ua
	}
}

func TestNewClient_UserAgent(t *testing.T) {
	// Not parallel — uses t.Setenv
	t.Setenv("TF_APPEND_USER_AGENT", "") // ensure clean env

	server, httpClient, getUA := captureUserAgent(t)

	client, err := newClientWithHTTPClient(server.URL, "test-token", "", "1.9.0", "1.0.0", httpClient)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if client == nil {
		t.Fatal("NewClient() returned nil client")
	}

	resp, err := client.Validate(t.Context())
	if err != nil {
		t.Fatalf("client.Validate() error = %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	expected := "Terraform/1.9.0 terraform-provider-doit/1.0.0"
	if got := getUA(); got != expected {
		t.Errorf("User-Agent = %q, want %q", got, expected)
	}
}

func TestNewClient_UserAgentDev(t *testing.T) {
	// Not parallel — uses t.Setenv
	t.Setenv("TF_APPEND_USER_AGENT", "") // ensure clean env

	server, httpClient, getUA := captureUserAgent(t)

	client, err := newClientWithHTTPClient(server.URL, "test-token", "", "1.9.0", "dev", httpClient)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if client == nil {
		t.Fatal("NewClient() returned nil client")
	}

	resp, err := client.Validate(t.Context())
	if err != nil {
		t.Fatalf("client.Validate() error = %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	expected := "Terraform/1.9.0 terraform-provider-doit/dev"
	if got := getUA(); got != expected {
		t.Errorf("User-Agent = %q, want %q", got, expected)
	}
}

func TestNewClient_UserAgentAppend(t *testing.T) {
	// Not parallel — uses t.Setenv
	t.Setenv("TF_APPEND_USER_AGENT", "my-ci-system/2.0")

	server, httpClient, getUA := captureUserAgent(t)

	client, err := newClientWithHTTPClient(server.URL, "test-token", "", "1.9.0", "1.0.0", httpClient)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if client == nil {
		t.Fatal("NewClient() returned nil client")
	}

	resp, err := client.Validate(t.Context())
	if err != nil {
		t.Fatalf("client.Validate() error = %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	expected := "Terraform/1.9.0 terraform-provider-doit/1.0.0 my-ci-system/2.0"
	if got := getUA(); got != expected {
		t.Errorf("User-Agent = %q, want %q", got, expected)
	}
}

// TestNewClient_HostValidation checks that a host without an http or https
// scheme or without a hostname is refused when the client is built. Requests to such a host fail in the
// transport before they are sent, and the retry client retries that failure
// until the context deadline, so it has to be caught here.
func TestNewClient_HostValidation(t *testing.T) {
	server := httptest.NewTestServer(t, http.NotFoundHandler())
	httpClient := server.Client() // starts the server and assigns server.URL

	tests := []struct {
		name    string
		host    string
		wantErr bool
	}{
		{name: "empty", host: "", wantErr: true},
		{name: "root path", host: "/", wantErr: true},
		{name: "no scheme", host: "api.doit.com", wantErr: true},
		{name: "scheme without host", host: "https://", wantErr: true},
		{name: "misspelled scheme", host: "htps://api.doit.com", wantErr: true},
		{name: "unsupported scheme", host: "ftp://api.doit.com", wantErr: true},
		{name: "port without hostname", host: "https://:443", wantErr: true},
		{name: "userinfo without hostname", host: "https://user@", wantErr: true},
		{name: "opaque without slashes", host: "https:api.doit.com", wantErr: true},
		{name: "default host", host: HostURL},
		{name: "uppercase scheme", host: "HTTPS://api.doit.com"},
		{name: "IPv6 with port", host: "https://[::1]:8080"},
		{name: "test server", host: server.URL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newClientWithHTTPClient(tt.host, "test-token", "", "1.9.0", "dev", httpClient)
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("newClientWithHTTPClient(%q) error = %v, wantErr %v", tt.host, err, tt.wantErr)
			}
		})
	}
}
