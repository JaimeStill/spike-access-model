package config

import libconfig "github.com/standards-lab/go-core/config"

// AdminConfig is the administrative layer's block. Seed names the state the
// service applies at every start, once the schema is current; empty applies
// none, and a name with no state fails the start. The pointer distinguishes
// unset from empty, so an overlay file's "" clears the base's name.
type AdminConfig struct {
	Seed *string `json:"seed"`
	// Env records the environment-variable name Finalize composed and read.
	Env AdminEnv `json:"-"`
}

// AdminEnv holds the environment-variable name of the admin block.
type AdminEnv struct {
	Seed string
}

// Merge overlays src's set field onto the receiver.
func (c *AdminConfig) Merge(src *AdminConfig) {
	if src == nil {
		return
	}
	if src.Seed != nil {
		c.Seed = new(*src.Seed)
	}
}

// Finalize applies the default, no seed, and reads the block's environment
// override. An empty variable is no override, so it can't clear a name a
// file sets. An empty prefix composes an empty name, which disables the
// override.
func (c *AdminConfig) Finalize(envPrefix string) error {
	if c.Seed == nil {
		c.Seed = new("")
	}
	c.Env.Seed = libconfig.EnvName(envPrefix, "admin_seed")
	return libconfig.SetFromEnv(&c.Seed, c.Env.Seed, func(v string) (string, error) { return v, nil })
}
