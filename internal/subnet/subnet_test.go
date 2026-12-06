package subnet

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidPool(t *testing.T) {
	tests := []struct {
		pool string
		want bool
	}{
		{"10.231.0.0/16", true},
		{"10.0.0.0/8", true},
		{"172.16.0.0/12", true},
		{"192.168.200.0/24", true},
		{"10.231.10.0/29", true},
		{"10.231.10.0/30", false},      // smaller than one subnet
		{"10.231.0.1/16", false},       // host bits set
		{"8.8.0.0/16", false},          // not private
		{"172.32.0.0/16", false},       // just outside 172.16.0.0/12
		{"192.0.0.0/8", false},         // larger than 192.168.0.0/16
		{"fd00::/64", false},           // IPv6
		{"::ffff:10.0.0.0/104", false}, // IPv4-mapped IPv6
	}
	for _, tt := range tests {
		t.Run(tt.pool, func(t *testing.T) {
			assert.Equal(t, tt.want, ValidPool(netip.MustParsePrefix(tt.pool)))
		})
	}
	assert.False(t, ValidPool(netip.Prefix{}))
}

func TestFree(t *testing.T) {
	pool := netip.MustParsePrefix("10.231.0.0/16")
	p := netip.MustParsePrefix
	tests := []struct {
		name string
		used []netip.Prefix
		want string
	}{
		{"empty", nil, "10.231.0.0/29"},
		{"unrelated", []netip.Prefix{p("192.168.64.0/24"), p("192.168.128.0/24")}, "10.231.0.0/29"},
		{"first taken", []netip.Prefix{p("10.231.0.0/29")}, "10.231.0.8/29"},
		{"gap", []netip.Prefix{p("10.231.0.0/29"), p("10.231.0.16/29")}, "10.231.0.8/29"},
		{"larger network", []netip.Prefix{p("10.231.0.0/24")}, "10.231.1.0/29"},
		{"enclosing network", []netip.Prefix{p("10.0.0.0/8")}, ""},
		{"invalid entries ignored", []netip.Prefix{{}}, "10.231.0.0/29"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Free(pool, tt.used)
			if tt.want == "" {
				assert.False(t, ok)
				return
			}
			assert.True(t, ok)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

func TestFreeExhaustsSmallPool(t *testing.T) {
	pool := netip.MustParsePrefix("192.168.200.0/28")
	a, ok := Free(pool, nil)
	assert.True(t, ok)
	b, ok := Free(pool, []netip.Prefix{a})
	assert.True(t, ok)
	assert.Equal(t, "192.168.200.8/29", b.String())
	_, ok = Free(pool, []netip.Prefix{a, b})
	assert.False(t, ok)
}

func TestFreeLastSubnetOfTopRange(t *testing.T) {
	// The last subnet of the address space does not wrap around.
	pool := netip.MustParsePrefix("192.168.255.240/28")
	got, ok := Free(pool, []netip.Prefix{netip.MustParsePrefix("192.168.255.240/29")})
	assert.True(t, ok)
	assert.Equal(t, "192.168.255.248/29", got.String())
}
