package providermodelcatalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Twigpine/zero/internal/providercatalog"
)

// A custom endpoint has no third-party catalog entry, so FetchRemote must not
// spend a request on one.
func TestFetchRemoteSkipsCatalogForCustomEndpoints(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	for _, id := range []string{"custom-openai-compatible", "custom-anthropic-compatible"} {
		provider, ok := providercatalog.Get(id)
		if !ok {
			t.Fatalf("provider %s is not in the catalog", id)
		}
		if !provider.Custom {
			t.Fatalf("provider %s should be marked Custom", id)
		}
		if _, err := FetchRemote(context.Background(), provider, FetchOptions{ModelsDevURL: server.URL}); err == nil {
			t.Errorf("FetchRemote(%s) returned no error", id)
		}
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("custom endpoints fetched the remote catalog %d times, want 0", got)
	}
}
