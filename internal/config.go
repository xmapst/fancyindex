package internal

import (
	"errors"
	"fmt"
	"io"
	"os"

	"go.yaml.in/yaml/v3"

	"github.com/xmapst/fancyindex"
)

// Config holds the server settings loaded from a YAML file.
type Config struct {
	Listen string                `yaml:"listen"`
	Mounts []fancyindex.Mount    `yaml:"mounts"`
	Auth   fancyindex.AuthConfig `yaml:"auth"`
}

// Load reads and validates the configuration file.
func (conf *Config) Load(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	loaded := Config{Listen: ":8080"}
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&loaded); err != nil {
		// YAML decoder errors can include scalar values, including passwords.
		return fmt.Errorf("invalid configuration in %q; check YAML syntax, field names, and value types", filename)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return fmt.Errorf("configuration in %q must contain exactly one YAML document", filename)
	}
	if loaded.Listen == "" {
		return errors.New("listen must be a non-empty address")
	}
	if len(loaded.Mounts) == 0 {
		return errors.New("mounts must contain at least one directory")
	}
	*conf = loaded
	return nil
}
