package contract

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestExternalEndpointsEnv 验证端点注入的环境变量读取（纯逻辑，不启动后端）。
func TestExternalEndpointsEnv(t *testing.T) {
	t.Setenv("POLYDB_GO_BASE", "")
	t.Setenv("POLYDB_RUST_BASE", "")
	g, r := externalEndpoints()
	if g != "" || r != "" {
		t.Fatalf("want empty endpoints, got go=%q rust=%q", g, r)
	}

	t.Setenv("POLYDB_GO_BASE", "http://go.example:8080")
	t.Setenv("POLYDB_RUST_BASE", "http://rust.example:8080")
	g, r = externalEndpoints()
	if g != "http://go.example:8080" || r != "http://rust.example:8080" {
		t.Fatalf("endpoints not read: go=%q rust=%q", g, r)
	}
}

// TestDialExternalBackendHealthy 验证健康端点返回 remote Backend（不本地启动、不可观测 hub）。
func TestDialExternalBackendHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	b := dialExternalBackend(t, "go", srv.URL)
	if !b.remote {
		t.Error("external backend must be marked remote")
	}
	if b.hub != nil {
		t.Error("external backend must not expose an in-process hub")
	}
	if b.base != srv.URL {
		t.Errorf("base = %q, want %q", b.base, srv.URL)
	}
}
