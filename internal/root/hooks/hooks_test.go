package hooks

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

func TestCreateHookPassesDocumentThroughUnchanged(t *testing.T) {
	const doc = `{"application_name":"app","extra":{"io.oakestra.autoscaler":{"web":{}}},"unknown":[1, 2.50, "ü"]}`
	var got *resourceabstractor.Application
	h := Handlers{OnCreate: func(app *resourceabstractor.Application) { got = app }}

	w := httptest.NewRecorder()
	h.handleApplicationCreate(w, httptest.NewRequest(http.MethodPost, AppCreatePath, strings.NewReader(doc)))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if w.Body.String() != doc {
		t.Errorf("body = %s, want the request body byte for byte", w.Body.String())
	}
	if got == nil || got.Name != "app" {
		t.Errorf("OnCreate got %+v, want application 'app'", got)
	}
}

func TestCreateHookRejectsInvalidBody(t *testing.T) {
	called := false
	h := Handlers{OnCreate: func(*resourceabstractor.Application) { called = true }}

	w := httptest.NewRecorder()
	h.handleApplicationCreate(w, httptest.NewRequest(http.MethodPost, AppCreatePath, strings.NewReader("not json")))

	// A non-2xx answer makes the resource abstractor keep the original document.
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
	if called {
		t.Error("OnCreate called for an invalid body")
	}
}
