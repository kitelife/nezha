package main

import (
	"encoding/json"
	"testing"
)

func TestNormalizeAISettingsMigratesLegacyLogoscode(t *testing.T) {
	var settings AISettings
	raw := `{"engine":"logoscode","logoscode":{"command":"logoscode","model":"acme/model","extra_args":"run --format json"},"providers":[],"active_index":0,"proxy":"  "}`
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		t.Fatalf("unmarshal legacy settings: %v", err)
	}
	out := normalizeAISettings(settings)
	if out.Engine != "agentcli" {
		t.Errorf("engine = %q, want agentcli", out.Engine)
	}
	if out.AgentCLI.Command != "logoscode" || out.AgentCLI.Model != "acme/model" || out.AgentCLI.ExtraArgs != "run --format json" {
		t.Errorf("agent_cli = %+v", out.AgentCLI)
	}
	if out.Proxy != "" {
		t.Errorf("proxy = %q, want trimmed empty", out.Proxy)
	}
}

func TestNormalizeAISettingsKeepsAgentCLI(t *testing.T) {
	out := normalizeAISettings(AISettings{
		Engine:   "agentcli",
		AgentCLI: AgentCLISettings{Command: " claude ", Model: " gpt-5 ", ExtraArgs: " -p {prompt} "},
	})
	if out.Engine != "agentcli" {
		t.Errorf("engine = %q", out.Engine)
	}
	if out.AgentCLI.Command != "claude" || out.AgentCLI.Model != "gpt-5" || out.AgentCLI.ExtraArgs != "-p {prompt}" {
		t.Errorf("agent_cli = %+v", out.AgentCLI)
	}
}
