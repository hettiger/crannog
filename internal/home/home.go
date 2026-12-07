// Package home lays out the crannog home ~/.crannog on the host
// (ADR 0021).
package home

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/hostfs"
)

// CrannogHome is the crannog home on the host, ~/.crannog.
type CrannogHome struct {
	// Dir is the absolute path, for mounts and messages.
	Dir string
	// Root is the anchor all access to ~/.crannog goes through (ADR 0013).
	Root *os.Root
}

// OpenCrannogHome opens the crannog home of the current user, creating it
// and the global configuration if needed. An existing global configuration
// is never changed.
func OpenCrannogHome() (CrannogHome, error) {
	root, err := hostfs.OpenCrannogHome()
	if err != nil {
		return CrannogHome{}, err
	}
	if _, err := hostfs.CreateFile(root, GlobalConfig, globalconfig.Template(), 0o644); err != nil {
		root.Close()
		return CrannogHome{}, fmt.Errorf("creating %s: %w", filepath.Join(root.Name(), GlobalConfig), err)
	}
	return CrannogHome{Dir: root.Name(), Root: root}, nil
}

// Close closes the root.
func (h CrannogHome) Close() error { return h.Root.Close() }

// Paths within ~/.crannog.
const (
	// Agents holds the agent homes shared by all crannogs.
	Agents = "agents"
	// Cache holds the package caches shared by all crannogs.
	Cache = "cache"
	// GlobalConfig is the global configuration, the settings of the
	// user's Mac for all repositories (ADR 0023). OpenCrannogHome creates
	// it if it is missing.
	GlobalConfig = "config.yml"
	// Presets holds the user's presets.
	Presets = "presets"
	// SSH holds the files of the SSH causeway shared by all crannogs: the
	// config the user includes and the client key.
	SSH = "ssh"
	// Secrets holds crannog's keychain of secrets and the files security
	// keeps next to it.
	Secrets = "secrets"
	// SecretsKeychainFile is the file name of crannog's keychain of
	// secrets (ADR 0033), which Keychain Access shows as its name.
	SecretsKeychainFile = "crannog-secrets.keychain-db"
)

// SecretsKeychain is the path of crannog's keychain of secrets.
var SecretsKeychain = filepath.Join(Secrets, SecretsKeychainFile)

// PathFile, in a repository's directory, holds the repository's git common
// dir, from which its id is derived.
const PathFile = "path"

// RepositoryPath holds crannog's state about one repository.
func RepositoryPath(id string) string { return filepath.Join("repositories", id) }

// CrannogsPath holds the host directories of a repository's crannogs.
func CrannogsPath(id string) string { return filepath.Join(RepositoryPath(id), "crannogs") }

// CrannogPath is the host directory of one crannog.
func CrannogPath(id, slug string) string { return filepath.Join(CrannogsPath(id), slug) }

// ApprovedPath holds a repository's approved setups.
func ApprovedPath(id string) string { return filepath.Join(RepositoryPath(id), "approved") }

// SharedPath is a repository's shared directory, for its crannogs to share
// files (ADR 0035). crannog creates it and never reads or writes in it.
func SharedPath(id string) string { return filepath.Join(RepositoryPath(id), "shared") }

// Abs returns the absolute path of a path within ~/.crannog.
func (h CrannogHome) Abs(p string) string { return filepath.Join(h.Dir, p) }

// OpenDir opens a directory within ~/.crannog as a root, see
// hostfs.OpenDir.
func (h CrannogHome) OpenDir(p string, create bool) (*os.Root, error) {
	return hostfs.OpenDir(h.Root, p, create)
}
