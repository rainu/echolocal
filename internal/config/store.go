package config

import (
	"sync"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"github.com/ygelfand/libcountertop/pkg/settings/storage"

	"github.com/ygelfand/echolocal/internal/board"
	"github.com/ygelfand/echolocal/internal/defaults"
	"github.com/ygelfand/echolocal/internal/layout"
)

var once sync.Once
var shared *Store
var loadErr error

// Packages reach this from their init, before boot.Run can say which board it is.
func store() *Store {
	once.Do(func() {
		defaults.Use(board.Detect())
		shared, loadErr = Load(layout.StatePath)
	})
	return shared
}

func Get() Config      { return store().Get() }
func Set() Writer      { return store().Set() }
func LoadError() error { store(); return loadErr }
func Started(d Device) { store().started(d) }
func Use(path string)  { once.Do(func() {}); shared, loadErr = Load(path) }

type Store struct {
	*storage.Store[Config]
	shared schema.SharedWriter[Config]
}

func Load(path string) (*Store, error) {
	s, err := storage.Load(
		path,
		Defaults(),
		cloneConfig,
		func(data []byte, c *Config) error { return schema.MigrateNetwork(data, &c.Network) },
		func(data []byte, c *Config) error { return schema.MigratePhotos(data, &c.Photos) },
		func(data []byte, c *Config) error { return schema.MigrateAccess(data, &c.Access) },
		func(data []byte, c *Config) error { return schema.MigrateDoorbell(data, &c.Doorbell) },
		func(data []byte, c *Config) error { return schema.MigrateTodo(data, &c.Todo) },
		func(data []byte, c *Config) error { return schema.MigrateLounge(data, &c.Lounge) },
	)
	shared := schema.NewSections(func() *storage.Store[Config] { return s }, sharedOf).Writer()
	return &Store{Store: s, shared: shared}, err
}

// Get retains the fork's detached snapshot contract at the application boundary.
// The shared storage implementation itself follows upstream's read-only view API.
func (s *Store) Get() Config { return cloneConfig(s.Store.Get()) }

func (s *Store) Set() Writer      { return Writer{SharedWriter: s.shared, st: s} }
func (s *Store) started(d Device) { s.Runtime(func(c *Config) { c.Device = d }) }
func cloneConfig(c Config) Config {
	if c.Avatar.MouthIntensity != nil {
		n := *c.Avatar.MouthIntensity
		c.Avatar.MouthIntensity = &n
	}
	c.Shared = c.Clone()
	return c
}
