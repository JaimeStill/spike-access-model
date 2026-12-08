//go:build integration

package integration_test

import (
	"testing"

	"github.com/JaimeStill/spike-access-model/tools/warden/integration"
)

func TestMain(m *testing.M) { integration.Main(m) }
