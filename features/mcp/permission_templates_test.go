package mcp //nolint:testpackage // Exercise the private template reconciliation contract.

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/internal/adminpreferences"
)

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
