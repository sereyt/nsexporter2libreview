package env

import (
	"fmt"

	"io"
	"os"
	"strings"
	"time"

	"github.com/blutz1982/go-nsexporter-libreview/pkg/libreview"
	"github.com/blutz1982/go-nsexporter-libreview/pkg/nightscout"
	"github.com/blutz1982/go-nsexporter-libreview/pkg/printer"
	"github.com/gookit/config/v2"
	"github.com/gookit/config/v2/yaml"
	"github.com/spf13/pflag"
)

const DefaultConfigYaml string = `
libreview:
  auth:
    password: ""
    username: ""
  httpTimeout: 60s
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
      uniqueIdentifier: ""
    domain: Libreview
    gatewayType: FSLibreLink.Android
    uom: mmol/L
nightscout:
  apiToken: ""
  apiSecret: ""
  httpTimeout: 60s
  url: ""
`

const (
	defaultTSLayout    = "2006-01-02"
	defaultHTTPTimeout = 60 * time.Second
)

type file struct {
	Nightscout *nightscout.Config `yaml:"nightscout"`
	Libreview  *libreview.Config  `yaml:"libreview"`
}

type EnvSettings struct {
	appName    string
	ConfigPath string
	Debug      bool
	Timezone   string
	// HTTPTimeout is the --http-timeout flag value. Use NightscoutHTTPTimeout
	// or LibreviewHTTPTimeout to get the effective per-section value.
	HTTPTimeout        time.Duration
	httpTimeoutFlagSet bool
	nsHTTPTimeout      time.Duration
	lvHTTPTimeout      time.Duration
	config             *file
	cfg                *config.Config
	listFlags          *ListFlags
}

type ListFlags struct {
	tsLayout   string
	fromDate   string
	dateOffset string
	toDate     string
	count      int
	printer    string
}

var defaultEnv *EnvSettings

var Default = New()

func New() *EnvSettings {
	env := &EnvSettings{
		ConfigPath:  "config.yaml",
		Debug:       false,
		Timezone:    "",
		HTTPTimeout: defaultHTTPTimeout,
		listFlags: &ListFlags{
			tsLayout: defaultTSLayout,
			count:    nightscout.MaxEnties,
			printer:  printer.YAMLPrinter,
		},
	}
	return env
}

// AddFlags binds flags to the given flagset.
func (s *EnvSettings) AddCommonFlags(fs *pflag.FlagSet) {
	fs.StringVarP(&s.ConfigPath, "config", "c", s.ConfigPath, "path to config")
	fs.BoolVarP(&s.Debug, "debug", "d", s.Debug, "toggle debug")
	fs.StringVar(&s.Timezone, "timezone", s.Timezone, "override timezone")
	fs.DurationVar(&s.HTTPTimeout, "http-timeout", s.HTTPTimeout, "HTTP request timeout (e.g. 30s, 2m)")
}

// Validate checks settings that cannot be enforced by flag defaults.
func (s *EnvSettings) Validate() error {
	if s.httpTimeoutFlagSet && s.HTTPTimeout <= 0 {
		return fmt.Errorf("http-timeout must be greater than 0, got %s", s.HTTPTimeout)
	}
	return nil
}

// SetHTTPTimeoutFlagChanged records whether --http-timeout was explicitly set.
func (s *EnvSettings) SetHTTPTimeoutFlagChanged(changed bool) {
	s.httpTimeoutFlagSet = changed
}

// NightscoutHTTPTimeout resolves the Nightscout timeout:
// explicit --http-timeout > nightscout.httpTimeout > package default.
func (s *EnvSettings) NightscoutHTTPTimeout() time.Duration {
	return s.resolveHTTPTimeout(s.nsHTTPTimeout)
}

// LibreviewHTTPTimeout resolves the LibreView timeout:
// explicit --http-timeout > libreview.httpTimeout > package default.
func (s *EnvSettings) LibreviewHTTPTimeout() time.Duration {
	return s.resolveHTTPTimeout(s.lvHTTPTimeout)
}

func (s *EnvSettings) resolveHTTPTimeout(section time.Duration) time.Duration {
	if s.httpTimeoutFlagSet {
		return s.HTTPTimeout
	}
	if section > 0 {
		return section
	}
	return defaultHTTPTimeout
}

func (s *EnvSettings) AddListFlags(fs *pflag.FlagSet) {
	fs.StringVar(&s.listFlags.tsLayout, "ts-layout", s.listFlags.tsLayout, "Timestamp layout for --date-from and --date-to flags. More https://go.dev/src/time/format.go")
	fs.StringVar(&s.listFlags.fromDate, "date-from", "", "Start of sampling period")
	fs.StringVar(&s.listFlags.dateOffset, "date-offset", "", "Start of sampling period with current time offset. Set in duration (e.g. 24h or 72h30m). Ignore --date-from and --date-to flags")
	fs.StringVar(&s.listFlags.toDate, "date-to", "", "End of sampling period")
	fs.IntVar(&s.listFlags.count, "max-count", s.listFlags.count, "nightscout max count entries per API request")
	fs.StringVarP(&s.listFlags.printer, "output", "o", s.listFlags.printer, "output (json or yaml)")
}

func (s *EnvSettings) DateRange() (fromDate, toDate time.Time, err error) {
	return getDateRange(s.listFlags)
}

func (s *EnvSettings) NightscoutMaxEnties() int {
	return s.listFlags.count
}

func (s *EnvSettings) OutFormat() string {
	return s.listFlags.printer
}

func envOr(name, def string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return def
}

// NewConfig returns an isolated config instance with the YAML driver and
// environment variable expansion enabled. The package-level config.Default()
// singleton should not be used by application code.
func NewConfig() *config.Config {
	return config.NewEmpty("nsexport").WithDriver(yaml.Driver).WithOptions(config.ParseEnv)
}

func (s *EnvSettings) LoadConfig() error {
	f := new(file)

	cfg := NewConfig()

	if err := cfg.LoadFiles(s.ConfigPath); err != nil {
		return err
	}

	if err := cfg.Decode(f); err != nil {
		return err
	}

	if err := s.setConfig(f, cfg); err != nil {
		return err
	}

	return nil

}

// parseHTTPTimeoutConfig parses an optional duration string from config.
func parseHTTPTimeoutConfig(value, key string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}

	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be greater than 0, got %s", key, value)
	}

	return d, nil
}

// setConfig stores both the raw gookit config and its typed representation,
// ensuring the accessors (Nightscout/Libreview) never see a nil value.
func (s *EnvSettings) setConfig(f *file, cfg *config.Config) error {
	if f.Nightscout == nil {
		f.Nightscout = new(nightscout.Config)
	}

	if f.Libreview == nil {
		f.Libreview = new(libreview.Config)
	}

	nsTimeout, err := parseHTTPTimeoutConfig(f.Nightscout.HTTPTimeout, "nightscout.httpTimeout")
	if err != nil {
		return err
	}

	lvTimeout, err := parseHTTPTimeoutConfig(f.Libreview.HTTPTimeout, "libreview.httpTimeout")
	if err != nil {
		return err
	}

	s.nsHTTPTimeout = nsTimeout
	s.lvHTTPTimeout = lvTimeout
	s.config = f
	s.cfg = cfg

	return nil
}

// SaveConfig dumps the currently loaded (or default) config back to ConfigPath.
func (s *EnvSettings) SaveConfig() error {
	if s.cfg == nil {
		if err := s.LoadConfig(); err != nil {
			return err
		}
	}
	return SaveConfigFile(s.cfg, s.ConfigPath)
}

// SaveConfigFile writes cfg to path and restricts the file permissions because
// the config may contain credentials. gookit creates files with 0777 by default.
func SaveConfigFile(cfg *config.Config, path string) error {
	if err := cfg.DumpToFile(path, config.Yaml); err != nil {
		return err
	}
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	return nil
}

// DumpConfig writes the currently loaded config in YAML format.
func (s *EnvSettings) DumpConfig(w io.Writer) error {
	if s.cfg == nil {
		if err := s.LoadConfig(); err != nil {
			return err
		}
	}
	_, err := s.cfg.DumpTo(w, config.Yaml)
	return err
}

// LoadDefaultConfig loads the built-in default config into the session.
func (s *EnvSettings) LoadDefaultConfig() error {
	cfg := NewConfig()
	if err := cfg.LoadStrings(config.Yaml, DefaultConfigYaml); err != nil {
		return err
	}

	f := new(file)
	if err := cfg.Decode(f); err != nil {
		return err
	}

	if err := s.setConfig(f, cfg); err != nil {
		return err
	}

	return nil
}

func (s *EnvSettings) AppName() string {
	return s.appName
}

func (s *EnvSettings) SetAppName(name string) {
	s.appName = name
}

func (s *EnvSettings) Nightscout() *nightscout.Config {
	return s.config.Nightscout
}

func (s *EnvSettings) Libreview() *libreview.Config {
	return s.config.Libreview
}

func (s *EnvSettings) SetNightscout(cfg *nightscout.Config) {
	s.config.Nightscout = cfg
}

func getDateRange(f *ListFlags) (fromDate, toDate time.Time, err error) {

	var (
		duration time.Duration
	)

	fromDateStr := f.fromDate
	toDateStr := f.toDate

	if len(f.dateOffset) > 0 {
		fromDateStr = ""
		toDateStr = ""
		duration, err = time.ParseDuration(f.dateOffset)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
	}

	if len(fromDateStr) == 0 {
		now := time.Now().Local()
		if len(f.dateOffset) > 0 {
			fromDate = now.Add(-duration)
		} else {
			fromDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
		}
	} else {
		fromDate, err = time.ParseInLocation(f.tsLayout, fromDateStr, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
	}

	if len(toDateStr) == 0 {
		toDate = time.Now().Local()
	} else {
		toDate, err = time.ParseInLocation(f.tsLayout, toDateStr, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
	}

	return

}
