//go:build integrationpreview

package provider_test

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// These descriptors and the HCL example follow the paired requirements and
// create examples in integrations.openapi.yaml. Only the fixture knows vendors.
const cartesiaRequirements = `{
 "providerId":"cartesia","displayName":"Cartesia","requirementsVersion":"contract-c1",
 "config":[
  {"name":"organization","label":"Organization","type":"string","required":true,"mutable":false,"identity":true},
  {"name":"plan","label":"Subscription plan","type":"string","required":true,"mutable":true,"options":["free","pro","startup","scale","enterprise"]}
 ],
 "authMethods":[{"id":"apiKey","credentials":[{"name":"apiKey","label":"Admin API key","type":"string","required":true}]}],
 "capabilities":{"rotateCredentials":true}
}`

const datadogRequirements = `{
 "providerId":"datadog","displayName":"Datadog","requirementsVersion":"contract-d1",
 "config":[{"name":"orgIdRegion","label":"Datadog site","type":"string","required":true,"mutable":false,"options":["US1","US3","US5","EU1","US1-FED","AP1"]}],
 "authMethods":[{"id":"apiAndApplicationKey","credentials":[
  {"name":"apiKey","label":"API key","type":"string","required":true},
  {"name":"applicationKey","label":"Application key","type":"string","required":true}
 ]}],
 "capabilities":{"rotateCredentials":true}
}`

const rotationTime = "2026-12-16T13:00:00Z"

type integrationFixture struct {
	mu                                     sync.Mutex
	t                                      *testing.T
	requirements                           map[string]string
	saved                                  map[string]map[string]any
	keys                                   map[string]bool
	discovery, writes, settings, rotations int
	reject                                 int
	expectedKey, applicationKey            string
}

func (f *integrationFixture) change(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *integrationFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer local-test" || r.Header.Get("X-Tenant-Id") != "fixture" || r.URL.RawQuery != "" {
		f.t.Error("incorrect tenant, authorization or query")
		w.WriteHeader(403)
		return
	}
	const base = "/integrations/v2/"
	if r.Method == "GET" && strings.HasPrefix(r.URL.Path, base+"providers/") && strings.HasSuffix(r.URL.Path, "/requirements") {
		f.discovery++
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, base+"providers/"), "/requirements")
		if f.requirements == nil {
			w.WriteHeader(500)
			return
		}
		if body, ok := f.requirements[id]; ok {
			fmt.Fprint(w, body)
		} else {
			w.WriteHeader(404)
		}
		return
	}
	const collection = base + "connections"
	id := strings.TrimPrefix(r.URL.Path, collection+"/")
	saved := f.saved[id]
	if r.Method == "GET" {
		if saved == nil {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("ETag", saved["etag"].(string))
		_ = json.NewEncoder(w).Encode(saved)
		return
	}
	f.writes++
	key := r.Header.Get("Idempotency-Key")
	if key == "" || f.keys[key] {
		f.t.Error("missing or reused mutation key")
	}
	f.keys[key] = true
	if r.Method != "POST" {
		if saved == nil {
			w.WriteHeader(404)
			return
		}
		if r.Header.Get("If-Match") != saved["etag"] {
			f.t.Error("missing or incorrect If-Match")
			w.WriteHeader(412)
			return
		}
	}
	if r.Method == "DELETE" {
		if r.Header.Get("If-Requirements-Version") != "" {
			f.t.Error("delete requires no discovery")
		}
		if f.reject != 0 {
			w.WriteHeader(f.reject)
			return
		}
		delete(f.saved, id)
		w.WriteHeader(204)
		return
	}
	var body struct {
		Provider    string             `json:"providerId"`
		Method      string             `json:"authMethod"`
		Config      map[string]*string `json:"config"`
		Credentials map[string]string  `json:"credentials"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil {
		f.t.Error("invalid body")
		w.WriteHeader(400)
		return
	}
	provider := body.Provider
	if saved != nil {
		provider = saved["providerId"].(string)
	}
	var metadata struct {
		RequirementsVersion string `json:"requirementsVersion"`
	}
	if json.Unmarshal([]byte(f.requirements[provider]), &metadata) != nil || r.Header.Get("If-Requirements-Version") != metadata.RequirementsVersion {
		f.t.Error("missing or incorrect planned requirements version")
	}
	if f.reject != 0 {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(f.reject)
		// Even a misbehaving upstream must not expose a secret in diagnostics.
		code := map[int]string{409: "integrations.requirements_version_stale", 412: "precondition_failed", 422: "validation_failed"}[f.reject]
		fmt.Fprintf(w, `{"status":%d,"code":%q,"detail":%q,"retryable":false}`, f.reject, code, f.expectedKey)
		return
	}
	status := 200
	switch r.Method {
	case "POST":
		if r.URL.Path != collection || body.Method == "" || body.Credentials == nil || body.Config == nil || r.Header.Get("Content-Type") != "application/json" {
			f.t.Error("incomplete create")
		}
		id = "conn_" + body.Provider
		if f.saved[id] != nil {
			f.t.Error("unexpected replacement")
		}
		if provider == "cartesia" && (body.Method != "apiKey" || body.Credentials["apiKey"] != f.expectedKey) {
			f.t.Error("incorrect resolved method")
		}
		if provider == "future" && (body.Method != "token" || body.Credentials["accessToken"] != f.expectedKey || body.Config["tier"] == nil || *body.Config["tier"] != "preview") {
			f.t.Error("new descriptor not honored")
		}
		if provider == "datadog" && (body.Method != "apiAndApplicationKey" || body.Credentials["applicationKey"] != f.applicationKey) {
			f.t.Error("missing Datadog credential or method")
		}
		saved = map[string]any{"id": id, "providerId": body.Provider, "authMethod": body.Method, "config": body.Config, "status": "active", "credentialMetadata": map[string]any{"configured": true}, "createTime": "2026-12-16T10:00:00Z", "updateTime": "2026-12-16T10:00:00Z"}
		f.saved[id] = saved
		status = 201
	case "PATCH":
		if r.Header.Get("Content-Type") != "application/merge-patch+json" || body.Provider != "" || body.Method != "" {
			f.t.Error("invalid merge patch")
		}
		if body.Credentials != nil {
			if body.Config != nil || len(body.Credentials) != 1 || body.Credentials["apiKey"] != f.expectedKey {
				f.t.Error("rotation did not send just the replacement bundle")
			}
			saved["credentialMetadata"].(map[string]any)["lastRotationTime"] = rotationTime
			saved["updateTime"] = rotationTime
			f.rotations++
		} else {
			if len(body.Config) != 1 || body.Config["plan"] == nil {
				f.t.Error("settings patch must contain only the changed key")
			}
			saved["config"].(map[string]*string)["plan"] = body.Config["plan"]
			saved["updateTime"] = "2026-12-16T12:00:00Z"
			f.settings++
		}
	default:
		f.t.Error("unexpected method")
		w.WriteHeader(405)
		return
	}
	saved["etag"] = fmt.Sprintf(`"r%d"`, f.writes)
	w.Header().Set("ETag", saved["etag"].(string))
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(saved)
}

// Exercise a real CLI and a filesystem mirror. In-process factories cannot
// verify lockfile reuse, the saved plan archive or provider process logs.
func TestAccIntegrationConnection_Lifecycle(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("requires Terraform 1.11+ and the integration preview")
	}
	t.Parallel()
	dir := t.TempDir()
	mirror := filepath.Join(dir, "mirror")
	pluginDir := filepath.Join(mirror, "registry.terraform.io/doitintl/doit/1.0.0", runtime.GOOS+"_"+runtime.GOARCH)
	if err := os.MkdirAll(pluginDir, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(pluginDir, "terraform-provider-doit_v1.0.0")
	build := exec.CommandContext(t.Context(), "go", "build", "-tags=integrationpreview", "-o", binary, "../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %s", out)
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	hash := func() [32]byte {
		data, err := os.ReadFile(binary)
		if err != nil {
			t.Fatal(err)
		}
		return sha256.Sum256(data)
	}
	pinned := hash()
	write("terraform.rc", fmt.Sprintf(`provider_installation {
  filesystem_mirror { path = %q }
}`, mirror))
	admin, rotated, apiKey, appKey := rand.Text(), rand.Text(), rand.Text(), rand.Text()
	f := &integrationFixture{t: t, requirements: map[string]string{"cartesia": cartesiaRequirements}, saved: map[string]map[string]any{}, keys: map[string]bool{}, expectedKey: admin, applicationKey: appKey}
	srv := httptest.NewTestServer(t, f)
	srv.Start() // the provider runs in a different process
	write("provider.tf", fmt.Sprintf(`terraform {
  required_providers {
    doit = { source = "doitintl/doit", version = "= 1.0.0" }
  }
}
provider "doit" {
  host = %q
  customer_context = "fixture"
}`, srv.URL))
	example, err := os.ReadFile("../../examples/resources/doit_integration_connection/resource.tf")
	if err != nil {
		t.Fatal(err)
	}
	first, _, ok := strings.Cut(string(example), `variable "datadog_keys"`)
	if !ok {
		t.Fatal("missing Datadog example")
	}
	write("main.tf", first)
	clean := func(label string, b []byte) {
		t.Helper()
		for _, secret := range []string{admin, rotated, apiKey, appKey} {
			if bytes.Contains(b, []byte(secret)) {
				t.Fatalf("ephemeral credential exposed in %s", label)
			}
		}
	}
	currentKey := admin
	tf := func(want int, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "terraform", args...)
		cmd.Dir = dir
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "CHECKPOINT_DISABLE=1",
			"TF_CLI_CONFIG_FILE=" + filepath.Join(dir, "terraform.rc"),
			"TF_IN_AUTOMATION=1", "TF_INPUT=0", "TF_LOG=TRACE",
			"TF_LOG_PATH=" + filepath.Join(dir, "trace.log"), "DOIT_API_TOKEN=local-test",
			"TF_VAR_cartesia_admin_key=" + currentKey,
			fmt.Sprintf(`TF_VAR_datadog_keys={"apiKey":%q,"applicationKey":%q}`, apiKey, appKey),
		}
		out, err := cmd.CombinedOutput()
		clean("CLI diagnostics", out)
		clean("Terraform and provider logs", read("trace.log"))
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
			t.Fatalf("terraform %v: %v\n%s", args, err, out)
		}
		for _, name := range []string{"terraform.tfstate", "terraform.tfstate.backup"} {
			if b, e := os.ReadFile(filepath.Join(dir, name)); e == nil {
				clean(name, b)
			}
		}
		return string(out)
	}
	plan := func() {
		t.Helper()
		tf(2, "plan", "-detailed-exitcode", "-out=write.plan", "-no-color")
		archive, err := zip.OpenReader(filepath.Join(dir, "write.plan"))
		if err != nil {
			t.Fatal(err)
		}
		defer archive.Close()
		for _, file := range archive.File {
			reader, e := file.Open()
			if e != nil {
				t.Fatal(e)
			}
			data, e := io.ReadAll(reader)
			reader.Close()
			if e != nil {
				t.Fatal(e)
			}
			clean(file.Name, data)
		}
		tf(0, "show", "-json", "write.plan")
	}
	apply := func() { t.Helper(); tf(0, "apply", "-no-color", "write.plan") }
	noChange := func() { t.Helper(); tf(0, "plan", "-detailed-exitcode", "-no-color") }
	expectError := func(summary string, args ...string) {
		t.Helper()
		if out := tf(1, args...); !strings.Contains(out, summary) {
			t.Fatalf("expected %q: %s", summary, out)
		}
	}
	tf(0, "init", "-no-color")
	lock := read(".terraform.lock.hcl")
	tf(0, "validate")
	f.change(func() {
		if f.discovery != 0 || f.writes != 0 {
			t.Error("offline validation contacted API")
		}
	})
	implicit := strings.Replace(first, "  auth_method = \"apiKey\"\n", "", 1)
	write("main.tf", implicit)
	f.change(func() {
		f.requirements["cartesia"] = strings.Replace(cartesiaRequirements, `"authMethods":[`, `"authMethods":[{"id":"other","credentials":[{"name":"token","type":"string","required":true}]},`, 1)
	})
	expectError("Choose an authentication method", "plan", "-no-color")
	f.change(func() { f.requirements["cartesia"] = cartesiaRequirements })
	plan()
	f.change(func() {
		if f.writes != 0 {
			t.Error("plan performed a credential probe")
		}
	})
	apply()
	noChange()
	f.change(func() {
		// A server-only extra field must neither drift nor be cleared by PATCH.
		f.saved["conn_cartesia"]["config"].(map[string]*string)["newRemoteSetting"] = new("keep")
		f.requirements["datadog"] = datadogRequirements
		f.requirements["future"] = `{
    "providerId":"future","displayName":"New fixture","requirementsVersion":"v1",
    "config":[{"name":"tier","label":"Tier","type":"string","required":true,"mutable":true,"options":["preview"]}],
    "authMethods":[{"id":"token","credentials":[{"name":"accessToken","label":"Token","type":"string","required":true}]}],
    "capabilities":{"rotateCredentials":false}
  }`
	})
	// Unknown until apply. This ID, method, credential key and option were
	// unavailable at the time the binary and lockfile were pinned.
	write("future.tf", `resource "terraform_data" "future" { input = "future" }
resource "doit_integration_connection" "future" {
  provider_id = terraform_data.future.output
  config = { tier = "preview" }
  credentials_wo = { accessToken = var.cartesia_admin_key }
}`)

	write("main.tf", string(example))
	tf(0, "init", "-lockfile=readonly", "-no-color")
	plan()
	apply()
	noChange()
	if hash() != pinned || !bytes.Equal(lock, read(".terraform.lock.hcl")) {
		t.Fatal("provider or lockfile changed")
	}
	t.Logf("Pinned provider sha256 %x, lockfile sha256 %x", pinned, sha256.Sum256(lock))
	settings := strings.Replace(string(example), `"pro"`, `"scale"`, 1)
	settings = strings.Replace(settings, "  auth_method = \"apiKey\"\n", "", 1)
	write("main.tf", settings)
	// Apply must not silently pick up a changed contract from a second plan.
	plan()
	f.change(func() {
		f.requirements["cartesia"] = strings.Replace(cartesiaRequirements, "contract-c1", "contract-c2", 1)
	})
	expectError("requirements_version", "apply", "-no-color", "write.plan")
	f.change(func() {
		if f.settings != 0 || f.writes != 3 {
			t.Error("stale plan sent a mutation")
		}
		// Adding a second method does not reset the implicit selection.
		f.requirements["cartesia"] = strings.Replace(f.requirements["cartesia"], `"authMethods":[`, `"authMethods":[{"id":"other","credentials":[{"name":"token","type":"string","required":true}]},`, 1)
	})
	currentKey = rotated
	f.change(func() { f.expectedKey = rotated; f.reject = 409 })
	plan()
	expectError("Integration requirements changed", "apply", "-no-color", "write.plan")
	f.change(func() { f.reject = 412 })
	plan()
	expectError("changed outside Terraform", "apply", "-no-color", "write.plan")
	f.change(func() { f.reject = 0 })
	plan()
	apply()
	noChange()
	// Metadata alone must not cause a write. Also exercise the plan-only
	// guards with known values, after Terraform has merged config and state.
	f.change(func() {
		f.requirements["cartesia"] = strings.Replace(f.requirements["cartesia"], "contract-c2", "contract-c3", 1)
	})
	noChange()
	for _, tc := range []struct{ from, to, summary string }{
		{`"my-org"`, `"changed"`, "Immutable integration setting"},
		{`"scale"`, `"invalid"`, "Unsupported integration setting"},
		{`"cartesia"` + "\n  config", `"datadog"` + "\n  config", "Cannot change integration provider"},
		{`"apiAndApplicationKey"`, `"other"`, "Cannot change authentication method"},
	} {
		write("main.tf", strings.Replace(settings, tc.from, tc.to, 1))
		expectError(tc.summary, "plan", "-no-color")
	}
	rotation := strings.Replace(settings, "credential_version = 1", "credential_version = 2", 1)
	write("main.tf", rotation)
	f.change(func() {
		f.requirements["cartesia"] = strings.Replace(f.requirements["cartesia"], `"rotateCredentials":true`, `"rotateCredentials":false`, 1)
	})
	expectError("Rotation unavailable", "plan", "-no-color")
	f.change(func() {
		f.requirements["cartesia"] = strings.Replace(f.requirements["cartesia"], `"rotateCredentials":false`, `"rotateCredentials":true`, 1)
		f.reject = 422
	})
	plan()
	expectError("HTTP 422", "apply", "-no-color", "write.plan")
	if bytes.Contains(read("terraform.tfstate"), []byte(rotationTime)) {
		t.Fatal("settings or rejected rotation advanced last_rotation_time")
	}
	f.change(func() { f.reject = 0 })
	plan()
	apply()
	noChange()
	if !strings.Contains(tf(0, "show", "-json"), `"last_rotation_time":"`+rotationTime+`"`) {
		t.Fatal("successful rotation timestamp missing after refresh")
	}
	f.change(func() {
		if f.settings != 1 || f.rotations != 1 || len(f.saved) != 3 {
			t.Error("unexpected number of writes")
		}
		remote := f.saved["conn_cartesia"]["config"].(map[string]*string)
		if remote["newRemoteSetting"] == nil || *remote["newRemoteSetting"] != "keep" {
			t.Error("unmanaged setting was lost")
		}
		delete(remote, "newRemoteSetting")
		f.requirements = nil
	})
	// Import with no credentials or discovery. A new state establishes its own
	// local baseline regardless of how often another state rotated this key.
	tf(0, "state", "rm", "doit_integration_connection.cartesia")
	imported := strings.Replace(settings, "  credentials_wo     = { apiKey = var.cartesia_admin_key }\n", "", 1)
	imported = strings.Replace(imported, "  credential_version = 1\n", "", 1)
	write("main.tf", imported)
	// Verify that generated import configuration is also valid without a key.
	withoutCartesia := imported[:strings.Index(imported, `resource "doit_integration_connection" "cartesia"`)] + imported[strings.Index(imported, `variable "datadog_keys"`):]
	write("main.tf", withoutCartesia)
	write("import.tf", `import {
   to = doit_integration_connection.cartesia
   id = "conn_cartesia"
 }`)
	tf(0, "plan", "-generate-config-out=generated.tf", "-no-color")
	clean("generated import configuration", read("generated.tf"))
	if err := os.Remove(filepath.Join(dir, "generated.tf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "import.tf")); err != nil {
		t.Fatal(err)
	}
	write("main.tf", imported)
	tf(0, "import", "-no-color", "doit_integration_connection.cartesia", "conn_cartesia")
	noChange()
	if !strings.Contains(tf(0, "show", "-json"), `"last_rotation_time":"`+rotationTime+`"`) {
		t.Fatal("import lost rotation metadata")
	}
	write("main.tf", strings.Replace(imported, `"scale"`, `"pro"`, 1))
	expectError("discover provider requirements", "plan", "-no-color")
	write("main.tf", imported)
	f.change(func() { f.reject = 412 })
	expectError("changed outside Terraform", "destroy", "-auto-approve", "-no-color", "-target=doit_integration_connection.cartesia")
	f.change(func() { f.reject = 0 })
	tf(0, "destroy", "-auto-approve", "-no-color")
	f.change(func() {
		if len(f.saved) != 0 {
			t.Error("connections remain after destroy")
		}
	})
}
