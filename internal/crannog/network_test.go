package crannog

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/testfs"
)

// Without a global configuration, the defaults apply; crannog does not
// create one.
func TestNetworkPoolWithoutAGlobalConfiguration(t *testing.T) {
	f := newFixture(t)
	pool, err := f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, "10.231.0.0/16", pool.String())
	assert.False(t, testfs.Exists(t, f.m.CrannogHome.Root, home.GlobalConfig))
}

func TestNetworkPool(t *testing.T) {
	f := newFixture(t)
	f.writeGlobalConfig("network:\n  pool: 192.168.200.0/24\n")
	pool, err := f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, "192.168.200.0/24", pool.String())

	f.writeGlobalConfig("network: {}\n")
	pool, err = f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, "10.231.0.0/16", pool.String(), "a key left out has its default")

	f.writeGlobalConfig("network:\n  pool: 8.8.0.0/16\n")
	_, err = f.m.networkPool()
	assert.EqualError(t, err, `network.pool: "8.8.0.0/16" is not a private IPv4 range in CIDR notation without host bits, of at least a /29 (a prefix length of 29 or less, e.g. 10.231.0.0/16); change it with crannog config set network.pool <value>, or return to the default with crannog config unset network.pool`)
}

// A file crannog cannot read is an error that names it.
func TestNetworkPoolWithABrokenFile(t *testing.T) {
	f := newFixture(t)
	f.writeGlobalConfig("network: [\n")
	_, err := f.m.networkPool()
	require.ErrorContains(t, err, "cannot read the global configuration "+f.m.CrannogHome.Abs(home.GlobalConfig)+": yaml:")
	assert.ErrorContains(t, err, "; deleting it returns all settings to their defaults")
}

// The global configuration is crannog's state: a symlink is not followed
// (ADR 0013), and not replaced.
func TestNetworkPoolRefusesASymlink(t *testing.T) {
	f := newFixture(t)
	testfs.WriteFile(t, f.m.CrannogHome.Root, "elsewhere.yml", "network:\n  pool: 192.168.200.0/24\n", 0o644)
	require.NoError(t, f.m.CrannogHome.Root.Symlink("elsewhere.yml", home.GlobalConfig))
	_, err := f.m.networkPool()
	assert.ErrorContains(t, err, f.m.CrannogHome.Abs(home.GlobalConfig)+" is not a regular file")
	assert.ErrorContains(t, f.m.SetConfig("network.pool", "10.0.0.0/8"), "is not a regular file")
	target, err := f.m.CrannogHome.Root.Readlink(home.GlobalConfig)
	require.NoError(t, err)
	assert.Equal(t, "elsewhere.yml", target)
}

func TestCreateNetworkSkipsUsedSubnets(t *testing.T) {
	f := newFixture(t)
	f.rt.networks["default"] = netip.MustParsePrefix("192.168.64.0/24")
	f.rt.networks["other"] = netip.MustParsePrefix("10.231.0.0/29")
	f.rt.networks["wide"] = netip.MustParsePrefix("10.231.0.16/28")
	f.rt.networks["no-subnet"] = netip.Prefix{}

	require.NoError(t, f.m.createNetwork("n1", netip.MustParsePrefix("10.231.0.0/16")))
	require.NoError(t, f.m.createNetwork("n2", netip.MustParsePrefix("10.231.0.0/16")))
	assert.Equal(t, []string{
		"network create n1 10.231.0.8/29",
		"network create n2 10.231.0.32/29",
	}, f.rt.calls)
}

func TestCreateNetworkWithAFullPool(t *testing.T) {
	f := newFixture(t)
	f.rt.networks["other"] = netip.MustParsePrefix("192.168.200.0/29")
	err := f.m.createNetwork("n", netip.MustParsePrefix("192.168.200.0/29"))
	require.ErrorContains(t, err, "the network pool 192.168.200.0/29 has no free /29 subnet left for network n")
	assert.ErrorContains(t, err, "crannog config set network.pool <range> sets a larger pool")
	assert.Empty(t, f.rt.calls)
}

// A network created between listing the networks and creating one, e.g.
// by a crannog built at the same time, takes the subnet: createNetwork
// tries the next free one.
func TestCreateNetworkRetriesASubnetTakenMeanwhile(t *testing.T) {
	f := newFixture(t)
	rivals := 0
	f.rt.createNetworkHook = func(_ context.Context, _ string, s netip.Prefix) error {
		if rivals < 2 {
			rivals++
			f.rt.networks[fmt.Sprintf("rival-%d", rivals)] = s
		}
		return nil
	}
	require.NoError(t, f.m.createNetwork("n", netip.MustParsePrefix("10.231.0.0/16")))
	assert.Equal(t, []string{
		"network create n 10.231.0.0/29",
		"network create n 10.231.0.8/29",
		"network create n 10.231.0.16/29",
	}, f.rt.calls)
	assert.Equal(t, netip.MustParsePrefix("10.231.0.16/29"), f.rt.networks["n"])
}

// The retries are bounded: a rival that always wins does not keep
// createNetwork going.
func TestCreateNetworkGivesUpAfterMaxAttempts(t *testing.T) {
	f := newFixture(t)
	f.rt.createNetworkHook = func(_ context.Context, name string, s netip.Prefix) error {
		f.rt.networks["rival-"+s.Addr().String()] = s
		return nil
	}
	err := f.m.createNetwork("n", netip.MustParsePrefix("10.231.0.0/16"))
	assert.ErrorContains(t, err, "overlaps an existing network")
	assert.Len(t, f.rt.calls, maxNetworkAttempts)
	assert.NotContains(t, f.rt.networks, "n")
}

// Other failures are not retried: no other network took the subnet.
func TestCreateNetworkDoesNotRetryOtherFailures(t *testing.T) {
	f := newFixture(t)
	f.rt.createNetworkHook = func(context.Context, string, netip.Prefix) error {
		return errors.New("vmnet said no")
	}
	err := f.m.createNetwork("n", netip.MustParsePrefix("10.231.0.0/16"))
	assert.EqualError(t, err, "vmnet said no")
	assert.Len(t, f.rt.calls, 1)
}

// A network command that hangs ends with the command timeout and says how
// to recover: Apple Containers keeps hanging until it is restarted.
func TestNetworkCommandsDeadline(t *testing.T) {
	for command, want := range map[string]string{
		"create": "creating network n timed out after 1m0s",
		"delete": "deleting network n timed out after 1m0s",
	} {
		t.Run(command, func(t *testing.T) {
			f := newFixture(t)
			f.m.Runtime = &hangingNetworkRuntime{fakeRuntime: f.rt}
			synctest.Test(t, func(t *testing.T) {
				started := time.Now()
				var err error
				if command == "create" {
					err = f.m.createNetwork("n", netip.MustParsePrefix("10.231.0.0/16"))
				} else {
					err = f.m.deleteNetwork("n")
				}
				require.ErrorIs(t, err, context.DeadlineExceeded)
				assert.ErrorContains(t, err, want)
				assert.ErrorContains(t, err, "restarted with container system stop and container system start")
				assert.Equal(t, commandTimeout, time.Since(started))
			})
		})
	}
}

// hangingNetworkRuntime hangs on creating and deleting networks until the
// context ends.
type hangingNetworkRuntime struct{ *fakeRuntime }

func (r *hangingNetworkRuntime) CreateNetwork(ctx context.Context, _ string, _ netip.Prefix) error {
	<-ctx.Done()
	return ctx.Err()
}

func (r *hangingNetworkRuntime) DeleteNetwork(ctx context.Context, _ string) error {
	<-ctx.Done()
	return ctx.Err()
}

// A broken global configuration stops the first checkout before the
// approval: nothing is asked, built or created, nothing is said to be
// removed, and no host directory stays behind.
func TestCheckoutReadsTheGlobalConfigurationFirst(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.target("main")
	writeSetup(t, f.dir, with(defaultSetup(t), "container/extra", "x"))
	f.prompt.terminal = true
	f.prompt.answer = true
	f.writeGlobalConfig("network:\n  pool: 10.231.0.0/30\n")

	_, err := f.m.Checkout("", []string{"true"})
	require.ErrorContains(t, err, "network.pool")
	assert.Empty(t, f.prompt.asked)
	assert.Empty(t, f.rt.calls)
	assert.NotContains(t, f.out.String(), "removing what was created")
	exists, err := tg.dir.exists()
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestCheckoutUsesTheNetworkPool(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.target("main")
	f.redirectURL(tg)
	f.writeGlobalConfig("network:\n  pool: 192.168.200.0/24\n")
	_, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Equal(t, []string{"network create " + tg.names.Network + " 192.168.200.0/29"}, f.rt.callsWith("network create"))
}

// A broken global configuration stops a rebuild that has to create the
// network again before the image is built: sessions and containers stay.
func TestRebuildReadsTheGlobalConfigurationBeforeTheBuild(t *testing.T) {
	f := newFixture(t)
	s := defaultSetup(t)
	tg := f.existing("main", s)
	delete(f.rt.networks, tg.names.Network)
	f.rt.calls = nil
	f.writeGlobalConfig("network:\n  pool: 10.231.0.0/30\n")

	_, err := f.m.ensureRunning(tg, presetSource(t, with(s, "container/extra", "x")))
	require.ErrorContains(t, err, "network.pool")
	assert.Empty(t, withoutExec(f.rt.calls))
	assert.Contains(t, f.rt.containers, tg.names.Container)
	assert.Contains(t, f.rt.containers, tg.names.Proxy)
}

// A rebuild that keeps the network does not read the global configuration.
func TestRebuildWithTheNetworkIgnoresTheGlobalConfiguration(t *testing.T) {
	f := newFixture(t)
	s := defaultSetup(t)
	tg := f.existing("main", s)
	f.writeGlobalConfig("network:\n  pool: 10.231.0.0/30\n")

	_, err := f.m.ensureRunning(tg, presetSource(t, with(s, "container/extra", "x")))
	require.NoError(t, err, f.out.String())
	assert.Empty(t, f.rt.callsWith("network create"))
}
