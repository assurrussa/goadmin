// goadmin-mcp serves selected admin resources and confirmed actions over local MCP stdio.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/assurrussa/goadmin/features/mcp"
)

func main() {
	cfg, err := parseConfig(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		ctx := context.Background()
		if cfg.fromFile {
			err = mcp.RunStdioWithConfig(ctx, cfg.StdioConfig)
		} else {
			err = mcp.RunStdio(ctx, cfg.Origin, cfg.ResourcePaths[0])
		}
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type commandConfig struct {
	mcp.StdioConfig
	fromFile bool
}

func parseConfig(args []string, getenv func(string) string, stderr io.Writer) (commandConfig, error) {
	var cfg commandConfig
	flags := flag.NewFlagSet("goadmin-mcp", flag.ContinueOnError)
	flags.SetOutput(stderr)
	file := flags.String("config", "", "version 1 JSON file; excludes the legacy flags and ignores their environment variables")
	origin := flags.String("admin-url", "", "admin origin, defaults to GOADMIN_URL")
	path := flags.String("resource-path", "", "one resource path, defaults to GOADMIN_MCP_RESOURCE_PATH")
	if err := flags.Parse(args); err != nil {
		return cfg, err
	}
	if flags.NArg() != 0 {
		return cfg, errors.New("mcp: unexpected positional arguments")
	}
	explicit := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if explicit["config"] {
		if explicit["admin-url"] || explicit["resource-path"] || *file == "" {
			return cfg, errors.New("mcp: -config needs a file and cannot be combined with -admin-url or -resource-path")
		}
		f, err := os.Open(*file)
		if err != nil {
			return cfg, errors.New("mcp: could not open config file")
		}
		defer f.Close()
		cfg.StdioConfig, err = decodeConfig(f)
		cfg.fromFile = true
		return cfg, err
	}
	if !explicit["admin-url"] {
		*origin = getenv("GOADMIN_URL")
	}
	if !explicit["resource-path"] {
		*path = getenv("GOADMIN_MCP_RESOURCE_PATH")
	}
	cfg.StdioConfig = mcp.StdioConfig{Origin: *origin, ResourcePaths: []string{*path}}
	return cfg, nil
}

func decodeConfig(r io.Reader) (mcp.StdioConfig, error) {
	var cfg mcp.StdioConfig
	invalid := errors.New("mcp: expected a version 1 configuration with admin_url and resource_paths")
	dec := json.NewDecoder(r)
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return cfg, invalid
	}
	var version int
	fields := map[string]any{"version": &version, "admin_url": &cfg.Origin, "resource_paths": &cfg.ResourcePaths}
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		dst := fields[key]
		if err != nil || !ok || dst == nil {
			return cfg, errors.New("mcp: repeated or unknown config field")
		}
		if err := dec.Decode(dst); err != nil {
			return cfg, invalid
		}
		delete(fields, key)
	}
	token, err := dec.Token()
	if err != nil || token != json.Delim('}') || len(fields) != 0 ||
		version != 1 || cfg.Origin == "" || len(cfg.ResourcePaths) == 0 {
		return cfg, invalid
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return cfg, errors.New("mcp: unexpected data after config object")
	}
	return cfg, nil
}
