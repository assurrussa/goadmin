package host

import (
	"context"
	"slices"

	"github.com/assurrussa/goadmin/internal/recordsearch"
)

// SearchText contains the fallback label and optional localized labels for a
// source in the admin navigation dialog.
type SearchText = recordsearch.Text

// SearchItem is the safe projection of a searchable admin record. Key is unique
// within the provider. Href points to an existing, permission-checked admin
// page using a root-relative URL.
type SearchItem = recordsearch.Item

// SearchProvider contributes an opt-in, read-only source to the admin
// navigation dialog. Search receives the verified actor and must apply row-level
// access before limiting the response. It must support concurrent callers and
// honor context cancellation.
type SearchProvider struct {
	Key           string
	Title         SearchText
	PermissionKey PermissionKey
	Search        func(context.Context, Actor, string, int) ([]SearchItem, error)
}

// WithSearchProviders appends sources in registration order. The runtime
// validates descriptors and checks their permissions before invoking Search.
func (e *Extension) WithSearchProviders(providers ...SearchProvider) *Extension {
	for _, p := range providers {
		provider := recordsearch.Provider{Key: p.Key, Title: p.Title, PermissionKey: p.PermissionKey}
		if p.Search != nil {
			provider.Search = func(ctx context.Context, actor recordsearch.Actor, query string, limit int) ([]SearchItem, error) {
				return p.Search(ctx, Actor{AdminID: actor.AdminID, SubjectID: actor.SubjectID}, query, limit)
			}
		}
		e.searchProviders = append(e.searchProviders, provider)
	}
	return e
}

// SearchProviders supplies detached descriptors to the runtime assembler. Hosts
// register contributions using WithSearchProviders.
func (e *Extension) SearchProviders() []recordsearch.Provider {
	return slices.Clone(e.searchProviders)
}
