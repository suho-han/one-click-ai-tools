package usage

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// Tests point the endpoint overrides at local servers.
	os.Setenv(devEndpointsEnv, "1")
	os.Exit(m.Run())
}
