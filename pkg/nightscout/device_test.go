package nightscout

import "testing"

func TestOnlyDeviceTypeSkipsEntriesWithoutUploader(t *testing.T) {
	match := OnlyDeviceType("BRIDGE")

	if match(nil) {
		t.Error("nil entry must not match")
	}
	if match(&DeviceStatus{}) {
		t.Error("entry with nil uploader must not match")
	}
	if !match(&DeviceStatus{Uploader: &Uploader{Type: "bridge"}}) {
		t.Error("entry with matching uploader should match")
	}
	if match(&DeviceStatus{Uploader: &Uploader{Type: "PHONE"}}) {
		t.Error("entry with a different uploader must not match")
	}
}
