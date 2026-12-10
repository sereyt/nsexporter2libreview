package nightscout

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAuthClientsDoNotMutateDefaultClient(t *testing.T) {
	before := http.DefaultClient.Transport

	if _, err := NewWithJWTToken("https://example.com", "jwt-token"); err != nil {
		t.Fatalf("NewWithJWTToken: %v", err)
	}
	if _, err := NewWithAPISecret("https://example.com", "api-secret"); err != nil {
		t.Fatalf("NewWithAPISecret: %v", err)
	}
	if _, err := New("https://example.com"); err != nil {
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

	client, err := New(srv.URL)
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
