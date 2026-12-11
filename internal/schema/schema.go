package schema

import (
	"fmt"

	msgpg "github.com/standards-lab/go-messaging/postgres"
	"github.com/standards-lab/sqlate/migrate"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

// Migrations returns the service's migration sets in the order they apply:
// go-messaging's outbox and inbox, then sdk/access's, then the service's
// own.
func Migrations() ([]migrate.Set, error) {
	messaging, err := msgpg.Migrations()
	if err != nil {
		return nil, fmt.Errorf("messaging migrations: %w", err)
	}
	return []migrate.Set{messaging, access.Migrations(), data.Migrations()}, nil
}
