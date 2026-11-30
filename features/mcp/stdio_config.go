package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sync/errgroup"
)

// StdioConfig selects explicit resources on one admin origin for a local MCP process.
type StdioConfig struct {
	Origin        string
	ResourcePaths []string
}

// RunStdioWithConfig validates the complete tool set before serving MCP over stdin/stdout.
// A compatible tool set shares a confirmed shift through the OS keychain.
func RunStdioWithConfig(ctx context.Context, cfg StdioConfig) error {
	server, err := stdioServer(ctx, cfg)
	return runStdio(ctx, server, err)
}

func runStdio(ctx context.Context, server *sdk.Server, err error) error {
	if err != nil {
		return err
	}
	return server.Run(ctx, &sdk.StdioTransport{})
}

type stdioResource struct {
	gateway     *gateway
	description description
}

func stdioServer(ctx context.Context, cfg StdioConfig) (*sdk.Server, error) {
	return stdioServerWithKeychain(ctx, cfg, &osShiftKeychain, os.Stderr)
}

func stdioServerWithKeychain(
	ctx context.Context, cfg StdioConfig, keychain *shiftKeychain, stderr io.Writer,
) (*sdk.Server, error) {
	if len(cfg.ResourcePaths) == 0 || len(cfg.ResourcePaths) > 32 {
		return nil, errors.New("mcp: configure between 1 and 32 resource paths")
	}
	paths := slices.Clone(cfg.ResourcePaths)
	resources := make([]stdioResource, len(paths))
	seen := make(map[string]bool, len(paths))
	for i, path := range paths {
		g, err := newGateway(cfg.Origin, path)
		if err != nil {
			return nil, err
		}
		if seen[path] {
			return nil, fmt.Errorf("mcp: duplicate resource path %s", path)
		}
		seen[path] = true
		resources[i].gateway = g
	}
	if err := loadDescriptions(ctx, resources); err != nil {
		return nil, err
	}
	if keychain != nil {
		configureStdioShift(resources, paths, *keychain, stderr)
	}
	name := "goadmin"
	if len(resources) == 1 {
		name = resources[0].description.Name
	}
	instructions := make([]string, 0, len(resources))
	for _, resource := range resources {
		instructions = append(instructions, resource.description.Description)
	}
	server := sdk.NewServer(&sdk.Implementation{Name: name, Version: "1.0.0"},
		&sdk.ServerOptions{Instructions: strings.Join(instructions, "\n")})
	names := make(map[string]string)
	for _, resource := range resources {
		for _, name := range resource.description.toolNames() {
			names[name] = resource.gateway.path
		}
	}
	registry := protectedRegistry{server: server, names: names}
	for _, resource := range resources {
		if resource.description.Protected {
			if resource.gateway.shift == nil {
				return nil, errors.New("mcp: a protected operation requires the shift-enabled stdio client and catalog")
			}
			registry.add(resource.gateway, resource.description)
			continue
		}
		addResourceTools(server, resource.gateway, resource.description)
	}
	return server, nil
}

func configureStdioShift(resources []stdioResource, paths []string, keychain shiftKeychain, stderr io.Writer) {
	for _, resource := range resources {
		if resource.description.ShiftVersion != shiftVersion {
			return
		}
	}
	shift := newShiftClient(resources[0].gateway, paths, keychain, stderr)
	for _, resource := range resources {
		resource.gateway.shift = shift
	}
}

func loadDescriptions(ctx context.Context, resources []stdioResource) error {
	bootstrap, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	group, active := errgroup.WithContext(bootstrap)
	group.SetLimit(4)
	var mu sync.Mutex
	names := make(map[string]string)
	for i := range resources {
		group.Go(func() error {
			resource := &resources[i]
			g := resource.gateway
			if err := active.Err(); err != nil {
				return fmt.Errorf("mcp: %s: %w", g.path, err)
			}
			d := &resource.description
			status, err := g.post(active, "describe", "", struct{}{}, d)
			if active.Err() != nil {
				return fmt.Errorf("mcp: %s: %w", g.path, active.Err())
			}
			if err != nil || status != http.StatusOK {
				return fmt.Errorf("mcp: %s: could not read resource description", g.path)
			}
			if !d.validBootstrap(g.path) {
				return fmt.Errorf("mcp: %s: incompatible resource description", g.path)
			}
			mu.Lock()
			defer mu.Unlock()
			for _, name := range d.toolNames() {
				if other, exists := names[name]; exists {
					return fmt.Errorf("mcp: duplicate tool %s on %s and %s", name, other, g.path)
				}
				names[name] = g.path
			}
			return nil
		})
	}
	return group.Wait()
}

func (d description) validBootstrap(path string) bool {
	if d.Protected {
		return d.Name == protectedDescription(path).Name && d.validate() == nil
	}
	return (d.Action == nil || d.Action.Policy != PolicyDelegated) && d.validate() == nil
}

func (d description) toolNames() []string {
	if d.Protected {
		return []string{d.Name}
	}
	if d.Action != nil {
		return []string{d.Action.Propose, d.Action.Status}
	}
	var names []string
	if d.Search != nil {
		names = append(names, d.Search.ToolName)
	}
	if d.Detail != nil {
		names = append(names, d.Detail.ToolName)
	}
	return names
}
