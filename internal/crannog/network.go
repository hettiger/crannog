package crannog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"slices"

	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/subnet"
)

// maxNetworkAttempts bounds how often createNetwork picks another subnet
// because another network took the one it picked in the meantime.
const maxNetworkAttempts = 5

// globalConfig reads the global configuration. Opening the crannog home
// created it; if it was deleted since, the defaults apply. It must be a
// regular file, never a symlink (ADR 0013).
func (m *Manager) globalConfig() (*globalconfig.Config, error) {
	file := m.CrannogHome.Abs(home.GlobalConfig)
	info, err := m.CrannogHome.Root.Lstat(home.GlobalConfig)
	if errors.Is(err, fs.ErrNotExist) {
		return globalconfig.Default(), nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", file)
	}
	data, err := m.CrannogHome.Root.ReadFile(home.GlobalConfig)
	if err != nil {
		return nil, err
	}
	c, err := globalconfig.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return c, nil
}

// networkPool returns the network pool of the global configuration.
func (m *Manager) networkPool() (netip.Prefix, error) {
	c, err := m.globalConfig()
	if err != nil {
		return netip.Prefix{}, err
	}
	return c.NetworkPool, nil
}

// createNetwork creates a crannog's network with the first subnet of the
// network pool that overlaps no other network (ADR 0036). The runtime
// refuses a subnet that overlaps another network's: if another network
// took the subnet meanwhile, e.g. one of a crannog built at the same time,
// it tries the next free one.
func (m *Manager) createNetwork(name string, pool netip.Prefix) error {
	networks, err := bounded(m.Runtime.Networks)
	if err != nil {
		return err
	}
	for attempt := 1; ; attempt++ {
		s, ok := subnet.Free(pool, subnets(networks))
		if !ok {
			return fmt.Errorf("the network pool %s has no free /%d subnet left for network %s; crannog destroy removes crannogs no longer needed, or set a larger network.pool in %s",
				pool, subnet.Bits, name, m.CrannogHome.Abs(home.GlobalConfig))
		}
		err := networkCommand("creating network "+name, func(ctx context.Context) error {
			return m.Runtime.CreateNetwork(ctx, name, s)
		})
		if err == nil || errors.Is(err, context.DeadlineExceeded) || attempt == maxNetworkAttempts {
			return err
		}
		after, lerr := bounded(m.Runtime.Networks)
		if lerr != nil || !takenByAnother(after, name, s) {
			return err
		}
		networks = after
	}
}

// deleteNetwork deletes a crannog's network.
func (m *Manager) deleteNetwork(name string) error {
	return networkCommand("deleting network "+name, func(ctx context.Context) error {
		return m.Runtime.DeleteNetwork(ctx, name)
	})
}

// networkCommand runs a network command of the runtime, bounded. Apple
// Containers hangs on network commands once one of them got stuck, and
// until it is restarted (ADR 0036), so a timeout says how to restart it.
func networkCommand(what string, f func(context.Context) error) error {
	_, err := bounded(func(ctx context.Context) (struct{}, error) { return struct{}{}, f(ctx) })
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s timed out after %s; Apple Containers stopped answering and does not handle network commands until it is restarted with container system stop and container system start: %w",
			what, commandTimeout, err)
	}
	return err
}

// subnets returns the subnets the runtime reports for networks.
func subnets(networks []runtime.Network) []netip.Prefix {
	var out []netip.Prefix
	for _, n := range networks {
		if n.IPv4Subnet.IsValid() {
			out = append(out, n.IPv4Subnet)
		}
	}
	return out
}

// takenByAnother reports whether a network other than name overlaps s.
func takenByAnother(networks []runtime.Network, name string, s netip.Prefix) bool {
	return slices.ContainsFunc(networks, func(n runtime.Network) bool {
		return n.Name != name && n.IPv4Subnet.IsValid() && n.IPv4Subnet.Overlaps(s)
	})
}

// hasNetwork reports whether networks holds one named name.
func hasNetwork(networks []runtime.Network, name string) bool {
	return slices.ContainsFunc(networks, func(n runtime.Network) bool { return n.Name == name })
}
