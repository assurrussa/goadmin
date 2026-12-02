package externalconsumer_test

import (
	"context"
	"testing"

	"github.com/assurrussa/goadmin/host"
)

func TestRecordSearchUsesOnlySupportedPublicTypes(t *testing.T) {
	extension := host.NewExtension().WithSearchProviders(host.SearchProvider{
		Key: "consumer.weekly-reports", Title: host.SearchText{Text: "Weekly reports"},
		PermissionKey: host.NewPermissionKey("reports", "read"),
		Search: func(context.Context, host.Actor, string, int) ([]host.SearchItem, error) {
			return []host.SearchItem{{Key: "weekly", Title: "Weekly report", Href: "/reports/weekly"}}, nil
		},
	})
	if extension == nil {
		t.Fatal("missing search extension")
	}
}
