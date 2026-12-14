package systemmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeSystemManager issues a new token per login and accepts only the latest.
type fakeSystemManager struct {
	logins   int
	requests []string
}

func (f *fakeSystemManager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/auth/login" {
		var creds map[string]string
		_ = json.NewDecoder(r.Body).Decode(&creds)
		if creds["username"] != "Admin" || creds["password"] != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.logins++
		_ = json.NewEncoder(w).Encode(map[string]string{"token": fmt.Sprint("t", f.logins)})
		return
	}
	if r.Header.Get("Authorization") != fmt.Sprint("Bearer t", f.logins) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	_, _ = w.Write([]byte(`{"message": "ok"}`))
}

func TestScaleUpAndDown(t *testing.T) {
	sm := &fakeSystemManager{}
	srv := httptest.NewServer(sm)
	defer srv.Close()
	c := New(srv.URL, "Admin", "secret")
	ctx := context.Background()

	if err := c.ScaleUp(ctx, "svc"); err != nil {
		t.Fatal(err)
	}
	if err := c.ScaleDown(ctx, "svc", 3); err != nil {
		t.Fatal(err)
	}

	want := []string{"POST /api/service/svc/instance", "DELETE /api/service/svc/instance/3"}
	if fmt.Sprint(sm.requests) != fmt.Sprint(want) {
		t.Errorf("requests = %v, want %v", sm.requests, want)
	}
	if sm.logins != 1 {
		t.Errorf("logged in %d times, want once", sm.logins)
	}
}

func TestReloginOnRejectedToken(t *testing.T) {
	sm := &fakeSystemManager{}
	srv := httptest.NewServer(sm)
	defer srv.Close()
	c := New(srv.URL, "Admin", "secret")
	c.token = "expired"

	if err := c.ScaleUp(context.Background(), "svc"); err != nil {
		t.Fatal(err)
	}
	if sm.logins != 1 || len(sm.requests) != 1 {
		t.Errorf("logins = %d, requests = %v; want a login and the retried request", sm.logins, sm.requests)
	}
}

func TestWrongCredentials(t *testing.T) {
	srv := httptest.NewServer(&fakeSystemManager{})
	defer srv.Close()

	if err := New(srv.URL, "Admin", "wrong").ScaleUp(context.Background(), "svc"); err == nil {
		t.Error("scaled up with wrong credentials")
	}
}

func TestScaleDownRefusesNegativeInstance(t *testing.T) {
	sm := &fakeSystemManager{}
	srv := httptest.NewServer(sm)
	defer srv.Close()

	if err := New(srv.URL, "Admin", "secret").ScaleDown(context.Background(), "svc", -1); err == nil {
		t.Error("ScaleDown accepted instance -1, which removes all instances")
	}
	if len(sm.requests) != 0 {
		t.Errorf("requests = %v, want none", sm.requests)
	}
}
