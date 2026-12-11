package nightscout

type Config struct {
	URL       string `yaml:"url"`
	APIToken  string `yaml:"apiToken"`
	APISecret string `yaml:"apiSecret"`
	// HTTPTimeout is the YAML duration string (for example "60s") parsed by
	// pkg/env. The effective value is passed to the client constructors.
	HTTPTimeout string `yaml:"httpTimeout"`
}
