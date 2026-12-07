package globalconfig

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parse(t *testing.T, data string) *File {
	t.Helper()
	f, err := Parse([]byte(data))
	require.NoError(t, err)
	return f
}

func marshal(t *testing.T, f *File) string {
	t.Helper()
	data, err := f.Marshal()
	require.NoError(t, err)
	return string(data)
}

func TestConfig(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"empty", "", "10.231.0.0/16"},
		{"comment only", "# nothing\n", "10.231.0.0/16"},
		{"no pool", "network: {}\n", "10.231.0.0/16"},
		{"network without a value", "network:\n", "10.231.0.0/16"},
		{"pool without a value", "network:\n  pool:\n", "10.231.0.0/16"},
		{"pool", "network:\n  pool: 192.168.200.0/24\n", "192.168.200.0/24"},
		{"unknown keys are ignored", "network:\n  pool: 192.168.200.0/24\n  size: 28\nfuture: {x: 1}\n", "192.168.200.0/24"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := parse(t, tt.data).Config()
			require.NoError(t, err)
			assert.Equal(t, netip.MustParsePrefix(tt.want), c.NetworkPool)
		})
	}
}

// The structure of the known keys is checked when parsing.
func TestParseRejects(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"not YAML", "network: [\n", "yaml"},
		{"not a mapping", "- network\n", "cannot unmarshal"},
		{"network not a mapping", "network: 10.231.0.0/16\n", "network is not a mapping"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.data))
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

// An invalid value is an error of its key, not of the file: it can still
// be set and unset.
func TestInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"not a prefix", "network:\n  pool: 10.231.0.0\n", `network.pool: "10.231.0.0" is not`},
		{"public", "network:\n  pool: 8.8.0.0/16\n", `network.pool: "8.8.0.0/16" is not`},
		{"too small", "network:\n  pool: 10.231.0.0/30\n", "of at least a /29 (a prefix length of 29 or less"},
		{"host bits", "network:\n  pool: 10.231.0.1/16\n", "without host bits"},
		{"not a string", "network:\n  pool: [1]\n", "network.pool: [1] is not a string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := parse(t, tt.data)
			_, err := f.Config()
			assert.ErrorContains(t, err, tt.want)
			var invalid *InvalidError
			require.ErrorAs(t, err, &invalid)
			assert.Equal(t, NetworkPool.Name, invalid.Key.Name)
			_, err = f.Settings()
			assert.ErrorAs(t, err, &invalid)

			assert.True(t, f.Unset(NetworkPool))
			_, err = f.Config()
			assert.NoError(t, err)
		})
	}
}

func TestCheck(t *testing.T) {
	v, err := NetworkPool.Check("192.168.200.0/24")
	require.NoError(t, err)
	assert.Equal(t, "192.168.200.0/24", v)
	_, err = NetworkPool.Check("10.231.0.1/16")
	assert.ErrorContains(t, err, `"10.231.0.1/16" is not a private IPv4 range`)
}

func TestLookup(t *testing.T) {
	k, err := Lookup("network.pool")
	require.NoError(t, err)
	assert.Equal(t, NetworkPool.Name, k.Name)
	_, err = Lookup("network")
	assert.EqualError(t, err, `"network" is no key of the global configuration; the keys are network.pool`)
}

func TestSettings(t *testing.T) {
	s, err := parse(t, "").Settings()
	require.NoError(t, err)
	require.Len(t, s, len(Keys))
	assert.Equal(t, "10.231.0.0/16", s[0].Value)
	assert.True(t, s[0].Default)

	s, err = parse(t, "network:\n  pool: 10.231.0.0/16\n").Settings()
	require.NoError(t, err)
	assert.Equal(t, "10.231.0.0/16", s[0].Value)
	assert.False(t, s[0].Default, "set to the default is still set")
}

func TestSet(t *testing.T) {
	f := parse(t, "")
	assert.False(t, f.IsSet(NetworkPool))
	f.Set(NetworkPool, "192.168.200.0/24")
	assert.True(t, f.IsSet(NetworkPool))
	assert.Equal(t, "network:\n  pool: 192.168.200.0/24\n", marshal(t, f))

	f = parse(t, "network:\n  pool:\n")
	f.Set(NetworkPool, "192.168.200.0/24")
	assert.Equal(t, "network:\n  pool: 192.168.200.0/24\n", marshal(t, f))

	f = parse(t, "network:\n")
	f.Set(NetworkPool, "192.168.200.0/24")
	assert.Equal(t, "network:\n  pool: 192.168.200.0/24\n", marshal(t, f))
}

func TestUnset(t *testing.T) {
	f := parse(t, "network:\n  pool: 192.168.200.0/24\n")
	assert.True(t, f.Unset(NetworkPool))
	assert.False(t, f.IsSet(NetworkPool))
	assert.Empty(t, marshal(t, f), "nothing left, an empty file")
	assert.False(t, f.Unset(NetworkPool), "not set")
}

// Keys this version does not know, e.g. of a newer one, stay.
func TestUnknownKeysStay(t *testing.T) {
	f := parse(t, "future: 1\nnetwork:\n  pool: 192.168.200.0/24\n  size: 28\n")
	f.Set(NetworkPool, "10.0.0.0/8")
	assert.Equal(t, "future: 1\nnetwork:\n  pool: 10.0.0.0/8\n  size: 28\n", marshal(t, f))
	f.Unset(NetworkPool)
	assert.Equal(t, "future: 1\nnetwork:\n  size: 28\n", marshal(t, f))
}

func TestNames(t *testing.T) {
	assert.Equal(t, []string{"network.pool"}, Names())
	for _, k := range Keys {
		v, err := k.Check(k.Default)
		require.NoError(t, err, k.Name)
		assert.Equal(t, k.Default, v, "the default is valid and canonical")
	}
}
