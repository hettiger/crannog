// Package globalconfig holds the global configuration: the settings of
// the user's Mac for all repositories, which crannog config sets in
// ~/.crannog/config.yml (ADR 0023).
package globalconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/hettiger/crannog/internal/subnet"
)

// DefaultPool is the network pool without network.pool (ADR 0036).
var DefaultPool = netip.MustParsePrefix("10.231.0.0/16")

// Key is a setting of the global configuration.
type Key struct {
	// Name is the key in crannog config and, split at its dots, its path
	// in config.yml, e.g. network.pool.
	Name string
	// Summary says what it sets, for the help.
	Summary string
	// Default is its value when it is not set.
	Default string
	// Note says when a new value takes effect, after crannog config set.
	Note string
	// check validates a value and returns it in its canonical form.
	check func(string) (string, error)
}

// Check validates a value of the key and returns it in its canonical
// form.
func (k Key) Check(value string) (string, error) { return k.check(value) }

func (k Key) path() []string { return strings.Split(k.Name, ".") }

// NetworkPool is the range the crannogs' networks get their subnets from.
var NetworkPool = Key{
	Name:    "network.pool",
	Summary: fmt.Sprintf("Private IPv4 range the crannogs' networks get a /%d each from", subnet.Bits),
	Default: DefaultPool.String(),
	Note:    "It applies to networks created from now on; existing crannogs keep their subnets",
	check: func(value string) (string, error) {
		pool, err := netip.ParsePrefix(value)
		if err != nil || !subnet.ValidPool(pool) {
			return "", fmt.Errorf("%q is not a private IPv4 range in CIDR notation without host bits, of at least a /%d (a prefix length of %d or less, e.g. %s)",
				value, subnet.Bits, subnet.Bits, DefaultPool)
		}
		return pool.String(), nil
	},
}

// Keys are the keys of the global configuration.
var Keys = []Key{NetworkPool}

// Names returns the names of the keys.
func Names() []string {
	names := make([]string, 0, len(Keys))
	for _, k := range Keys {
		names = append(names, k.Name)
	}
	return names
}

// Lookup returns the key named name.
func Lookup(name string) (Key, error) {
	for _, k := range Keys {
		if k.Name == name {
			return k, nil
		}
	}
	return Key{}, fmt.Errorf("%q is no key of the global configuration; the keys are %s", name, strings.Join(Names(), ", "))
}

// Config is the global configuration in effect: the values set, with
// defaults for the others.
type Config struct {
	// NetworkPool is the range crannogs' networks get their subnets from.
	NetworkPool netip.Prefix
}

// Setting is the value of a key in effect.
type Setting struct {
	Key   Key
	Value string
	// Default reports whether the key is not set and has its default.
	Default bool
}

// InvalidError is a value in config.yml its key does not accept.
type InvalidError struct {
	Key Key
	Err error
}

func (e *InvalidError) Error() string { return e.Key.Name + ": " + e.Err.Error() }

func (e *InvalidError) Unwrap() error { return e.Err }

// File is the content of config.yml. It keeps the keys this version of
// crannog does not know, e.g. those of a newer one, and ignores them.
type File struct {
	values map[string]any
}

// Parse parses config.yml. An empty file sets nothing. It checks the
// structure only, not the values: a key with an invalid value can still
// be set or unset.
func Parse(data []byte) (*File, error) {
	var values map[string]any
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&values); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if values == nil {
		values = map[string]any{}
	}
	f := &File{values: values}
	for _, k := range Keys {
		if _, _, err := f.parent(k, false); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// parent returns the mapping that holds k's value and the name of k
// within it. A missing mapping is nil, or with create, created.
func (f *File) parent(k Key, create bool) (map[string]any, string, error) {
	path := k.path()
	m := f.values
	for i, name := range path[:len(path)-1] {
		// A key without a value, e.g. network: alone, is no mapping yet.
		v := m[name]
		if v == nil {
			if !create {
				return nil, "", nil
			}
			v = map[string]any{}
			m[name] = v
		}
		next, ok := v.(map[string]any)
		if !ok {
			return nil, "", fmt.Errorf("%s is not a mapping", strings.Join(path[:i+1], "."))
		}
		m = next
	}
	return m, path[len(path)-1], nil
}

// IsSet reports whether the file sets k. A key without a value, e.g.
// pool: alone, sets nothing.
func (f *File) IsSet(k Key) bool {
	m, name, _ := f.parent(k, false)
	return m[name] != nil
}

// Set sets k to value, which Check accepted.
func (f *File) Set(k Key, value string) {
	m, name, _ := f.parent(k, true)
	m[name] = value
}

// Unset removes k and the mappings that held only k, and reports
// whether it was set.
func (f *File) Unset(k Key) bool {
	if !f.IsSet(k) {
		return false
	}
	path := k.path()
	maps := []map[string]any{f.values}
	for _, name := range path[:len(path)-1] {
		maps = append(maps, maps[len(maps)-1][name].(map[string]any))
	}
	for i := len(path) - 1; i >= 0; i-- {
		delete(maps[i], path[i])
		if i > 0 && len(maps[i]) > 0 {
			break
		}
	}
	return true
}

// Marshal returns the content of config.yml; without any key, an empty
// file.
func (f *File) Marshal() ([]byte, error) {
	if len(f.values) == 0 {
		return nil, nil
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(f.values); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Setting returns the value of k in effect. A value k does not accept is
// an *InvalidError.
func (f *File) Setting(k Key) (Setting, error) {
	if !f.IsSet(k) {
		return Setting{Key: k, Value: k.Default, Default: true}, nil
	}
	m, name, _ := f.parent(k, false)
	v := m[name]
	s, ok := v.(string)
	if !ok {
		return Setting{}, &InvalidError{Key: k, Err: fmt.Errorf("%v is not a string", v)}
	}
	value, err := k.Check(s)
	if err != nil {
		return Setting{}, &InvalidError{Key: k, Err: err}
	}
	return Setting{Key: k, Value: value}, nil
}

// Settings returns the values in effect of all keys.
func (f *File) Settings() ([]Setting, error) {
	settings := make([]Setting, 0, len(Keys))
	for _, k := range Keys {
		s, err := f.Setting(k)
		if err != nil {
			return nil, err
		}
		settings = append(settings, s)
	}
	return settings, nil
}

// Config returns the configuration in effect.
func (f *File) Config() (*Config, error) {
	pool, err := f.Setting(NetworkPool)
	if err != nil {
		return nil, err
	}
	return &Config{NetworkPool: netip.MustParsePrefix(pool.Value)}, nil
}
