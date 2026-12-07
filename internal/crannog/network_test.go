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

	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/testfs"
)

// writeGlobalConfig writes ~/.crannog/config.yml.
func (f *fixture) writeGlobalConfig(content string) {
	testfs.WriteFile(f.t, f.m.CrannogHome.Root, home.GlobalConfig, content, 0o644)
}

func (f *fixture) readGlobalConfig() string {
	data, err := f.m.CrannogHome.Root.ReadFile(home.GlobalConfig)
	require.NoError(f.t, err)
	return string(data)
}

// crannog creates the global configuration when it first needs it, and
// never changes an existing one.
func TestGlobalConfigIsCreatedWhenNeeded(t *testing.T) {
	f := newFixture(t)
	_, err := f.m.List()
	require.NoError(t, err)
	assert.False(t, testfs.Exists(t, f.m.CrannogHome.Root, home.GlobalConfig), "not needed, not created")

	pool, err := f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, "10.231.0.0/16", pool.String())
	assert.Equal(t, string(globalconfig.Template()), f.readGlobalConfig(), "created with the defaults")

	f.writeGlobalConfig("network:\n  pool: 192.168.200.0/24\n")
	pool, err = f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, "192.168.200.0/24", pool.String())
	assert.Equal(t, "network:\n  pool: 192.168.200.0/24\n", f.readGlobalConfig(), "an edited file stays")

	require.NoError(t, f.m.CrannogHome.Root.Remove(home.GlobalConfig))
	_, err = f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, string(globalconfig.Template()), f.readGlobalConfig(), "a deleted file is created again")
}

func TestNetworkPool(t *testing.T) {
	f := newFixture(t)
	f.writeGlobalConfig("network: {}\n")
	pool, err := f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, "10.231.0.0/16", pool.String(), "a key left out takes its default")

	f.writeGlobalConfig("network:\n  pool: 8.8.0.0/16\n")
	_, err = f.m.networkPool()
	assert.ErrorContains(t, err, f.m.CrannogHome.Abs(home.GlobalConfig)+": network.pool")
}

// The global configuration is crannog's state: a symlink is not followed
// (ADR 0013), and not replaced.
func TestNetworkPoolRefusesASymlink(t *testing.T) {
	f := newFixture(t)
	testfs.WriteFile(t, f.m.CrannogHome.Root, "elsewhere.yml", "network:\n  pool: 192.168.200.0/24\n", 0o644)
	require.NoError(t, f.m.CrannogHome.Root.Symlink("elsewhere.yml", home.GlobalConfig))
	_, err := f.m.networkPool()
	assert.ErrorContains(t, err, "is not a regular file")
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
	assert.ErrorContains(t, err, "network.pool in "+f.m.CrannogHome.Abs(home.GlobalConfig))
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

// A broken global configuration stops checkout before the image is built.
func TestCheckoutReadsTheGlobalConfigurationBeforeTheBuild(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	f.writeGlobalConfig("network:\n  pool: 10.231.0.0/30\n")
	_, err := f.m.Checkout("", []string{"true"})
	require.ErrorContains(t, err, "network.pool")
	assert.Empty(t, f.rt.callsWith("build"))
	assert.Empty(t, f.rt.networks)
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
