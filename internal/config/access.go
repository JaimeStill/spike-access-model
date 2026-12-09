package config

import (
	"fmt"

	libconfig "github.com/standards-lab/go-core/config"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

// AccessConfig is the service-owned block that chooses how sdk/access
// follows groups nested in groups. Form is access.Recursive or
// access.Closure; the composition root hands it to both access.Patterns and
// access.New. Either form reads the same database, so a service may change
// it between starts. The pointer distinguishes unset from empty.
type AccessConfig struct {
	Form *access.Form `json:"form"`
	// Env records the environment-variable name Finalize composed and read.
	Env AccessEnv `json:"-"`
}

// AccessEnv holds the environment-variable name of the access block.
type AccessEnv struct {
	Form string
}

// Merge overlays src's set field onto the receiver.
func (c *AccessConfig) Merge(src *AccessConfig) {
	if src == nil {
		return
	}
	if src.Form != nil {
		c.Form = new(*src.Form)
	}
}

// Finalize applies the default, access.Recursive, reads the block's
// environment override, and refuses a form other than "recursive" or
// "closure", naming both. An empty variable is no override. An empty prefix
// composes an empty name, which disables the override.
func (c *AccessConfig) Finalize(envPrefix string) error {
	if c.Form == nil {
		c.Form = new(access.Recursive)
	}
	c.Env.Form = libconfig.EnvName(envPrefix, "access_form")
	if err := libconfig.SetFromEnv(&c.Form, c.Env.Form, func(v string) (access.Form, error) { return access.Form(v), nil }); err != nil {
		return err
	}
	switch *c.Form {
	case access.Recursive, access.Closure:
		return nil
	}
	return fmt.Errorf("form must be %q or %q, got %q", access.Recursive, access.Closure, *c.Form)
}
