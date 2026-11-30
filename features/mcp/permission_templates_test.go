package mcp //nolint:testpackage // Exercise the private template reconciliation contract.

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/internal/adminpreferences"
)

func TestLegacyReadTemplateRequiresReselectionAfterSchemaChange(t *testing.T) {
	const origin = "https://templates.example.test"
	register := func(resource Resource) OperationDescriptor {
		t.Helper()
		c, err := NewCatalog(origin)
		require.NoError(t, err)
		_, err = Adapter(Config{Origin: origin, Catalog: c, CatalogOwnerModule: testReadingsOwner}, resource)
		require.NoError(t, err)
		return c.entries[resource.Path].operation
	}

	resource := testResource()
	detail := resource.Detail
	resource.Detail = nil
	initial := register(resource)
	available := map[string]OperationDescriptor{initial.ID: initial}
	p := permissionTemplates{Schema: 1}
	require.NoError(t, p.edit(templateChange{
		Action: "create", Name: "Current readings", Operations: []templateOperation{snapshotOperation(initial)},
	}, available))
	require.Equal(t, []string{initial.ID}, p.view(available).Templates[0].Operations)

	resource = resource.snapshot()
	resource.Search.Description = "Search for readings."
	slices.Reverse(resource.Search.Fields)
	require.Equal(t, initial, register(resource))

	resource.Detail = detail
	expanded := register(resource)
	require.Equal(t, initial.ID, expanded.ID)
	require.NotEqual(t, initial.Version, expanded.Version)
	available[initial.ID] = expanded
	view := p.view(available).Templates[0]
	require.Empty(t, view.Operations)
	require.Equal(t, []string{initial.ID}, view.Changed)

	resource.Search.Fields = append(resource.Search.Fields, Field{Key: "sample", Kind: Text, Description: "Sample."})
	withField := register(resource)
	require.NotEqual(t, expanded.Version, withField.Version)
	resource.Permission = host.NewPermissionKey("group-readings", "read")
	require.NotEqual(t, withField.Version, register(resource).Version)
}

func TestPermissionTemplateReconcilesSavedSelectionWithoutChangingGrants(t *testing.T) {
	read := OperationDescriptor{ID: "catalog.read", Policy: PolicyRead, Version: "1"}
	write := OperationDescriptor{ID: "catalog.update", Policy: PolicyConfirmed, Version: "1", Scope: "own drafts"}
	available := map[string]OperationDescriptor{read.ID: read, write.ID: write}
	p := permissionTemplates{Schema: 1}
	choices := []templateOperation{snapshotOperation(read), snapshotOperation(write)}
	require.NoError(t, p.edit(templateChange{Action: "create", Name: " Daily ", Operations: choices}, available))
	id := p.Templates[0].ID
	require.Equal(t, "Daily", p.Templates[0].Name)
	delete(available, read.ID)
	write.Policy = PolicyDelegated
	available[write.ID] = write
	available["catalog.new"] = OperationDescriptor{ID: "catalog.new", Policy: PolicyRead, Version: "1"}
	require.NoError(t, p.edit(templateChange{Action: "copy", ID: id, Name: "Copy"}, available))
	copyID := p.Templates[1].ID
	require.NotEqual(t, id, copyID)
	for _, view := range p.view(available).Templates {
		require.Empty(t, view.Operations)
		require.Equal(t, 1, view.Unavailable)
		require.Equal(t, []string{write.ID}, view.Changed)
		wire, err := json.Marshal(view)
		require.NoError(t, err)
		require.NotContains(t, string(wire), read.ID)
	}
	replace := func(operations []templateOperation) error {
		return p.edit(templateChange{Action: "replace", ID: id, Operations: operations}, available)
	}
	require.ErrorIs(t, replace(choices[:1]), errTemplateInput)
	require.ErrorIs(t, replace(choices[1:]), adminpreferences.ErrConflict)
	require.NoError(t, replace([]templateOperation{snapshotOperation(write)}))
	require.NoError(t, p.edit(templateChange{Action: "rename", ID: id, Name: "Personal"}, available))
	require.NoError(t, p.edit(templateChange{Action: "delete", ID: copyID}, available))
	require.Len(t, p.Templates, 1)
	require.Equal(t, []string{write.ID}, p.view(available).Templates[0].Operations)
	require.Equal(t, "Personal", p.Templates[0].Name)
	write.Scope = "all drafts"
	available[write.ID] = write
	require.Empty(t, p.view(available).Templates[0].Operations)
	p.Templates[0].Operations = []templateOperation{{ID: write.ID}}
	require.Equal(t, []string{write.ID}, p.view(available).Templates[0].Changed)
}
