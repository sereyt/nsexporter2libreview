package libreview

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestImportMeasurementsReturnsStatusAndReasonOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":1,"reason":"invalid device","result":{}}`))
	}))
	defer srv.Close()

	client, err := NewWithConfig(&Config{
		ImportConfig: ImportConfig{APIEndpoint: srv.URL},
	}, 0)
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
	}, 0)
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

func newSuccessClient(t *testing.T) Client {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":0,"reason":"","result":{"Status":0,"MeasurementCounts":{"TotalCount":1}}}`))
	}))
	t.Cleanup(srv.Close)

	client, err := NewWithConfig(&Config{
		ImportConfig: ImportConfig{APIEndpoint: srv.URL},
	}, 0)
	if err != nil {
		t.Fatalf("NewWithConfig: %v", err)
	}
	client.SetToken("token")

	return client
}

func TestImportMeasurementsLastTimestampForUnscheduledOnly(t *testing.T) {
	client := newSuccessClient(t)
	measuredAt := time.Date(2026, 11, 14, 14, 32, 47, 0, time.UTC)

	_, err := client.ImportMeasurements(WithUnscheduledGlucoseEntries(UnscheduledContinuousGlucoseEntries{
		{Timestamp: measuredAt, ValueInMgPerDl: 120, RecordNumber: 1},
	}))
	if err != nil {
		t.Fatalf("ImportMeasurements: %v", err)
	}

	got := client.LastImported()
	if got == nil || !got.Equal(measuredAt) {
		t.Errorf("LastImported() = %v, want %v", got, measuredAt)
	}
}

func TestImportMeasurementsLastTimestampForTreatmentsOnly(t *testing.T) {
	client := newSuccessClient(t)
	createdAt := time.Date(2026, 11, 14, 15, 0, 0, 0, time.UTC)

	_, err := client.ImportMeasurements(WithInsulinEntries(InsulinEntries{
		{Timestamp: createdAt, Units: 2, RecordNumber: 1},
	}))
	if err != nil {
		t.Fatalf("ImportMeasurements: %v", err)
	}

	got := client.LastImported()
	if got == nil || !got.Equal(createdAt) {
		t.Errorf("LastImported() = %v, want %v", got, createdAt)
	}
}

func TestMeasurementLogLastTimestampPrefersGlucose(t *testing.T) {
	glucoseAt := time.Date(2026, 11, 14, 14, 0, 0, 0, time.UTC)
	treatmentAt := glucoseAt.Add(time.Hour)

	log := MeasurementLog{
		ScheduledContinuousGlucoseEntries: ScheduledContinuousGlucoseEntries{
			{Timestamp: glucoseAt},
		},
		InsulinEntries: InsulinEntries{
			{Timestamp: treatmentAt},
		},
	}

	got := log.LastTimestamp()
	if got == nil || !got.Equal(glucoseAt) {
		t.Errorf("LastTimestamp() = %v, want %v", got, glucoseAt)
	}
}

func TestMeasurementLogLastTimestampUsesFactoryTimeForUnscheduled(t *testing.T) {
	factoryAt := time.Date(2026, 11, 14, 14, 0, 0, 0, time.UTC)
	shiftedAt := factoryAt.Add(2 * time.Minute)

	log := MeasurementLog{
		UnscheduledContinuousGlucoseEntries: UnscheduledContinuousGlucoseEntries{
			{
				Timestamp: shiftedAt,
				ExtendedProperties: UnscheduledExtendedProperties{
					FactoryTimestamp: factoryAt,
				},
			},
		},
	}

	got := log.LastTimestamp()
	if got == nil || !got.Equal(factoryAt) {
		t.Errorf("LastTimestamp() = %v, want factory timestamp %v", got, factoryAt)
	}
}

func TestImportMeasurementsLeavesCountsNilWhenOmitted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":0,"reason":"","result":{"Status":0}}`))
	}))
	defer srv.Close()

	client, err := NewWithConfig(&Config{
		ImportConfig: ImportConfig{APIEndpoint: srv.URL},
	}, 0)
	if err != nil {
		t.Fatalf("NewWithConfig: %v", err)
	}
	client.SetToken("token")

	resp, err := client.ImportMeasurements(WithInsulinEntries(InsulinEntries{
		{Timestamp: time.Now(), Units: 1},
	}))
	if err != nil {
		t.Fatalf("ImportMeasurements: %v", err)
	}
	if resp.Result.MeasurementCounts != nil {
		t.Errorf("MeasurementCounts = %+v, want nil when omitted", resp.Result.MeasurementCounts)
	}
}

func TestNewWithConfigUsesConfiguredTimeout(t *testing.T) {
	client, err := NewWithConfig(&Config{
		ImportConfig: ImportConfig{APIEndpoint: "https://example.com"},
	}, 7*time.Second)
	if err != nil {
		t.Fatalf("NewWithConfig: %v", err)
	}

	got := client.(*libreview).client.Timeout
	if got != 7*time.Second {
		t.Errorf("timeout = %v, want %v", got, 7*time.Second)
	}
}
