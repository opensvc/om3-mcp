package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A request the daemon does not answer in time is told without its query,
// and still is the *url.Error the callers look for.
func TestRequestErrorLeavesTheQueryOut(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	c, err := New(server.URL, &http.Client{Timeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	err = c.PostJSON(context.Background(), "/api/run", url.Values{"env": {"TOKEN=clearvalue"}}, nil, nil)
	var failed *url.Error
	if err == nil || !errors.As(err, &failed) || !failed.Timeout() {
		t.Fatalf("got %v, want a timeout", err)
	}
	if strings.Contains(err.Error(), "clearvalue") || strings.Contains(err.Error(), "TOKEN") || !strings.Contains(err.Error(), "/api/run") {
		t.Errorf("error %q", err)
	}
}
