package update

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/ui"
)

// colorEnabled gates every ANSI color in this package; swappable in tests.
var colorEnabled = ui.ColorEnabled

type Tool struct {
	Name          string
	Package       string
	BinaryName    string
	BinaryAliases []string
	BrewPackage   string
	Icon          string
	LobeIcon      string
	HexColor      string
}

func (t Tool) BrewTarget() string {
	if t.BrewPackage != "" {
		return t.BrewPackage
	}
	return t.BinaryName
}

func (t Tool) MatchesName(name string) bool {
	normalized := NormalizeToolName(name)
	if normalized == NormalizeToolName(t.BinaryName) {
		return true
	}
	for _, alias := range t.BinaryAliases {
		if normalized == NormalizeToolName(alias) {
			return true
		}
	}
	return false
}

func (t Tool) hexRGB() (uint8, uint8, uint8, bool) {
	if len(t.HexColor) != 7 || t.HexColor[0] != '#' {
		return 0, 0, 0, false
	}
	r, err1 := strconv.ParseUint(t.HexColor[1:3], 16, 8)
	g, err2 := strconv.ParseUint(t.HexColor[3:5], 16, 8)
	b, err3 := strconv.ParseUint(t.HexColor[5:7], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return uint8(r), uint8(g), uint8(b), true
}

func (t Tool) Colorize(text string) string {
	r, g, b, ok := t.hexRGB()
	if !ok || !colorEnabled() {
		return text
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[0m", r, g, b, text)
}

func (t Tool) ColorizeWithBackgroundBlackText(text string) string {
	r, g, b, ok := t.hexRGB()
	if !ok || !colorEnabled() {
		return text
	}
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm\x1b[30m%s\x1b[0m", r, g, b, text)
}

var Tools = []Tool{
	{
		Name:          "Claude Code",
		Package:       "@anthropic-ai/claude-code",
		BinaryName:    "claude",
		BinaryAliases: []string{"claude-code"},
		BrewPackage:   "claude-code",
		Icon:          "🤖",
		LobeIcon:      "ClaudeCode",
		HexColor:      "#D97757",
	},
	{
		Name:          "Command Code",
		Package:       "command-code",
		BinaryName:    "commandcode",
		BinaryAliases: []string{"command-code", "cmd", "cmdc"},
		Icon:          "⌘",
		LobeIcon:      "CommandCode",
		HexColor:      "#60A5FA",
	},
	{
		Name:          "Cursor CLI",
		Package:       "cursor-agent",
		BinaryName:    "cursor-agent",
		BinaryAliases: []string{"cursor", "agent"},
		BrewPackage:   "cursor-agent",
		Icon:          "▣",
		LobeIcon:      "Cursor",
		HexColor:      "#E6EDF3",
	},
	{
		Name:          "OpenCode",
		Package:       "opencode-ai",
		BinaryName:    "opencode",
		BinaryAliases: []string{"opencode-ai"},
		BrewPackage:   "opencode",
		Icon:          "🧩",
		LobeIcon:      "OpenCode",
		HexColor:      "#4F46E5",
	},
	{
		Name:        "OpenAI Codex",
		Package:     "@openai/codex",
		BinaryName:  "codex",
		BrewPackage: "codex",
		Icon:        "⚛️",
		LobeIcon:    "Codex",
		HexColor:    "#00A67E",
	},
	{
		Name:          "Antigravity CLI",
		Package:       "github.com/google-antigravity/antigravity-cli",
		BinaryName:    "agy",
		BinaryAliases: []string{"antigravity", "gemini", "gemini-cli"},
		Icon:          "✨",
		LobeIcon:      "GeminiCLI",
		HexColor:      "#4285F4",
	},
	{
		Name:        "GitHub Copilot",
		Package:     "@github/copilot",
		BinaryName:  "copilot",
		BrewPackage: "copilot-cli",
		Icon:        "🐙",
		LobeIcon:    "GithubCopilot",
		HexColor:    "#BC8CF2",
	},
	{
		Name:       "Kimi Code",
		Package:    "@moonshot-ai/kimi-code",
		BinaryName: "kimi",
		Icon:       "🌙",
		LobeIcon:   "Moonshot",
		// Kimi's brand near-black (#16191E) was unreadable on dark terminals;
		// a light slate keeps the row legible on both dark and light themes.
		HexColor: "#9AA5CE",
	},
	{
		Name:       "Qwen Code",
		Package:    "@qwen-code/qwen-code",
		BinaryName: "qwen",
		Icon:       "🟣",
		LobeIcon:   "QwenCode",
		HexColor:   "#615CED",
	},
	{
		Name:       "MiniMax",
		Package:    "mmx-cli",
		BinaryName: "mmx",
		Icon:       "🌀",
		LobeIcon:   "MiniMax",
		HexColor:   "#FF4D4F",
	},
}

func NormalizeToolName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "none":
		return ""
	case "claude-code":
		return "claude"
	case "command-code", "cmd", "cmdc":
		return "commandcode"
	case "cursor", "agent":
		return "cursor-agent"
	case "antigravity", "gemini", "gemini-cli":
		return "agy"
	case "minimax":
		// The Tool binary is mmx; ordering/config flows speak either name.
		return "mmx"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}
func splitToolNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		for _, part := range strings.Split(name, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func canonicalToolMap() map[string]Tool {
	toolMap := make(map[string]Tool, len(Tools))
	for _, t := range Tools {
		toolMap[NormalizeToolName(t.BinaryName)] = t
	}
	return toolMap
}

func GetOrderedTools(order []string) []Tool {
	order = splitToolNames(order)
	if len(order) == 0 {
		return Tools
	}

	ordered := make([]Tool, 0, len(Tools))
	toolMap := canonicalToolMap()
	seen := make(map[string]bool, len(Tools))

	for _, name := range order {
		normalized := NormalizeToolName(name)
		if normalized == "" || seen[normalized] {
			continue
		}
		if t, ok := toolMap[normalized]; ok {
			ordered = append(ordered, t)
			seen[normalized] = true
		}
	}

	for _, t := range Tools {
		normalized := NormalizeToolName(t.BinaryName)
		if seen[normalized] {
			continue
		}
		ordered = append(ordered, t)
	}

	return ordered
}

// AllTools in enabled_tools selects every installable tool.
const AllTools = "all"

// ConfigVersion marks configs in which an empty enabled_tools means "none".
// Configs without it come from versions that read an empty list as "all".
const ConfigVersion = 2

// ConfiguredTools returns the enabled_tools setting. It is [AllTools] when the
// setting is absent, or empty in a config older than ConfigVersion.
func ConfiguredTools() []string {
	if !viper.IsSet("enabled_tools") {
		return []string{AllTools}
	}
	enabled := viper.GetStringSlice("enabled_tools")
	if len(splitToolNames(enabled)) == 0 && viper.GetInt("config_version") < ConfigVersion {
		return []string{AllTools}
	}
	return enabled
}

// AllToolsEnabled reports whether an enabled_tools value selects every
// installable tool.
func AllToolsEnabled(enabled []string) bool {
	for _, name := range splitToolNames(enabled) {
		if strings.EqualFold(name, AllTools) {
			return true
		}
	}
	return false
}

// GetFilteredTools returns the subset of ordered that is listed in enabled,
// preserving the ordered list's sequence. agent_order is the documented
// execution priority (the settings UI reorders it with arrow controls), so
// consumers must not fall back to the enabled list's order when the two
// diverge — e.g. after `config set tools`, which rewrites enabled_tools in
// typed order while leaving agent_order alone.
func GetFilteredTools(enabled []string, ordered []Tool) []Tool {
	if AllToolsEnabled(enabled) {
		return ordered
	}
	enabledNames := splitToolNames(enabled)
	result := make([]Tool, 0, len(enabledNames))
	seen := make(map[string]bool, len(enabledNames))
	for _, t := range ordered {
		if seen[t.BinaryName] {
			continue
		}
		for _, name := range enabledNames {
			if t.MatchesName(name) {
				result = append(result, t)
				seen[t.BinaryName] = true
				break
			}
		}
	}
	return result
}

// resolveOnlyTools maps an explicit --only selection onto the ordered tool
// registry, bypassing the enabled_tools filter. It returns nil (with no
// error) when the selection is empty — meaning "no restriction" — and an
// error naming every known tool when any selected name matches nothing.
func resolveOnlyTools(only []string, ordered []Tool) ([]Tool, error) {
	names := splitToolNames(only)
	if len(names) == 0 {
		return nil, nil
	}
	matched := make([]Tool, 0, len(names))
	matchedNames := make(map[string]bool, len(names))
	for _, t := range ordered {
		for _, name := range names {
			normalized := NormalizeToolName(name)
			if normalized == "" || matchedNames[normalized] {
				continue
			}
			if t.MatchesName(name) {
				matched = append(matched, t)
				matchedNames[normalized] = true
				break
			}
		}
	}
	var unmatched []string
	for _, name := range names {
		if !matchedNames[NormalizeToolName(name)] {
			unmatched = append(unmatched, name)
		}
	}
	if len(unmatched) > 0 {
		valid := make([]string, 0, len(ordered))
		for _, t := range ordered {
			valid = append(valid, t.BinaryName)
		}
		return nil, fmt.Errorf(
			"unknown tool(s): %s (valid tools: %s)",
			strings.Join(unmatched, ", "),
			strings.Join(valid, ", "),
		)
	}
	return matched, nil
}
