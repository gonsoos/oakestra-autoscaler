package resourceabstractor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetJob(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/jobs/known" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"_id": "known", "instance_list": [{"instance_number": 0, "cpu_percent": "12.5"}]}`))
	}))
	defer srv.Close()
	c := New(srv.URL)

	job, err := c.GetJob(context.Background(), "known")
	if err != nil {
		t.Fatal(err)
	}
	if len(job.Instances) != 1 || job.Instances[0].CPUPercent != (Percent{Value: 12.5, Valid: true}) {
		t.Errorf("got %+v", job)
	}

	if _, err := c.GetJob(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing job: err = %v, want ErrNotFound", err)
	}
}

func TestGetWorker(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/resources/w1" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"_id": "w1", "vcpus": 6, "cpu_percent": 2.5}`))
	}))
	defer srv.Close()
	c := New(srv.URL)

	worker, err := c.GetWorker(context.Background(), "w1")
	if err != nil {
		t.Fatal(err)
	}
	if *worker != (Worker{ID: "w1", Cores: 6}) {
		t.Errorf("got %+v", worker)
	}

	if _, err := c.GetWorker(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing worker: err = %v, want ErrNotFound", err)
	}
}
