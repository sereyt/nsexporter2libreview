package nightscout

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAuthClientsDoNotMutateDefaultClient(t *testing.T) {
	before := http.DefaultClient.Transport

	if _, err := NewWithJWTToken("https://example.com", "jwt-token", 0); err != nil {
		t.Fatalf("NewWithJWTToken: %v", err)
	}
	if _, err := NewWithAPISecret("https://example.com", "api-secret", 0); err != nil {
		t.Fatalf("NewWithAPISecret: %v", err)
	}
	if _, err := New("https://example.com", 0); err != nil {
		t.Fatalf("New: %v", err)
	}

	if http.DefaultClient.Transport != before {
		t.Fatal("http.DefaultClient.Transport must not be modified by client constructors")
	}
}

func TestDeviceListReturnsRequestError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	client, err := New(srv.URL, 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	now := time.Now()
	_, err = client.DeviceStatus().List(context.Background(), ListOptions{
		DateFrom: now.Add(-time.Hour),
		DateTo:   now,
		Count:    10,
	})
	if err == nil {
		t.Fatal("DeviceStatus().List() must return an error for a failed request")
	}
}

func TestNewHTTPClientHasTimeout(t *testing.T) {
	client := newHTTPClient(nil, 0)
	if client.Timeout != defaultHTTPTimeout {
		t.Errorf("timeout = %v, want %v", client.Timeout, defaultHTTPTimeout)
	}
	if client.Timeout <= 0 {
		t.Errorf("timeout = %v, must be positive", client.Timeout)
	}

	configured := 5 * time.Second
	if got := newHTTPClient(nil, configured).Timeout; got != configured {
		t.Errorf("configured timeout = %v, want %v", got, configured)
	}
}

type stubRoundTripper struct{}

func (stubRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("stub transport")
}

func TestClientsTolerateCustomDefaultTransport(t *testing.T) {
	original := http.DefaultTransport
	http.DefaultTransport = stubRoundTripper{}
	t.Cleanup(func() { http.DefaultTransport = original })

	if _, err := New("https://example.com", 0); err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := NewWithJWTToken("https://example.com", "jwt-token", 0); err != nil {
		t.Fatalf("NewWithJWTToken: %v", err)
	}
	if _, err := NewWithAPISecret("https://example.com", "api-secret", 0); err != nil {
		t.Fatalf("NewWithAPISecret: %v", err)
	}
}
