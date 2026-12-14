package resourceabstractor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegisterHooksUpdatesExistingAndCreatesNew(t *testing.T) {
	var created, patched []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/hooks/":
			_ = json.NewEncoder(w).Encode([]Hook{{ID: "h1", HookName: "existing"}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/hooks/":
			var h Hook
			_ = json.NewDecoder(r.Body).Decode(&h)
			created = append(created, h.HookName)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("{}"))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/hooks/h1":
			var h Hook
			_ = json.NewDecoder(r.Body).Decode(&h)
			patched = append(patched, h.HookName)
			_, _ = w.Write([]byte("{}"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	err := New(srv.URL).RegisterHooks(context.Background(),
		Hook{HookName: "existing", Entity: EntityApplications, Events: []string{EventPreCreate}},
		Hook{HookName: "new", Entity: EntityApplications, Events: []string{EventPreUpdate}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(patched) != 1 || patched[0] != "existing" {
		t.Errorf("patched = %v, want [existing]", patched)
	}
	if len(created) != 1 || created[0] != "new" {
		t.Errorf("created = %v, want [new]", created)
	}
}
