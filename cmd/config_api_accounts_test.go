package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestBuildConfigSnapshotListsEditableAccountsOnly(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("codex_accounts", []map[string]string{
		{"name": "legacy", "home": "~/.codex-legacy"},
	})
	viper.Set("accounts", map[string][]map[string]string{
		"codex": {
			{"name": "work", "home": "~/.codex-work"},
			{"name": "tok", "home": "~/tok", "key": "sk-secret", "env": "TOK_KEY"},
			{"name": "legacy", "home": "~/.codex-legacy-2"},
		},
		"kimi": {
			{"name": "personal", "home": "~/kimi-personal"},
		},
	})

	snapshot := mustBuildConfigSnapshot(t, "/tmp/oct.yaml")
	// The legacy entry keeps its original slot while the accounts-key entry
	// replaces it in place; reserved key/env accounts stay hidden.
	want := []configAccountSnapshot{
		{Provider: "codex", Name: "legacy", Home: "~/.codex-legacy-2"},
		{Provider: "codex", Name: "work", Home: "~/.codex-work"},
		{Provider: "kimi", Name: "personal", Home: "~/kimi-personal"},
	}
	if len(snapshot.Accounts) != len(want) {
		t.Fatalf("Accounts = %+v, want %+v", snapshot.Accounts, want)
	}
	for i := range want {
		if snapshot.Accounts[i] != want[i] {
			t.Fatalf("Accounts[%d] = %+v, want %+v", i, snapshot.Accounts[i], want[i])
		}
	}

	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	for _, forbidden := range []string{"sk-secret", "TOK_KEY", `"key"`, `"env"`} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("snapshot JSON leaked reserved account field %q: %s", forbidden, data)
		}
	}
}

func TestApplyConfigUpdateAccountsReplacesEditableListAndPreservesReserved(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("codex_accounts", []map[string]string{
		{"name": "legacy", "home": "~/.codex-legacy"},
	})
	viper.Set("accounts", map[string][]map[string]string{
		"codex": {
			{"name": "old", "home": "~/.codex-old"},
			{"name": "tok", "home": "~/tok", "key": "sk-secret", "env": "TOK_KEY"},
		},
		"kimi": {
			{"name": "personal", "home": "~/kimi-personal"},
		},
	})

	payload, err := parseConfigUpdatePayload(`{"accounts":[
		{"provider":"Codex","name":"Work","home":" ~/.codex-work "},
		{"provider":"qwen","name":"local","home":"~/qwen-local"}
	]}`)
	if err != nil {
		t.Fatalf("parseConfigUpdatePayload: %v", err)
	}
	if err := applyConfigUpdate(payload); err != nil {
		t.Fatalf("applyConfigUpdate: %v", err)
	}

	entries := usage.AccountConfigEntries()
	if len(entries) != 3 {
		t.Fatalf("entries = %+v, want reserved tok plus work and local", entries)
	}
	if entries[0].Provider != "codex" || entries[0].Name != "tok" || entries[0].Key != "sk-secret" || entries[0].Env != "TOK_KEY" {
		t.Fatalf("reserved entry = %+v, want untouched tok", entries[0])
	}
	if entries[1].Provider != "codex" || entries[1].Name != "work" || entries[1].Home != "~/.codex-work" {
		t.Fatalf("entries[1] = %+v, want normalized codex:work", entries[1])
	}
	if entries[2].Provider != "qwen" || entries[2].Name != "local" || entries[2].Home != "~/qwen-local" {
		t.Fatalf("entries[2] = %+v, want qwen:local", entries[2])
	}
	// Legacy codex_accounts must not resurface removed entries.
	legacy := viper.Get("codex_accounts")
	switch list := legacy.(type) {
	case []map[string]string:
		if len(list) != 0 {
			t.Fatalf("codex_accounts = %#v, want emptied legacy list", legacy)
		}
	case []interface{}:
		if len(list) != 0 {
			t.Fatalf("codex_accounts = %#v, want emptied legacy list", legacy)
		}
	default:
		t.Fatalf("codex_accounts = %#v, want emptied legacy list", legacy)
	}
}

func TestApplyConfigUpdateAccountsOmitsFieldLeavesAccountsUntouched(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("accounts", map[string][]map[string]string{
		"codex": {{"name": "work", "home": "~/.codex-work"}},
	})
	viper.Set("session_refresh_enabled", false)

	payload, err := parseConfigUpdatePayload(`{"session_refresh_enabled":true}`)
	if err != nil {
		t.Fatalf("parseConfigUpdatePayload: %v", err)
	}
	if err := applyConfigUpdate(payload); err != nil {
		t.Fatalf("applyConfigUpdate: %v", err)
	}
	entries := usage.AccountConfigEntries()
	if len(entries) != 1 || entries[0].Name != "work" || entries[0].Home != "~/.codex-work" {
		t.Fatalf("entries = %+v, want unchanged codex:work", entries)
	}
	if !viper.GetBool("session_refresh_enabled") {
		t.Fatal("session_refresh_enabled was not applied")
	}
}

func TestApplyConfigUpdateAccountsEmptyClearsEditableAccounts(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("accounts", map[string][]map[string]string{
		"codex": {
			{"name": "work", "home": "~/.codex-work"},
			{"name": "tok", "home": "~/tok", "key": "sk-secret"},
		},
	})

	payload, err := parseConfigUpdatePayload(`{"accounts":[]}`)
	if err != nil {
		t.Fatalf("parseConfigUpdatePayload: %v", err)
	}
	if payload.Accounts == nil {
		t.Fatal("accounts:[] must decode as a non-nil replacement list")
	}
	if err := applyConfigUpdate(payload); err != nil {
		t.Fatalf("applyConfigUpdate: %v", err)
	}
	entries := usage.AccountConfigEntries()
	if len(entries) != 1 || entries[0].Name != "tok" || entries[0].Key != "sk-secret" {
		t.Fatalf("entries = %+v, want only reserved tok", entries)
	}
}

func TestApplyConfigUpdateAccountsRejectsInvalidPayloadWithoutMutation(t *testing.T) {
	cases := map[string]string{
		"unsupported provider": `{"accounts":[{"provider":"claude","name":"work","home":"~/work"}]}`,
		"invalid name":         `{"accounts":[{"provider":"codex","name":"has space","home":"~/work"}]}`,
		"empty name":           `{"accounts":[{"provider":"codex","name":"","home":"~/work"}]}`,
		"empty home":           `{"accounts":[{"provider":"codex","name":"work","home":"  "}]}`,
		"duplicate account": `{"accounts":[
			{"provider":"codex","name":"work","home":"~/one"},
			{"provider":"codex","name":"Work","home":"~/two"}
		]}`,
		"reserved collision": `{"accounts":[{"provider":"codex","name":"tok","home":"~/other"}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			t.Cleanup(viper.Reset)
			viper.Reset()
			viper.Set("enabled_tools", []string{"codex"})
			viper.Set("accounts", map[string][]map[string]string{
				"codex": {
					{"name": "keep", "home": "~/.codex-keep"},
					{"name": "tok", "home": "~/tok", "key": "sk-secret"},
				},
			})

			parameterized := strings.Replace(raw, `"accounts":[`, `"enabled_tools":["claude"],"accounts":[`, 1)
			payload, err := parseConfigUpdatePayload(parameterized)
			if err != nil {
				t.Fatalf("parseConfigUpdatePayload: %v", err)
			}
			if err := applyConfigUpdate(payload); err == nil {
				t.Fatal("applyConfigUpdate accepted invalid accounts payload")
			}
			if got := viper.GetStringSlice("enabled_tools"); len(got) != 1 || got[0] != "codex" {
				t.Fatalf("enabled_tools mutated to %v, want [codex]", got)
			}
			entries := usage.AccountConfigEntries()
			if len(entries) != 2 || entries[0].Name != "keep" || entries[1].Name != "tok" || entries[1].Key != "sk-secret" {
				t.Fatalf("accounts mutated to %+v, want unchanged keep+tok", entries)
			}
		})
	}
}

func TestApplyConfigUpdateAndSaveClearsRemovedLegacyAccount(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	tmp := t.TempDir()
	configFile := filepath.Join(tmp, ".oct", "config.yaml")
	viper.SetConfigFile(configFile)
	viper.Set("codex_accounts", []map[string]string{
		{"name": "legacy", "home": "~/.codex-legacy"},
	})
	viper.Set("accounts", map[string][]map[string]string{
		"codex": {{"name": "work", "home": "~/.codex-work"}},
	})
	payload, err := parseConfigUpdatePayload(`{"accounts":[{"provider":"codex","name":"work","home":"~/.codex-work"}]}`)
	if err != nil {
		t.Fatalf("parseConfigUpdatePayload: %v", err)
	}
	if err := applyConfigUpdateAndSave(payload); err != nil {
		t.Fatalf("applyConfigUpdateAndSave: %v", err)
	}

	viper.Reset()
	viper.SetConfigFile(configFile)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatalf("reload config: %v", err)
	}
	entries := usage.AccountConfigEntries()
	if len(entries) != 1 || entries[0].Provider != "codex" || entries[0].Name != "work" || entries[0].Home != "~/.codex-work" {
		t.Fatalf("reloaded entries = %+v, want only codex:work (legacy account must not resurface)", entries)
	}
}

func TestApplyConfigUpdateAndSavePersistsAccountsForReload(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	tmp := t.TempDir()
	configFile := filepath.Join(tmp, ".oct", "config.yaml")
	viper.SetConfigFile(configFile)
	viper.Set("accounts", map[string][]map[string]string{
		"codex": {{"name": "old", "home": "~/.codex-old"}},
	})
	payload, err := parseConfigUpdatePayload(`{"accounts":[{"provider":"codex","name":"work","home":"~/.codex-work"}]}`)
	if err != nil {
		t.Fatalf("parseConfigUpdatePayload: %v", err)
	}
	if err := applyConfigUpdateAndSave(payload); err != nil {
		t.Fatalf("applyConfigUpdateAndSave: %v", err)
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "accounts:") || !strings.Contains(string(data), ".codex-work") || strings.Contains(string(data), "codex-old") {
		t.Fatalf("saved config = %s, want only codex:work", data)
	}
	if info, err := os.Stat(configFile); err != nil {
		t.Fatalf("stat config: %v", err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %o, want 0600", info.Mode().Perm())
	}

	// Reload from disk so the YAML shape is verified, not just in-memory viper.
	viper.Reset()
	viper.SetConfigFile(configFile)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatalf("reload config: %v", err)
	}
	entries := usage.AccountConfigEntries()
	if len(entries) != 1 || entries[0].Provider != "codex" || entries[0].Name != "work" || entries[0].Home != "~/.codex-work" {
		t.Fatalf("reloaded entries = %+v, want codex:work", entries)
	}
}
