package crannog

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/runtime"
)

// crannog open https and http open the server at the address of a running
// crannog in the browser, only if something answers on its port.
func TestOpenWeb(t *testing.T) {
	f := newFixture(t)
	assert.EqualError(t, f.m.Open("", HTTPS, 0), "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	assert.EqualError(t, f.m.Open("", HTTPS, 0), "the crannog of main is not running; start it with: crannog checkout -d main")
	assert.Empty(t, f.rt.callsWith("start"), "never starts a crannog")

	f.rt.containers[tg.names.Container].State = runtime.StateRunning
	ip := f.rt.containers[tg.names.Container].IPv4On(tg.names.Network)
	require.NotEmpty(t, ip)
	assert.EqualError(t, f.m.Open("", HTTPS, 0), "nothing answers on https://"+ip)
	assert.EqualError(t, f.m.Open("", HTTP, 8080), "nothing answers on http://"+ip+":8080")
	assert.Empty(t, f.opener.opened)
	assert.Empty(t, f.out.String())

	f.tcp.answers = true
	require.NoError(t, f.m.Open("main", HTTPS, 0))
	require.NoError(t, f.m.Open("main", HTTP, 0))
	require.NoError(t, f.m.Open("main", HTTPS, 8080))
	urls := []string{"https://" + ip, "http://" + ip, "https://" + ip + ":8080"}
	assert.Equal(t, urls, f.opener.opened)
	a := netip.MustParseAddr(ip)
	assert.Equal(t, []netip.AddrPort{
		netip.AddrPortFrom(a, 443), netip.AddrPortFrom(a, 8080),
		netip.AddrPortFrom(a, 443), netip.AddrPortFrom(a, 80), netip.AddrPortFrom(a, 8080),
	}, f.tcp.checked, "the default port of the scheme")
	assert.Equal(t, "✓ Opened "+urls[0]+" in your browser\n"+
		"✓ Opened "+urls[1]+" in your browser\n"+
		"✓ Opened "+urls[2]+" in your browser\n", f.out.String())
}

// crannog open mysql and postgres open the database server at the address
// of a running crannog in a database client, only if something answers on
// its port.
func TestOpenDatabase(t *testing.T) {
	f := newFixture(t)
	assert.EqualError(t, f.m.Open("", MySQL, 0), "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	assert.EqualError(t, f.m.Open("", Postgres, 0), "the crannog of main is not running; start it with: crannog checkout -d main")
	assert.Empty(t, f.rt.callsWith("start"), "never starts a crannog")

	f.rt.containers[tg.names.Container].State = runtime.StateRunning
	ip := f.rt.containers[tg.names.Container].IPv4On(tg.names.Network)
	require.NotEmpty(t, ip)
	assert.EqualError(t, f.m.Open("", MySQL, 0), "nothing answers on mysql://root@"+ip+":3306")
	assert.EqualError(t, f.m.Open("", Postgres, 5433), "nothing answers on postgres://postgres@"+ip+":5433")
	assert.Empty(t, f.opener.opened)

	f.tcp.answers = true
	require.NoError(t, f.m.Open("main", MySQL, 0))
	require.NoError(t, f.m.Open("main", Postgres, 0))
	require.NoError(t, f.m.Open("main", MySQL, 3307))
	urls := []string{"mysql://root@" + ip + ":3306", "postgres://postgres@" + ip + ":5432", "mysql://root@" + ip + ":3307"}
	assert.Equal(t, urls, f.opener.opened)
	a := netip.MustParseAddr(ip)
	assert.Equal(t, []netip.AddrPort{
		netip.AddrPortFrom(a, 3306), netip.AddrPortFrom(a, 5433),
		netip.AddrPortFrom(a, 3306), netip.AddrPortFrom(a, 5432), netip.AddrPortFrom(a, 3307),
	}, f.tcp.checked, "the default port of the database")
	assert.Equal(t, "✓ Opened "+urls[0]+" in your database client\n"+
		"✓ Opened "+urls[1]+" in your database client\n"+
		"✓ Opened "+urls[2]+" in your database client\n", f.out.String())
}

// crannog open zed opens the repository in a running crannog in Zed, after
// the same checks as crannog ssh.
func TestOpenZed(t *testing.T) {
	f := newFixture(t)
	assert.EqualError(t, f.m.Open("", Zed, 0), "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	assert.EqualError(t, f.m.Open("", Zed, 0), "the crannog of main is not running; start it with: crannog checkout -d main")

	f.rt.containers[tg.names.Container].State = runtime.StateRunning
	assert.ErrorContains(t, f.m.Open("", Zed, 0), "SSH to the crannog of main is not prepared")
	require.NoError(t, f.m.prepareSSH(tg))
	assert.ErrorContains(t, f.m.Open("", Zed, 0), "Include ~/.crannog/ssh/config", "without the Include")
	assert.Empty(t, f.opener.opened)

	f.ssh.config["proxycommand"] = []string{"/usr/local/bin/crannog ssh-proxy --container-cli /usr/local/bin/container " + f.m.Repo.ID + " " + tg.names.Slug}
	require.NoError(t, f.m.Open("main", Zed, 0))
	assert.Equal(t, []string{"zed " + tg.names.Container + " " + f.m.Repo.PathInCrannog()}, f.opener.opened)
	assert.Empty(t, f.tcp.checked, "no server check for Zed")
	assert.Equal(t, "✓ Opened zed://ssh/"+tg.names.Container+f.m.Repo.PathInCrannog()+" in Zed\n", f.out.String())

	assert.EqualError(t, f.m.Open("", Zed, 22), "zed has no port")
}

// crannog url returns the URL of a scheme, needing only what it is built
// from: a server's the running crannog's address, zed's the crannog. It
// checks no port and no SSH config, and opens and prints nothing.
func TestURL(t *testing.T) {
	f := newFixture(t)
	for _, s := range Schemes() {
		_, err := f.m.URL("", s, 0)
		assert.EqualError(t, err, "there is no crannog for main", s)
	}

	tg := f.existing("main", defaultSetup(t))
	zed := "zed://ssh/" + tg.names.Container + f.m.Repo.PathInCrannog()
	u, err := f.m.URL("", Zed, 0)
	require.NoError(t, err)
	assert.Equal(t, zed, u, "for a stopped crannog, without its SSH config")
	for _, s := range []Scheme{HTTPS, HTTP, MySQL, Postgres} {
		_, err := f.m.URL("", s, 0)
		assert.EqualError(t, err, "the crannog of main is not running; start it with: crannog checkout -d main", s)
	}

	f.rt.containers[tg.names.Container].State = runtime.StateRunning
	ip := f.rt.containers[tg.names.Container].IPv4On(tg.names.Network)
	require.NotEmpty(t, ip)
	tests := []struct {
		scheme Scheme
		port   uint16
		want   string
	}{
		{HTTPS, 0, "https://" + ip},
		{HTTPS, 8443, "https://" + ip + ":8443"},
		{HTTP, 0, "http://" + ip},
		{HTTP, 8080, "http://" + ip + ":8080"},
		{MySQL, 0, "mysql://root@" + ip + ":3306"},
		{Postgres, 5433, "postgres://postgres@" + ip + ":5433"},
		{Zed, 0, zed},
	}
	for _, tt := range tests {
		u, err := f.m.URL("main", tt.scheme, tt.port)
		require.NoError(t, err, tt.scheme)
		assert.Equal(t, tt.want, u)
	}
	assert.Empty(t, f.tcp.checked, "nothing has to answer")
	assert.Empty(t, f.opener.opened)
	assert.Empty(t, f.out.String())

	_, err = f.m.URL("", Zed, 22)
	assert.EqualError(t, err, "zed has no port")
	_, err = f.m.URL("", "ftp", 0)
	assert.EqualError(t, err, `unknown scheme "ftp"`)
}

// Every scheme with a port has a default port; zed has none.
func TestSchemes(t *testing.T) {
	ports := map[Scheme]uint16{}
	for _, s := range Schemes() {
		ports[s] = s.DefaultPort()
		assert.Equal(t, s != Zed, s.HasPort(), s)
	}
	assert.Equal(t, map[Scheme]uint16{HTTPS: 443, HTTP: 80, Zed: 0, MySQL: 3306, Postgres: 5432}, ports)
}

// crannog ssh --host and --path print, for a crannog that need not run.
func TestSSHAddress(t *testing.T) {
	f := newFixture(t)
	_, _, err := f.m.SSHAddress("")
	assert.EqualError(t, err, "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	host, dir, err := f.m.SSHAddress("main")
	require.NoError(t, err)
	assert.Equal(t, tg.names.Container, host)
	assert.Equal(t, f.m.Repo.PathInCrannog(), dir)
	assert.Empty(t, f.rt.calls, "asks nothing of the runtime")
}
