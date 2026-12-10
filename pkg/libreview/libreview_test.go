package libreview

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImportMeasurementsReturnsStatusAndReasonOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":1,"reason":"invalid device","result":{}}`))
	}))
	defer srv.Close()

	client, err := NewWithConfig(&Config{
		ImportConfig: ImportConfig{APIEndpoint: srv.URL},
	})
	if err != nil {
		t.Fatalf("NewWithConfig: %v", err)
	}
	client.SetToken("token")

	resp, err := client.ImportMeasurements(WithInsulinEntries(InsulinEntries{}))
	if err == nil {
		t.Fatal("ImportMeasurements() must return an error for a non-zero status")
	}
	if resp == nil {
		t.Fatal("ImportMeasurements() should return the decoded response together with the error")
	}
	if !strings.Contains(err.Error(), "invalid device") {
		t.Errorf("error %q should contain the LibreView reason", err)
	}
}

func TestImportMeasurementsRetainsResultStatusForCaller(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":0,"reason":"","result":{"Status":1,"MeasurementCounts":{"TotalCount":0}}}`))
	}))
	defer srv.Close()

	client, err := NewWithConfig(&Config{
		ImportConfig: ImportConfig{APIEndpoint: srv.URL},
	})
	if err != nil {
		t.Fatalf("NewWithConfig: %v", err)
	}
	client.SetToken("token")

	resp, err := client.ImportMeasurements(WithInsulinEntries(InsulinEntries{}))
	if err != nil {
		t.Fatalf("ImportMeasurements() error = %v", err)
	}
	if resp.Result.Status != 1 {
		t.Errorf("result status = %d, want 1", resp.Result.Status)
	}
}
