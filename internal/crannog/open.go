package crannog

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/hettiger/crannog/internal/open"
)

// tcpCheckTimeout bounds the check that a server answers.
const tcpCheckTimeout = 2 * time.Second

// Scheme is what crannog open opens and crannog url prints, named after
// the scheme of its URL (ADR 0027).
type Scheme string

// The schemes crannog open and crannog url know.
const (
	// HTTPS is a web server on the crannog's address.
	HTTPS Scheme = "https"
	// HTTP is a web server on the crannog's address, without TLS.
	HTTP Scheme = "http"
	// Zed is the repository in the crannog as a remote project of Zed,
	// over the SSH causeway.
	Zed Scheme = "zed"
	// MySQL is a MySQL server on the crannog's address.
	MySQL Scheme = "mysql"
	// Postgres is a PostgreSQL server on the crannog's address.
	Postgres Scheme = "postgres"
)

// Schemes returns the schemes crannog open and crannog url know, in the
// order their messages name them.
func Schemes() []Scheme {
	return []Scheme{HTTPS, HTTP, Zed, MySQL, Postgres}
}

// DefaultPort returns the port a server of the scheme listens on unless
// the user names another, 0 for a scheme without a port (zed).
func (s Scheme) DefaultPort() uint16 {
	switch s {
	case HTTPS:
		return 443
	case HTTP:
		return 80
	case MySQL:
		return open.MySQL.DefaultPort()
	case Postgres:
		return open.Postgres.DefaultPort()
	}
	return 0
}

// HasPort reports whether the user may name the port of the scheme's
// server: every scheme with a default port.
func (s Scheme) HasPort() bool { return s.DefaultPort() != 0 }

// database returns the database of a database scheme, "" for any other.
func (s Scheme) database() open.Database {
	switch s {
	case MySQL:
		return open.MySQL
	case Postgres:
		return open.Postgres
	}
	return ""
}

// endpoint is where the URL of a scheme leads in a crannog: a server on
// its address, or for zed the repository over the SSH causeway.
type endpoint struct {
	scheme Scheme
	t      *target
	// ip is the crannog's address; zed has none.
	ip netip.Addr
	// port is the port the user named, 0 for the scheme's default.
	port uint16
}

// endpoint returns the endpoint of a scheme in the crannog of a start
// branch. A server needs the crannog running, for its address; zed needs
// only the crannog. It checks nothing else.
func (m *Manager) endpoint(branchArg string, s Scheme, port uint16) (endpoint, error) {
	if !s.known() {
		return endpoint{}, fmt.Errorf("unknown scheme %q", s)
	}
	if port != 0 && !s.HasPort() {
		return endpoint{}, fmt.Errorf("%s has no port", s)
	}
	if s == Zed {
		t, err := m.crannogOf(branchArg)
		if err != nil {
			return endpoint{}, err
		}
		return endpoint{scheme: s, t: t}, nil
	}
	t, ip, err := m.address(branchArg)
	if err != nil {
		return endpoint{}, err
	}
	return endpoint{scheme: s, t: t, ip: ip, port: port}, nil
}

// known reports whether crannog knows the scheme.
func (s Scheme) known() bool {
	return slices.Contains(Schemes(), s)
}

// url returns the endpoint's URL: a web server's without its scheme's
// default port, unless the user named it, a database server's always with
// its port.
func (m *Manager) url(e endpoint) string {
	switch e.scheme {
	case Zed:
		return open.ZedSSHURL(e.t.names.Container, m.Repo.PathInCrannog())
	case MySQL, Postgres:
		return open.DatabaseURL(e.scheme.database(), e.ip, e.port)
	}
	return open.WebURL(e.scheme == HTTP, e.ip, e.port)
}

// URL returns the URL of a scheme for the crannog of a start branch, on
// port or the scheme's default port, for crannog url. It checks only what
// the URL is built from: a server's URL needs the crannog running, for its
// address, but not that something answers; zed's needs only the crannog,
// not the user's SSH config. It never starts a crannog.
func (m *Manager) URL(branchArg string, s Scheme, port uint16) (string, error) {
	e, err := m.endpoint(branchArg, s, port)
	if err != nil {
		return "", err
	}
	return m.url(e), nil
}

// Open opens the URL of a scheme for the running crannog of a start
// branch, on port or the scheme's default port, in its app on the host:
// https and http in the browser, mysql and postgres in a database client,
// zed in Zed. First it checks that a server's port accepts connections,
// or for zed, as crannog ssh does, that the user's ssh reaches the
// crannog. It never starts a crannog.
func (m *Manager) Open(branchArg string, s Scheme, port uint16) error {
	e, err := m.endpoint(branchArg, s, port)
	if err != nil {
		return err
	}
	u := m.url(e)
	var app string
	switch s {
	case Zed:
		if err := m.checkSSH(e.t); err != nil {
			return err
		}
		if err := m.Opener.ZedSSH(e.t.names.Container, m.Repo.PathInCrannog()); err != nil {
			return err
		}
		app = "Zed"
	case MySQL, Postgres:
		if err := m.checkAnswers(e, u); err != nil {
			return err
		}
		if err := m.Opener.Database(s.database(), e.ip, e.port); err != nil {
			return err
		}
		app = "your database client"
	default:
		if err := m.checkAnswers(e, u); err != nil {
			return err
		}
		if err := m.Opener.Web(s == HTTP, e.ip, e.port); err != nil {
			return err
		}
		app = "your browser"
	}
	m.UI.Done("Opened %s in %s", u, app)
	return nil
}

// address returns the crannog of a start branch and its address on its
// network, which the Mac reaches, if it runs.
func (m *Manager) address(branchArg string) (*target, netip.Addr, error) {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	st, err := m.status(t.names)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if !st.running() {
		return nil, netip.Addr{}, errNotRunning(t.branch, "")
	}
	ip, err := netip.ParseAddr(st.crannog.IPv4On(t.names.Network))
	if err != nil {
		return nil, netip.Addr{}, fmt.Errorf("the crannog of %s has no address on its network %s", t.branch, t.names.Network)
	}
	return t, ip, nil
}

// checkAnswers returns an error naming url unless something accepts a TCP
// connection on the port of a server's endpoint within tcpCheckTimeout.
func (m *Manager) checkAnswers(e endpoint, url string) error {
	port := e.port
	if port == 0 {
		port = e.scheme.DefaultPort()
	}
	ctx, cancel := context.WithTimeout(context.Background(), tcpCheckTimeout)
	defer cancel()
	if err := m.TCPChecker.Accepts(ctx, netip.AddrPortFrom(e.ip, port)); err != nil {
		return fmt.Errorf("nothing answers on %s", url)
	}
	return nil
}

// SSHAddress returns the SSH host of the crannog of a start branch and
// the path of the repository in it. The crannog need not run.
func (m *Manager) SSHAddress(branchArg string) (host, dir string, err error) {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return "", "", err
	}
	return t.names.Container, m.Repo.PathInCrannog(), nil
}
