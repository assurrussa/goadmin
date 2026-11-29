package externalconsumer_test

import (
	"testing"

	"github.com/assurrussa/goadmin/features/mcp"
)

func TestStdioConfigurationFromConsumer(t *testing.T) {
	// Both APIs validate configuration before dialing or serving stdio.
	if mcp.RunStdio(t.Context(), "", "/agent/a") == nil {
		t.Fatal("accepted an empty legacy origin")
	}
	if mcp.RunStdioWithConfig(t.Context(), mcp.StdioConfig{Origin: "https://admin.test"}) == nil {
		t.Fatal("accepted an empty set of resource paths")
	}
}
