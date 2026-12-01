package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/infrastructure/outbox"
	"github.com/assurrussa/goadmin/internal/adminpreferences"
)

const maxPermissionTemplates = 20

var (
	errTemplateInput   = errors.New("invalid permission template")
	errTemplateMissing = errors.New("permission template not found")
)

type templateOperation struct {
	ID      string          `json:"id"`
	Policy  OperationPolicy `json:"policy"`
	Version string          `json:"version"`
	Scope   string          `json:"scope"`
}

func snapshotOperation(d OperationDescriptor) templateOperation {
	return templateOperation{ID: d.ID, Policy: d.Policy, Version: d.Version, Scope: d.Scope}
}

type permissionTemplate struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Operations []templateOperation `json:"operations"`
}

type permissionTemplates struct {
	Schema    int                  `json:"schema"`
	Templates []permissionTemplate `json:"templates"`
	Version   int64                `json:"-"`
}

// Only the count of currently unavailable operations crosses the browser boundary.
// The current catalog supplies labels and policy for operations requiring reselection.
type templateView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Operations  []string `json:"operations"`
	Changed     []string `json:"changed"`
	Unavailable int      `json:"unavailable"`
}

type templateList struct {
	Version   int64          `json:"version"`
	Templates []templateView `json:"templates"`
}

func (p permissionTemplates) view(available map[string]OperationDescriptor) templateList {
	result := templateList{Version: p.Version, Templates: make([]templateView, 0, len(p.Templates))}
	for _, saved := range p.Templates {
		item := templateView{ID: saved.ID, Name: saved.Name, Operations: []string{}, Changed: []string{}}
		for _, snapshot := range saved.Operations {
			current, ok := available[snapshot.ID]
			switch {
			case !ok:
				item.Unavailable++
			case snapshot.Version == "" || snapshot.Policy == "" || snapshot != snapshotOperation(current):
				item.Changed = append(item.Changed, snapshot.ID)
			default:
				item.Operations = append(item.Operations, snapshot.ID)
			}
		}
		result.Templates = append(result.Templates, item)
	}
	return result
}

type templateChange struct {
	Action     string              `json:"action"`
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Version    int64               `json:"version"`
	Operations []templateOperation `json:"operations"`
}

func templateSelection(choices []templateOperation, available map[string]OperationDescriptor) ([]templateOperation, error) {
	if len(choices) == 0 || len(choices) > shiftMaxPaths {
		return nil, errTemplateInput
	}
	result := make([]templateOperation, 0, len(choices))
	seen := make(map[string]bool, len(choices))
	for _, chosen := range choices {
		id := chosen.ID
		op, ok := available[id]
		if !ok || seen[id] || op.ID != id || op.Version == "" || op.Policy == "" {
			return nil, errTemplateInput
		}
		if chosen != snapshotOperation(op) {
			return nil, adminpreferences.ErrConflict
		}
		seen[id] = true
		result = append(result, chosen)
	}
	return result, nil
}

func templateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 || strings.ContainsRune(name, 0) {
		return "", errTemplateInput
	}
	return name, nil
}

func (p *permissionTemplates) edit(change templateChange, available map[string]OperationDescriptor) error {
	if p.Version != change.Version {
		return adminpreferences.ErrConflict
	}
	index := slices.IndexFunc(p.Templates, func(t permissionTemplate) bool { return t.ID == change.ID })
	if change.Action != "create" && index < 0 {
		return errTemplateMissing
	}
	switch change.Action {
	case "delete":
		p.Templates = slices.Delete(p.Templates, index, index+1)
	case "rename", "copy", "create":
		name, err := templateName(change.Name)
		if err != nil {
			return err
		}
		if change.Action == "rename" {
			p.Templates[index].Name = name
			return nil
		}
		if len(p.Templates) >= maxPermissionTemplates {
			return errTemplateInput
		}
		item := permissionTemplate{ID: uuid.NewString(), Name: name}
		if change.Action == "copy" {
			// Copy the original snapshots. Copying cannot acknowledge a new policy.
			item.Operations = slices.Clone(p.Templates[index].Operations)
		} else {
			if change.ID != "" {
				return errTemplateInput
			}
			item.Operations, err = templateSelection(change.Operations, available)
			if err != nil {
				return err
			}
		}
		p.Templates = append(p.Templates, item)
	case "replace":
		ops, err := templateSelection(change.Operations, available)
		if err != nil {
			return err
		}
		p.Templates[index].Operations = ops
	default:
		return errTemplateInput
	}
	return nil
}

type templateTransport uint8

const (
	templateNative templateTransport = iota
	templateRemote
)

type permissionTemplateStore struct {
	prefs     *adminpreferences.Store
	origin    string
	transport templateTransport
}

func newPermissionTemplateStore(
	db outbox.StoragePgsqlDBEngine, origin string, transport templateTransport,
) permissionTemplateStore {
	return permissionTemplateStore{prefs: adminpreferences.NewStore(db), origin: origin, transport: transport}
}

func (s permissionTemplateStore) namespace(actor host.Actor) string {
	// The legacy namespace belongs to native connections. Remote preferences
	// use a separate document and version for the same owner and origin.
	key := sha256.Sum256([]byte(s.origin + "\x00" + actor.SubjectID))
	prefix := "mcp.templates."
	if s.transport == templateRemote {
		prefix += "remote."
	}
	return prefix + hex.EncodeToString(key[:])
}

func (s permissionTemplateStore) load(ctx context.Context, actor host.Actor) (permissionTemplates, error) {
	var p permissionTemplates
	if s.origin == "" || actor.IsZero() {
		return p, errTemplateInput
	}
	raw, version, err := s.prefs.Load(ctx, actor.AdminID, s.namespace(actor))
	if err != nil {
		return p, err
	}
	if version == 0 {
		p.Schema = 1
		return p, nil
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	if p.Schema != 1 {
		return p, errors.New("unsupported permission template document")
	}
	p.Version = version
	return p, nil
}

func (s permissionTemplateStore) change(ctx context.Context, actor host.Actor, change templateChange,
	available map[string]OperationDescriptor,
) (permissionTemplates, error) {
	p, err := s.load(ctx, actor)
	if err != nil {
		return p, err
	}
	if err := p.edit(change, available); err != nil {
		return p, err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	// PostgreSQL's JSONB text adds spaces after delimiters. Include those bytes in the budget.
	if len(raw)+bytes.Count(raw, []byte{','})+bytes.Count(raw, []byte{':'}) > adminpreferences.MaxPayloadBytes {
		return p, errTemplateInput
	}
	p.Version, err = s.prefs.Save(ctx, actor.AdminID, s.namespace(actor), change.Version, raw)
	return p, err
}
