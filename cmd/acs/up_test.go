package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestDashboardAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/project" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"name":"acs"}`))
	}))
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	if !dashboardAnswers(context.Background(), "acs", port) {
		t.Error("the dashboard of the project answers, so it is alive")
	}
	if dashboardAnswers(context.Background(), "other", port) {
		t.Error("the dashboard of another project on the port is not this one")
	}
	srv.Close()
	if dashboardAnswers(context.Background(), "acs", port) {
		t.Error("nothing listens, so the dashboard is not alive")
	}
}
