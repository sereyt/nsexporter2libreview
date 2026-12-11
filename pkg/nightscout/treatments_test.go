package nightscout

import (
	"testing"
	"time"
)

func TestTreatmentHasTimestamp(t *testing.T) {
	hasTimestamp := TreatmentHasTimestamp()

	if hasTimestamp(nil) {
		t.Error("nil treatment must not match")
	}
	if hasTimestamp(&Treatment{}) {
		t.Error("treatment without created_at must not match")
	}
	if !hasTimestamp(&Treatment{CreatedAt: time.Now()}) {
		t.Error("treatment with created_at should match")
	}
}
