package config

import (
	"fmt"
	"net"

	libconfig "github.com/standards-lab/go-core/config"
	"github.com/standards-lab/go-core/lifecycle"
	"github.com/standards-lab/go-core/logging"
	"github.com/standards-lab/go-database"
	"github.com/standards-lab/go-messaging"
	"github.com/standards-lab/go-messaging/nats"
	"github.com/standards-lab/go-web-sdk"
)

const (
	envPrefix   = "app"
	defaultHost = "127.0.0.1"
	defaultPort = 8085

	// EventPrefix is the namespace of the service's event types, the
	// default nats prefix, which the stream captures as spike.>.
	EventPrefix = "spike"

	defaultSource = "spike"
	defaultStream = "SPIKE"
)

// Config is the service's root configuration: the library capability blocks
// (log, server, database, messaging, and nats) plus the service-owned read
// policy, access form, and startup seed. It
// embeds the lifecycle Coordinator's configuration by value and untagged, so
// its shutdown_timeout is a top-level key and ShutdownTimeout a promoted
// field; Config.Config is that lifecycle block, the one the composition root
// hands the Coordinator.
type Config struct {
	lifecycle.Config

	Log       logging.Config   `json:"log"`
	Server    web.Config       `json:"server"`
	Database  database.Config  `json:"database"`
	Messaging messaging.Config `json:"messaging"`
	NATS      nats.Config      `json:"nats"`
	Reads     ReadsConfig      `json:"reads"`
	Access    AccessConfig     `json:"access"`
	Admin     AdminConfig      `json:"admin"`
}

// Merge overlays src's set fields onto the receiver, delegating each block
// to its own Merge.
func (c *Config) Merge(src *Config) {
	if src == nil {
		return
	}
	c.Config.Merge(&src.Config)
	c.Log.Merge(&src.Log)
	c.Server.Merge(&src.Server)
	c.Database.Merge(&src.Database)
	c.Messaging.Merge(&src.Messaging)
	c.NATS.Merge(&src.NATS)
	c.Reads.Merge(&src.Reads)
	c.Access.Merge(&src.Access)
	c.Admin.Merge(&src.Admin)
}

// Finalize finalizes each block under the same prefix, the lifecycle block
// first, and validates. It satisfies the config package's Load contract. The
// lifecycle block's error returns as it is, unlabelled, since it names its
// own key or variable: it applies the 10s default shutdown timeout, reads
// <PREFIX>_SHUTDOWN_TIMEOUT, and rejects a non-positive timeout, on which the
// lifecycle coordinator panics. The server block defaults to 127.0.0.1:8085,
// and its host, whichever layer or variable set it, must be a literal
// loopback IP address: a host name is refused, localhost included. The
// database block requires a name. The messaging block's source defaults to
// spike, and the nats block, which owns its stream, to the stream SPIKE
// under [EventPrefix]; go-messaging defaults its URL and its relay's poll
// and timeout. The nats block's error returns unlabelled, since
// go-messaging labels its own. An empty prefix composes empty variable
// names, which read as no override, so it disables every environment
// override; tests use this hermetic form.
func (c *Config) Finalize(envPrefix string) error {
	if err := c.Config.Finalize(envPrefix); err != nil {
		return err
	}
	if err := c.Log.Finalize(envPrefix); err != nil {
		return fmt.Errorf("log: %w", err)
	}
	if err := c.finalizeServer(envPrefix); err != nil {
		return fmt.Errorf("server: %w", err)
	}
	if err := c.Database.Finalize(envPrefix); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	if err := c.finalizeMessaging(envPrefix); err != nil {
		return err
	}
	if err := c.Reads.Finalize(envPrefix); err != nil {
		return fmt.Errorf("reads: %w", err)
	}
	if err := c.Access.Finalize(envPrefix); err != nil {
		return fmt.Errorf("access: %w", err)
	}
	if err := c.Admin.Finalize(envPrefix); err != nil {
		return fmt.Errorf("admin: %w", err)
	}
	return nil
}

func (c *Config) finalizeServer(envPrefix string) error {
	if c.Server.Host == "" {
		c.Server.Host = defaultHost
	}
	if c.Server.Port == nil {
		c.Server.Port = new(defaultPort)
	}
	if err := c.Server.Finalize(envPrefix); err != nil {
		return err
	}
	if !net.ParseIP(c.Server.Host).IsLoopback() {
		return fmt.Errorf("host must be a literal loopback IP address, such as %s, got %q", defaultHost, c.Server.Host)
	}
	return nil
}

func (c *Config) finalizeMessaging(envPrefix string) error {
	if c.Messaging.Source == "" {
		c.Messaging.Source = defaultSource
	}
	if err := c.Messaging.Finalize(envPrefix); err != nil {
		return fmt.Errorf("messaging: %w", err)
	}
	if c.NATS.Stream == "" {
		c.NATS.Stream = defaultStream
	}
	if c.NATS.Prefix == "" {
		c.NATS.Prefix = EventPrefix
	}
	if c.NATS.Owner == nil {
		c.NATS.Owner = new(true)
	}
	return c.NATS.Finalize(envPrefix)
}

// Load reads the layered configuration files and finalizes the result under
// the service's env prefix.
func Load() (*Config, error) {
	return libconfig.Load[Config](libconfig.Options{
		EnvPrefix: envPrefix,
	})
}
