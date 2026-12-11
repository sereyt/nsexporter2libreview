package cmd

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/blutz1982/go-nsexporter-libreview/pkg/libreview"
	"github.com/blutz1982/go-nsexporter-libreview/pkg/nightscout"
)

func TestParseImportOptions(t *testing.T) {
	tests := []struct {
		name        string
		frequency   int
		minInterval string
		wantErr     bool
		want        time.Duration
	}{
		{name: "zero frequency", frequency: 0, minInterval: "10m", wantErr: true},
		{name: "negative frequency", frequency: -5, minInterval: "10m", wantErr: true},
		{name: "invalid interval", frequency: 90, minInterval: "nonsense", wantErr: true},
		{name: "zero interval", frequency: 90, minInterval: "0s", wantErr: true},
		{name: "negative interval", frequency: 90, minInterval: "-5m", wantErr: true},
		{name: "valid", frequency: 90, minInterval: "10m10s", want: 10*time.Minute + 10*time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseImportOptions(tt.frequency, tt.minInterval)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("duration = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetLastTSMissingFile(t *testing.T) {
	ts, err := getLastTS(filepath.Join(t.TempDir(), "missing.ts"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ts != nil {
		t.Errorf("timestamp = %v, want nil", ts)
	}
}

func TestGetLastTSReadError(t *testing.T) {
	// A directory cannot be read as a file and the error is not ErrNotExist.
	// It must be reported instead of being silently treated as "no file".
	ts, err := getLastTS(t.TempDir())
	if err == nil {
		t.Fatal("expected an error when the timestamp path is a directory")
	}
	if ts != nil {
		t.Errorf("timestamp = %v, want nil", ts)
	}
}

func TestGetLastTSParsesRFC3339(t *testing.T) {
	path := filepath.Join(t.TempDir(), "last.ts")
	want := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)

	if err := saveTS(path, want); err != nil {
		t.Fatalf("save timestamp: %v", err)
	}

	got, err := getLastTS(path)
	if err != nil {
		t.Fatalf("get timestamp: %v", err)
	}
	if got == nil || !got.Equal(want) {
		t.Errorf("timestamp = %v, want %v", got, want)
	}
}

func TestMaskToken(t *testing.T) {
	tests := []struct {
		token string
		want  string
	}{
		{token: "", want: ""},
		{token: "short", want: "********"},
		{token: "12345678", want: "********"},
		{token: "123456789abcdef", want: "12345678..."},
	}

	for _, tt := range tests {
		if got := maskToken(tt.token); got != tt.want {
			t.Errorf("maskToken(%q) = %q, want %q", tt.token, got, tt.want)
		}
	}
}

func TestFilterTreatmentsWithTimestamp(t *testing.T) {
	entries := &nightscout.Treatments{
		{ID: "valid", CreatedAt: time.Now()},
		{ID: "invalid"},
	}

	got := filterTreatmentsWithTimestamp(entries, "test")
	if got.Len() != 1 {
		t.Fatalf("filtered length = %d, want 1", got.Len())
	}
	if (*got)[0].ID != "valid" {
		t.Errorf("filtered entry = %q, want valid", (*got)[0].ID)
	}
}

func TestFilterTreatmentsWithNilCollection(t *testing.T) {
	got := filterTreatmentsWithTimestamp(nil, "test")
	if got == nil || got.Len() != 0 {
		t.Fatalf("filtered collection = %v, want empty non-nil", got)
	}
}

func TestShouldAdvanceLastTimestamp(t *testing.T) {
	tests := []struct {
		name           string
		countsReported bool
		imported       libreview.MeasurementCounts
		want           bool
	}{
		{name: "counts omitted", countsReported: false, want: true},
		{name: "zero total", countsReported: true, imported: libreview.MeasurementCounts{}, want: false},
		{name: "nonzero total", countsReported: true, imported: libreview.MeasurementCounts{TotalCount: 1}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldAdvanceLastTimestamp(tt.countsReported, tt.imported); got != tt.want {
				t.Errorf("shouldAdvanceLastTimestamp() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSaveTSPreservesSubsecondPrecision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "last.ts")
	want := time.Date(2026, 12, 11, 11, 25, 24, 567000000, time.UTC)

	if err := saveTS(path, want); err != nil {
		t.Fatalf("save timestamp: %v", err)
	}

	got, err := getLastTS(path)
	if err != nil {
		t.Fatalf("get timestamp: %v", err)
	}
	if got == nil || !got.Equal(want) {
		t.Errorf("timestamp = %v, want %v", got, want)
	}
}

func TestTreatmentsAfterCursorKeepsEntriesRightAfterCursor(t *testing.T) {
	cursor := time.Date(2026, 12, 11, 11, 25, 0, 0, time.UTC)
	entries := &nightscout.Treatments{
		{ID: "before", CreatedAt: cursor.Add(-time.Second)},
		{ID: "equal", CreatedAt: cursor},
		{ID: "after", CreatedAt: cursor.Add(30 * time.Second)},
	}

	got := treatmentsAfterCursor(entries, &cursor)
	if got.Len() != 1 {
		t.Fatalf("filtered length = %d, want 1", got.Len())
	}
	if (*got)[0].ID != "after" {
		t.Errorf("filtered entry = %q, want after", (*got)[0].ID)
	}
}

func TestGlucoseAfterCursorKeepsEntriesRightAfterCursor(t *testing.T) {
	cursor := time.Date(2026, 12, 11, 11, 25, 0, 0, time.UTC)
	entryAt := func(ts time.Time) *nightscout.GlucoseEntry {
		t := nightscout.NSTime(ts)
		return &nightscout.GlucoseEntry{Date: &t}
	}

	entries := &nightscout.GlucoseEntries{
		entryAt(cursor.Add(-time.Second)),
		entryAt(cursor),
		entryAt(cursor.Add(30 * time.Second)),
	}

	got := glucoseAfterCursor(entries, &cursor)
	if got.Len() != 1 {
		t.Fatalf("filtered length = %d, want 1", got.Len())
	}
	if !(*got)[0].Timestamp().Equal(cursor.Add(30 * time.Second)) {
		t.Errorf("filtered timestamp = %v, want %v", (*got)[0].Timestamp(), cursor.Add(30*time.Second))
	}
}
