// Package config has the values that the operator sets before the start. Everything else is a setting stored
// in SQLite.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

const (
	DefaultDataDir = "/data"
	envDataDir     = "MAGPIE_DATA_DIR"

	dataDirPerm    = 0o750
	writeProbeName = ".magpie-write-check-*"
)

var (
	ErrDataDirNotWritable = errors.New("the data dir is not a writable directory")
	ErrNetworkFilesystem  = errors.New("the data dir is on a network filesystem; SQLite needs local disk")
)

type Config struct {
	Port    uint16 `env:"MAGPIE_PORT" envDefault:"3000"`
	DataDir string `env:"MAGPIE_DATA_DIR" envDefault:"/data"`
	// BaseURL is the public address of the server, for links. It has no host when it is not set.
	BaseURL url.URL `env:"MAGPIE_BASE_URL"`
	// WebDir is the built SPA to serve. Empty in development, where Vite serves it.
	WebDir string `env:"MAGPIE_WEB_DIR"`
	// AgentSecret is the shared secret that transcode agents present.
	AgentSecret gusset.Secret  `env:"MAGPIE_AGENT_SECRET,required" minLength:"32"`
	Web         web.Config     `envPrefix:"MAGPIE_"`
	Session     session.Config `envPrefix:"MAGPIE_SESSION_"`
}

func (c Config) Validate() error {
	if u := c.BaseURL; u != (url.URL{}) && (u.Host == "" || u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("MAGPIE_BASE_URL must be an absolute http(s) URL")
	}
	return nil
}

// DataDir is the data dir for main, which needs it before gusset reads the configuration.
func DataDir() string {
	if dir := os.Getenv(envDataDir); dir != "" {
		return dir
	}
	return DefaultDataDir
}

// PrepareDataDir creates the data dir if needed, and refuses one that SQLite cannot use.
func (c Config) PrepareDataDir() (string, error) {
	dir, err := filepath.Abs(c.DataDir)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDataDirNotWritable, err)
	}
	if err := ensureWritableDir(dir); err != nil {
		return "", fmt.Errorf("%q: %w: %w", dir, ErrDataDirNotWritable, err)
	}
	if err := ensureLocalFilesystem(dir); err != nil {
		return "", fmt.Errorf("%q: %w", dir, err)
	}
	return dir, nil
}

func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, dataDirPerm); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, writeProbeName)
	if err != nil {
		return err
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name()))
}
