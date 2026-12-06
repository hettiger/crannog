// Package subnet picks the IPv4 subnets of crannogs' networks from the
// network pool (ADR 0036).
package subnet

import (
	"encoding/binary"
	"net/netip"
)

// Bits is the prefix length of a crannog's network: room for the gateway,
// the proxy and the crannog.
const Bits = 29

// size is the number of addresses in a subnet of Bits.
const size = 1 << (32 - Bits)

// private are the IPv4 ranges for private networks (RFC 1918), the only
// ones vmnet accepts for a network's subnet.
var private = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

// ValidPool reports whether pool can be a network pool: an IPv4 prefix
// without host bits, within one private range and with room for at least
// one subnet of Bits.
func ValidPool(pool netip.Prefix) bool {
	if !pool.IsValid() || !pool.Addr().Is4() || pool.Masked() != pool || pool.Bits() > Bits {
		return false
	}
	for _, p := range private {
		if p.Contains(pool.Addr()) && pool.Bits() >= p.Bits() {
			return true
		}
	}
	return false
}

// Free returns the first subnet of Bits in pool that overlaps none of used,
// and false if there is none. pool must be valid (ValidPool).
func Free(pool netip.Prefix, used []netip.Prefix) (netip.Prefix, bool) {
	first := pool.Addr().As4()
	start := binary.BigEndian.Uint32(first[:])
	count := uint64(1) << (Bits - pool.Bits())
	for i := range count {
		var a [4]byte
		binary.BigEndian.PutUint32(a[:], start+uint32(i*size))
		candidate := netip.PrefixFrom(netip.AddrFrom4(a), Bits)
		if !overlapsAny(candidate, used) {
			return candidate, true
		}
	}
	return netip.Prefix{}, false
}

// overlapsAny reports whether s overlaps any of used.
func overlapsAny(s netip.Prefix, used []netip.Prefix) bool {
	for _, u := range used {
		if u.IsValid() && s.Overlaps(u) {
			return true
		}
	}
	return false
}
