package controller

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	mackerel "github.com/mackerelio/mackerel-client-go"
	"github.com/stretchr/testify/require"

	"github.com/SlashNephy/mackerel-operator/internal/provider"
)

// fakeMackerel is an in-memory Mackerel API. It reproduces how the live API
// normalizes monitors, verified in December 2026, so that a reconciler that
// misreads its own writes keeps writing.
type fakeMackerel struct {
	mu       sync.Mutex
	monitors map[string]map[string]any
	// writes records the method of each successful write.
	writes []string
	// firstMemo is the memo of the first monitor that was created.
	firstMemo string
}

func newFakeMackerel(t *testing.T) (*fakeMackerel, *provider.MackerelProvider) {
	t.Helper()

	fake := &fakeMackerel{monitors: make(map[string]map[string]any)}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := mackerel.NewClientWithOptions("test", server.URL, false)
	require.NoError(t, err)

	return fake, provider.NewMackerelProviderWithClient(client)
}

func (f *fakeMackerel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v0/monitors"), "/")
	stored, found := f.monitors[id]
	if id != "" && !found {
		http.Error(w, `{"error":{"message":"monitor is not found."}}`, http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		if id != "" {
			respond(w, map[string]any{"monitor": stored})
			return
		}
		list := make([]map[string]any, 0, len(f.monitors))
		for _, key := range slices.Sorted(maps.Keys(f.monitors)) {
			list = append(list, f.monitors[key])
		}
		respond(w, map[string]any{"monitors": list})
	case http.MethodPost, http.MethodPut:
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if id == "" {
			id = fmt.Sprintf("mon-%d", len(f.monitors)+1)
			f.firstMemo, _ = body["memo"].(string)
		}
		f.monitors[id] = normalizeMonitor(id, body, stored)
		f.writes = append(f.writes, r.Method)
		respond(w, f.monitors[id])
	case http.MethodDelete:
		delete(f.monitors, id)
		f.writes = append(f.writes, r.Method)
		respond(w, stored)
	}
}

// normalizeMonitor returns the monitor that Mackerel stores for a request body.
// Absent and null keys are dropped, and then filled with the defaults that the
// API reports.
func normalizeMonitor(id string, body, previous map[string]any) map[string]any {
	stored := map[string]any{"isMute": false}
	for key, value := range body {
		if value != nil {
			stored[key] = value
		}
	}
	stored["id"] = id

	switch stored["type"] {
	case "query":
		setDefault(stored, "legend", "")
	case "connectivity":
		// Unlike every other field, this one keeps its value when it is absent.
		if previous != nil {
			setDefault(stored, "alertStatusOnGone", previous["alertStatusOnGone"])
		}
		setDefault(stored, "alertStatusOnGone", "CRITICAL")
		setDefault(stored, "excludeScopes", []any{})
		setDefault(stored, "scopes", []any{})
	case "host":
		setDefault(stored, "excludeScopes", []any{})
		setDefault(stored, "scopes", []any{})
	}
	for _, key := range []string{"scopes", "excludeScopes"} {
		if scopes, ok := stored[key].([]any); ok {
			stored[key] = normalizeScopes(scopes)
		}
	}
	return stored
}

// normalizeScopes writes a role as "service: role". It also reverses the scopes,
// because Mackerel does not keep their order.
func normalizeScopes(scopes []any) []any {
	normalized := make([]any, 0, len(scopes))
	for _, scope := range slices.Backward(scopes) {
		service, role, isRole := strings.Cut(scope.(string), ":")
		if isRole {
			service += ": " + strings.TrimSpace(role)
		}
		normalized = append(normalized, service)
	}
	return normalized
}

func setDefault(m map[string]any, key string, value any) {
	if _, ok := m[key]; !ok {
		m[key] = value
	}
}

func respond(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
