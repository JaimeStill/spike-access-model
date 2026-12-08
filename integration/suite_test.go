//go:build integration

package integration_test

import (
	"testing"

	"github.com/JaimeStill/spike-access-model/integration"
)

func TestMain(m *testing.M) { integration.Main(m) }
