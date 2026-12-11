package env

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"
)

func TestLoadConfigDoesNotReusePreviousSettings(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.yaml")
	secondPath := filepath.Join(dir, "second.yaml")

	if err := os.WriteFile(firstPath, []byte(`
nightscout:
  url: https://first.example
`), 0644); err != nil {
		t.Fatalf("write first config: %v", err)
	}

	if err := os.WriteFile(secondPath, []byte(`
libreview:
  auth:
    username: user@example.com
`), 0644); err != nil {
		t.Fatalf("write second config: %v", err)
	}

	settings := New()

	settings.ConfigPath = firstPath
	if err := settings.LoadConfig(); err != nil {
		t.Fatalf("load first config: %v", err)
	}
	if got := settings.Nightscout().URL; got != "https://first.example" {
		t.Fatalf("nightscout url = %q, want https://first.example", got)
	}

	settings.ConfigPath = secondPath
	if err := settings.LoadConfig(); err != nil {
		t.Fatalf("load second config: %v", err)
	}
	if got := settings.Nightscout().URL; got != "" {
		t.Errorf("nightscout url leaked from the previous config: %q", got)
	}
}

func TestLoadConfigMapsLibreViewDeviceSettings(t *testing.T) {
	t.Setenv("LV_DEVICE_ID", "device-123")

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	config := []byte(`
libreview:
  auth:
    username: user@example.com
    password: secret
  importConfig:
    apiEndpoint: https://api.libreview.ru
    culture: ru-RU
    deviceSettings:
      firmwareVersion: 2.8.2
      glucoseTargetRangeHighInMgPerDl: 144
      glucoseTargetRangeLowInMgPerDl: 90
      hardwareDescriptor: Redmi Note 8 Pro
      hardwareName: Xiaomi
      modelName: com.freestylelibre.app.ru
      osType: Android
      osVersion: "29"
      selectedCarbType: grams of carbs
      selectedLanguage: ru_RU
      selectedTimeFormat: 24hr
      uniqueIdentifier: ${LV_DEVICE_ID}
    domain: Libreview
    gatewayType: FSLibreLink.Android
    uom: mmol/L
nightscout:
  url: https://nscout2.don82.ru
`)
	if err := os.WriteFile(configPath, config, 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	settings := New()
	settings.ConfigPath = configPath
	if err := settings.LoadConfig(); err != nil {
		t.Fatalf("load config: %v", err)
	}

	got := settings.Libreview().ImportConfig.DevSettings
	if got.UniqueIdentifier != "device-123" {
		t.Errorf("uniqueIdentifier = %q, want device-123", got.UniqueIdentifier)
	}
	if got.FirmwareVersion != "2.8.2" {
		t.Errorf("firmwareVersion = %q, want 2.8.2", got.FirmwareVersion)
	}
	if got.HardwareDescriptor != "Redmi Note 8 Pro" {
		t.Errorf("hardwareDescriptor = %q, want Redmi Note 8 Pro", got.HardwareDescriptor)
	}
	if got.ModelName != "com.freestylelibre.app.ru" {
		t.Errorf("modelName = %q, want com.freestylelibre.app.ru", got.ModelName)
	}
	if got.GlucoseTargetRangeLowInMgPerDl != 90 {
		t.Errorf("glucoseTargetRangeLowInMgPerDl = %d, want 90", got.GlucoseTargetRangeLowInMgPerDl)
	}
	if got.GlucoseTargetRangeHighInMgPerDl != 144 {
		t.Errorf("glucoseTargetRangeHighInMgPerDl = %d, want 144", got.GlucoseTargetRangeHighInMgPerDl)
	}
}

func TestSaveConfigPersistsLoadedConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(configPath, []byte(`
nightscout:
  url: https://save.example
`), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	settings := New()
	settings.ConfigPath = configPath
	if err := settings.LoadConfig(); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if err := settings.SaveConfig(); err != nil {
		t.Fatalf("save config: %v", err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "https://save.example") {
		t.Errorf("saved config does not contain the loaded value:\n%s", data)
	}
}

func TestLoadDefaultConfigCanBeSaved(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")

	settings := New()
	settings.ConfigPath = configPath
	if err := settings.LoadDefaultConfig(); err != nil {
		t.Fatalf("load default config: %v", err)
	}

	if settings.Nightscout() == nil {
		t.Fatal("Nightscout() must not be nil after LoadDefaultConfig")
	}
	if settings.Libreview() == nil {
		t.Fatal("Libreview() must not be nil after LoadDefaultConfig")
	}
	if got := settings.Libreview().ImportConfig.APIEndpoint; got != "https://api.libreview.ru" {
		t.Errorf("apiEndpoint = %q, want https://api.libreview.ru", got)
	}

	if err := settings.SaveConfig(); err != nil {
		t.Fatalf("save config: %v", err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "api.libreview.ru") {
		t.Errorf("saved default config does not contain apiEndpoint:\n%s", data)
	}
	if !strings.Contains(string(data), "FSLibreLink.Android") {
		t.Errorf("saved default config does not contain gatewayType:\n%s", data)
	}
}

func TestSaveConfigRestrictsPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file mode bits are not meaningful on Windows")
	}

	configPath := filepath.Join(t.TempDir(), "config.yaml")

	settings := New()
	settings.ConfigPath = configPath
	if err := settings.LoadDefaultConfig(); err != nil {
		t.Fatalf("load default config: %v", err)
	}
	if err := settings.SaveConfig(); err != nil {
		t.Fatalf("save config: %v", err)
	}

	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Errorf("config permissions = %o, want 600", got)
	}
}

func TestHTTPTimeoutDefaultAndFlag(t *testing.T) {
	settings := New()
	if settings.HTTPTimeout != 60*time.Second {
		t.Fatalf("default HTTPTimeout = %v, want 1m", settings.HTTPTimeout)
	}

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	settings.AddCommonFlags(fs)

	if settings.HTTPTimeout != 60*time.Second {
		t.Errorf("HTTPTimeout after binding flags = %v, want 1m", settings.HTTPTimeout)
	}

	if err := fs.Set("http-timeout", "30s"); err != nil {
		t.Fatalf("set http-timeout: %v", err)
	}
	if settings.HTTPTimeout != 30*time.Second {
		t.Errorf("HTTPTimeout = %v, want 30s", settings.HTTPTimeout)
	}
}

func TestValidateHTTPTimeout(t *testing.T) {
	settings := New()
	if err := settings.Validate(); err != nil {
		t.Errorf("default settings must be valid: %v", err)
	}

	// A zero value is allowed when the flag was not set: the per-section
	// config or the package default is used instead.
	settings.HTTPTimeout = 0
	settings.SetHTTPTimeoutFlagChanged(false)
	if err := settings.Validate(); err != nil {
		t.Errorf("unset flag with zero value must be valid: %v", err)
	}

	settings.SetHTTPTimeoutFlagChanged(true)
	if err := settings.Validate(); err == nil {
		t.Error("explicitly set zero http-timeout must be rejected")
	}

	settings.HTTPTimeout = -time.Second
	if err := settings.Validate(); err == nil {
		t.Error("explicitly set negative http-timeout must be rejected")
	}
}

func TestPerSectionHTTPTimeout(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte(`
nightscout:
  url: https://ns.example
  httpTimeout: 90s
libreview:
  httpTimeout: 2m
`), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	settings := New()
	settings.ConfigPath = configPath
	if err := settings.LoadConfig(); err != nil {
		t.Fatalf("load config: %v", err)
	}

	if got := settings.NightscoutHTTPTimeout(); got != 90*time.Second {
		t.Errorf("nightscout timeout = %v, want 90s", got)
	}
	if got := settings.LibreviewHTTPTimeout(); got != 2*time.Minute {
		t.Errorf("libreview timeout = %v, want 2m", got)
	}

	// An explicitly set flag overrides both sections.
	settings.SetHTTPTimeoutFlagChanged(true)
	settings.HTTPTimeout = 30 * time.Second

	if got := settings.NightscoutHTTPTimeout(); got != 30*time.Second {
		t.Errorf("nightscout timeout with flag = %v, want 30s", got)
	}
	if got := settings.LibreviewHTTPTimeout(); got != 30*time.Second {
		t.Errorf("libreview timeout with flag = %v, want 30s", got)
	}
}

func TestHTTPTimeoutFallsBackToDefault(t *testing.T) {
	settings := New()
	if got := settings.NightscoutHTTPTimeout(); got != 60*time.Second {
		t.Errorf("nightscout timeout = %v, want 1m", got)
	}
	if got := settings.LibreviewHTTPTimeout(); got != 60*time.Second {
		t.Errorf("libreview timeout = %v, want 1m", got)
	}
}

func TestHTTPTimeoutEmptyUsesDefault(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name: "empty strings",
			content: `
nightscout:
  httpTimeout: ""
libreview:
  httpTimeout: ""
`,
		},
		{
			name: "whitespace only",
			content: `
nightscout:
  httpTimeout: "   "
libreview:
  httpTimeout: "   "
`,
		},
		{
			name: "missing keys",
			content: `
nightscout:
  url: https://example
libreview:
  auth:
    username: user@example.com
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(configPath, []byte(tt.content), 0644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			settings := New()
			settings.ConfigPath = configPath
			if err := settings.LoadConfig(); err != nil {
				t.Fatalf("load config: %v", err)
			}

			if got := settings.NightscoutHTTPTimeout(); got != 60*time.Second {
				t.Errorf("nightscout timeout = %v, want 1m", got)
			}
			if got := settings.LibreviewHTTPTimeout(); got != 60*time.Second {
				t.Errorf("libreview timeout = %v, want 1m", got)
			}
		})
	}
}

func TestHTTPTimeoutFromEnv(t *testing.T) {
	t.Setenv("NS_TIMEOUT", "45s")

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte(`
nightscout:
  httpTimeout: ${NS_TIMEOUT | 60s}
`), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	settings := New()
	settings.ConfigPath = configPath
	if err := settings.LoadConfig(); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if got := settings.NightscoutHTTPTimeout(); got != 45*time.Second {
		t.Errorf("nightscout timeout = %v, want 45s", got)
	}
}

func TestLoadConfigRejectsInvalidHTTPTimeout(t *testing.T) {
	for _, value := range []string{"-5s", "nonsense", "0s"} {
		t.Run(value, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			content := "nightscout:\n  httpTimeout: " + value + "\n"
			if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			settings := New()
			settings.ConfigPath = configPath
			if err := settings.LoadConfig(); err == nil {
				t.Errorf("LoadConfig() must reject httpTimeout=%q", value)
			}
		})
	}
}
