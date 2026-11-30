package main

import (
	"encoding/hex"
	"errors"
	"os"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const remoteMCPModuleKey = "remote-mcp"

func starterRemoteModule(catalog *mcp.Catalog) (host.Module, error) {
	key, err := hex.DecodeString(os.Getenv("MCP_REMOTE_HMAC_KEY"))
	if err != nil || len(key) != 32 {
		return host.Module{}, errors.New("MCP_REMOTE_HMAC_KEY must be a dedicated 32-byte hex-encoded key")
	}
	clientID, callback := os.Getenv("MCP_REMOTE_CLIENT_ID"), os.Getenv("MCP_REMOTE_CLIENT_CALLBACK")
	if (clientID == "") != (callback == "") {
		return host.Module{}, errors.New("MCP_REMOTE_CLIENT_ID and MCP_REMOTE_CLIENT_CALLBACK must be supplied together")
	}
	var clients []mcp.RemoteClient
	if clientID != "" {
		clients = []mcp.RemoteClient{{ID: clientID, RedirectURI: callback}}
	}
	registration := os.Getenv("MCP_REMOTE_CHATGPT_DCR")
	if registration != "" && registration != "0" && registration != "1" {
		return host.Module{}, errors.New("MCP_REMOTE_CHATGPT_DCR must be 0 or 1")
	}
	return mcp.RemoteModule(mcp.RemoteConfig{
		Catalog: catalog, HMACKey: key, Clients: clients, AllowChatGPTRegistration: registration == "1",
	})
}
