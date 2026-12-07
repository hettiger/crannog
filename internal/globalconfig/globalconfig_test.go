package globalconfig

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"empty", "", "10.231.0.0/16"},
		{"comment only", "# nothing\n", "10.231.0.0/16"},
		{"no pool", "network: {}\n", "10.231.0.0/16"},
		{"pool", "network:\n  pool: 192.168.200.0/24\n", "192.168.200.0/24"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Parse([]byte(tt.data))
			require.NoError(t, err)
			assert.Equal(t, netip.MustParsePrefix(tt.want), c.NetworkPool)
		})
	}
}

func TestParseRejects(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"unknown key", "networks:\n  pool: 10.0.0.0/16\n", "field networks not found"},
		{"unknown nested key", "network:\n  size: 29\n", "field size not found"},
		{"not a prefix", "network:\n  pool: 10.231.0.0\n", `network.pool: "10.231.0.0" is not`},
		{"public", "network:\n  pool: 8.8.0.0/16\n", `network.pool: "8.8.0.0/16" is not`},
		{"too small", "network:\n  pool: 10.231.0.0/30\n", "of at least a /29 (a prefix length of 29 or less"},
		{"host bits", "network:\n  pool: 10.231.0.1/16\n", "without host bits"},
		{"not YAML", "network: [\n", "yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.data))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestDefault(t *testing.T) {
	assert.Equal(t, DefaultPool, Default().NetworkPool)
}

// The template sets every default, written out.
func TestTemplate(t *testing.T) {
	c, err := Parse(Template())
	require.NoError(t, err)
	assert.Equal(t, Default(), c)
	assert.Contains(t, string(Template()), "  pool: 10.231.0.0/16\n")
	assert.Contains(t, string(Template()), "a /29 each")
}
