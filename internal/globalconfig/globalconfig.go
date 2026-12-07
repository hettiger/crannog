// Package globalconfig parses the global configuration,
// ~/.crannog/config.yml: settings of the user's Mac for all repositories
// (ADR 0023).
package globalconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/hettiger/crannog/internal/subnet"
)

// DefaultPool is the network pool without a global configuration or
// without network.pool in it (ADR 0036).
var DefaultPool = netip.MustParsePrefix("10.231.0.0/16")

// Config is the global configuration, with defaults for what it leaves
// out.
type Config struct {
	// NetworkPool is the range crannogs' networks get their subnets from.
	NetworkPool netip.Prefix
}

// Default returns the configuration of a config.yml that sets nothing.
func Default() *Config {
	return &Config{NetworkPool: DefaultPool}
}

// Template is the config.yml crannog creates when there is none.
func Template() []byte {
	return []byte(`# crannog's global configuration: settings of this Mac for all
# repositories. A key left out takes its default.
# https://github.com/hettiger/crannog/blob/main/docs/features/global-configuration.md

network:
  # Private IPv4 range the crannogs' networks get a /` + strconv.Itoa(subnet.Bits) + ` each from.
  pool: ` + DefaultPool.String() + `
`)
}

// file is the content of config.yml.
type file struct {
	Network struct {
		Pool string `yaml:"pool"`
	} `yaml:"network"`
}

// Parse parses and validates config.yml. Unknown keys are an error; keys
// left out take their defaults.
func Parse(data []byte) (*Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f file
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	c := Default()
	if f.Network.Pool != "" {
		pool, err := netip.ParsePrefix(f.Network.Pool)
		if err != nil || !subnet.ValidPool(pool) {
			return nil, fmt.Errorf("network.pool: %q is not a private IPv4 range in CIDR notation without host bits, of at least a /%d (a prefix length of %d or less, e.g. %s)",
				f.Network.Pool, subnet.Bits, subnet.Bits, DefaultPool)
		}
		c.NetworkPool = pool
	}
	return c, nil
}
