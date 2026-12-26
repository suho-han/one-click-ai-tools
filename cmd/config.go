package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/fsutil"
	"github.com/suho-han/one-click-ai-tools/internal/schedule"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
	"golang.org/x/term"
)

func writeConfig() error {
	configPath, err := configFilePath()
	if err != nil {
		return err
	}

	// Spell out what an empty list meant before the version changes its meaning.
	if viper.GetInt("config_version") < update.ConfigVersion {
		saved := withoutEnv(viper.GetViper())
		if saved.IsSet("enabled_tools") && len(splitConfigEntries(saved.GetStringSlice("enabled_tools"))) == 0 {
			viper.Set("enabled_tools", []string{update.AllTools})
		}
		viper.Set("config_version", update.ConfigVersion)
	}
	return writeViperConfigAtomic(configPath)
}

func configFilePath() (string, error) {
	if path := viper.ConfigFileUsed(); path != "" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".oct", "config.yaml"), nil
}

// writeConfigWithUndo is writeConfig plus a func that puts the previous file
// back, for a caller whose next step can still fail.
func writeConfigWithUndo() (undo func() error, err error) {
	path, err := configFilePath()
	if err != nil {
		return nil, err
	}
	previous, readErr := os.ReadFile(path)
	if err := writeConfig(); err != nil {
		return nil, err
	}
	return func() error {
		err := readErr
		switch {
		case readErr == nil:
			err = fsutil.WriteFileAtomic(path, previous, 0o600)
		case os.IsNotExist(readErr):
			err = os.Remove(path)
		}
		if err != nil {
			return fmt.Errorf("failed to restore the previous config: %w", err)
		}
		return nil
	}, nil
}

// setEnabledTools replaces the selection. An empty list enables nothing.
func setEnabledTools(tools []string) {
	viper.Set("enabled_tools", tools)
	viper.Set("config_version", update.ConfigVersion)
}

// writeViperConfigAtomic serializes viper's config to a temp file in the
// target directory and renames it into place. The config holds API tokens,
// so the temp file is created owner-only instead of relying on a post-write
// chmod, and the rename keeps a crash from leaving a truncated config.yaml.
func writeViperConfigAtomic(configPath string) error {
	return writeViperConfigAtomicFrom(configPath, settingsToSave(viper.GetViper(), configPath))
}

// withoutEnv returns a read-only view of settings that ignores OCT_* variables.
func withoutEnv(settings *viper.Viper) *viper.Viper {
	view := *settings
	view.SetEnvPrefix("=") // no variable name can contain "="
	return &view
}

// settingsToSave leaves out values that come from OCT_* variables. Those hold
// for this run only, so the file keeps its own value, or none. A value set by
// the command itself is saved even when a variable has the same one.
func settingsToSave(settings *viper.Viper, configPath string) *viper.Viper {
	file := viper.New()
	file.SetConfigFile(configPath)
	_ = file.ReadInConfig() // a missing file has no values to keep
	saved := withoutEnv(settings)
	out := viper.New()
	for _, key := range settings.AllKeys() {
		value := saved.Get(key)
		// No enabled_tools means all tools in every version of oct. Older ones,
		// such as a stable oct beside this beta, find no tool named "all".
		if key == "enabled_tools" && slices.Equal(saved.GetStringSlice(key), []string{update.AllTools}) {
			continue
		}
		fromEnv := fmt.Sprint(settings.Get(key)) != fmt.Sprint(value)
		if fromEnv && !file.IsSet(key) {
			continue
		}
		out.Set(key, value)
	}
	return out
}

func writeViperConfigAtomicFrom(configPath string, settings *viper.Viper) error {
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		return err
	}
	// Tighten oct's own directory without changing an arbitrary parent chosen
	// via --config (for example /tmp or an existing shared directory).
	if filepath.Base(filepath.Dir(configPath)) == ".oct" {
		if err := os.Chmod(filepath.Dir(configPath), 0o700); err != nil {
			return err
		}
	}
	// Viper picks the config format from the file extension, so the temp
	// file must carry the same extension as the target.
	ext := filepath.Ext(configPath)
	if ext == "" {
		ext = ".yaml"
	}
	tmp, err := os.CreateTemp(filepath.Dir(configPath), filepath.Base(configPath)+".tmp-*"+ext)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := settings.WriteConfigAs(tmpName); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpName, configPath)
}

// splitConfigEntries splits comma-joined config list values (enabled_tools,
// agent_order, ...) into trimmed, non-empty parts. GetStringSlice keeps
// comma-joined entries intact, so every consumer splits them the same way;
// empty parts ("a,,b", trailing comma) are tolerated everywhere.
func splitConfigEntries(values []string) []string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				parts = append(parts, part)
			}
		}
	}
	return parts
}

func runInteractiveConfig(ctx context.Context, out io.Writer) ([]string, []string, bool, *pendingAccountAction, error) {
	enabledTools := update.ConfiguredTools()
	agentOrder := viper.GetStringSlice("agent_order")
	// A fresh install (no config file yet) starts with none checked, so the
	// installer's first-run prompt opens with an empty selection.
	if update.AllToolsEnabled(enabledTools) {
		enabledTools = []string{}
		if existingConfigFile() {
			for _, tool := range update.GetOrderedTools(agentOrder) {
				enabledTools = append(enabledTools, tool.BinaryName)
			}
		}
	}
	model := newConfigModel(enabledTools, agentOrder)
	return runConfigPicker(ctx, out, model, runConfigProgram)
}

// existingConfigFile reports whether viper points at a config file that is
// already on disk, distinguishing a fresh install from a legacy config that
// relies on enabled_tools being unset.
func existingConfigFile() bool {
	path := viper.ConfigFileUsed()
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

var runConfigProgram = func(model configModel) (configModel, error) {
	p := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		return model, err
	}
	m, ok := finalModel.(configModel)
	if !ok {
		return model, fmt.Errorf("unexpected model type")
	}
	return m, nil
}

func runConfigPicker(ctx context.Context, out io.Writer, model configModel, run func(configModel) (configModel, error)) ([]string, []string, bool, *pendingAccountAction, error) {
	var m configModel
	for {
		var err error
		m, err = run(model)
		if err != nil {
			return nil, nil, false, nil, err
		}
		if m.cancelled || m.credentialAction == nil {
			break
		}
		action := *m.credentialAction
		result, err := runPickerCredentialAction(ctx, out, action)
		if err != nil {
			return nil, nil, false, nil, err
		}
		if action.kind == "test" {
			if m.credentialTest == nil {
				m.credentialTest = make(map[string]usage.CredentialTestResult)
			}
			m.credentialTest[action.provider] = result
			m.lastCredentialTest = &result
		} else {
			delete(m.credentialTest, action.provider)
		}
		m.credentialResult = newCredentialActionResult(action, result)
		m.applyWindowSize(m.viewHeight)
		m.done = false
		m.credentialAction = nil
		m.syncCredentialsSection(action.provider)
		model = m
	}
	if m.cancelled {
		return nil, nil, true, nil, nil
	}
	if m.accountAction != nil {
		return nil, nil, false, m.accountAction, nil
	}
	var selected []string
	var order []string
	for _, it := range m.items {
		if isControlItem(it) {
			continue
		}
		if it.check {
			selected = append(selected, it.tool.BinaryName)
		}
		order = append(order, it.tool.BinaryName)
	}
	return selected, order, false, nil, nil
}

// configPromptReader is shared across the multi-prompt config flow. A fresh
// bufio.Reader per prompt would buffer (and silently swallow) input meant for
// the following prompts in the same run.
var configPromptReader *bufio.Reader

func promptReader() *bufio.Reader {
	if configPromptReader == nil {
		configPromptReader = bufio.NewReader(os.Stdin)
	}
	return configPromptReader
}

// readPromptLine returns the next line of input. io.EOF counts as an empty
// line (non-interactive runs); any other read error is surfaced.
func readPromptLine() (string, error) {
	text, err := promptReader().ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("reading input: %w", err)
	}
	return strings.TrimSpace(text), nil
}

func promptToken(prompt string) (string, error) {
	fmt.Print(prompt)
	return readPromptLine()
}

// promptSecret reads a token without echoing it on a terminal, keeping the
// value out of shell scrollback and shared terminal logs. Piped or otherwise
// non-terminal stdin cannot disable echo and falls back to a plain read.
func promptSecret(prompt string) (string, error) {
	fmt.Print(prompt)
	if term.IsTerminal(int(os.Stdin.Fd())) {
		value, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(value)), nil
	}
	return readPromptLine()
}

func promptYesNo(prompt string, defaultYes bool) (bool, error) {
	// Match oct's other confirm prompts (oct update, agent installs): the
	// default choice is the uppercase letter.
	options := "[y/N]"
	if defaultYes {
		options = "[Y/n]"
	}
	fmt.Printf("%s %s: ", prompt, options)
	text, err := readPromptLine()
	if err != nil {
		return false, err
	}
	text = strings.ToLower(text)
	if text == "" {
		return defaultYes, nil
	}
	return text == "y" || text == "yes", nil
}

// configDeviceAuth forces `codex login --device-auth` and skips the login
// method prompt in the codex account flows.
var configDeviceAuth bool

func codexLoginCommand(deviceAuth bool) string {
	if deviceAuth {
		return "codex login --device-auth"
	}
	return "codex login"
}

// codexLoginInstruction is the trailing user instruction for the chosen method.
func codexLoginInstruction(deviceAuth bool) string {
	if deviceAuth {
		return "enter the code it prints on another device"
	}
	return "complete it in the browser"
}

// promptCodexLoginMethod asks how to log in; empty/EOF input means browser.
func promptCodexLoginMethod(out io.Writer) (bool, error) {
	fmt.Fprintln(out, "Codex login method:")
	fmt.Fprintln(out, "  1) Browser login (default)")
	fmt.Fprintln(out, "  2) Device auth (enter a code on another device)")
	fmt.Fprint(out, "Choose [1/2]: ")
	text, err := readPromptLine()
	if err != nil {
		return false, err
	}
	return text == "2", nil
}

func setupTokens(tools []string) error {
	fmt.Println("\n--- Provider Setup ---")
	var needsClaudeAuth, needsGeminiAuth bool

	for _, tool := range tools {
		switch update.NormalizeToolName(tool) {
		case "claude":
			needsClaudeAuth = true
			fmt.Println("✓ Claude Code: OAuth API with 'claude --print /usage' fallback")
		case "commandcode":
			fmt.Println("✓ Command Code: Remote billing API (run 'commandcode login' or set COMMAND_CODE_API_KEY)")
		case "agy":
			needsGeminiAuth = true
			fmt.Println("✓ Antigravity CLI: Quota parsed from 'agy usage' (agy 1.5.22+, never opens a sign-in)")
		case "opencode":
			fmt.Println("✓ OpenCode: Local session logs (~/.opencode/sessions or ~/.config/opencode/sessions)")
		case "codex":
			fmt.Println("✓ OpenAI Codex: Local session logs (~/.codex/sessions)")
		case "cursor-agent":
			fmt.Println("✓ Cursor CLI: Official CLI install, with local workspace storage fallback for usage")
		case "copilot":
			fmt.Println("✓ GitHub Copilot: GitHub quota and billing API")
		}
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		setupProviderCredentials(tools)
	}

	if needsClaudeAuth || needsGeminiAuth {
		fmt.Println("\n--- Authentication Reminders ---")
		if needsClaudeAuth {
			fmt.Println("Claude Code: Run 'claude auth login' to authenticate the Claude CLI.")
		}
		if needsGeminiAuth {
			fmt.Println("Antigravity CLI: Run 'agy' once to authenticate the CLI; oct parses 'agy usage' (agy 1.5.22+).")
		}
	}
	return nil
}

func toolDisplayName(binaryName string) string {
	for _, t := range update.Tools {
		if t.MatchesName(binaryName) {
			return t.Colorize(t.Name)
		}
	}
	return binaryName
}

func printConfigSummary(enabledTools []string) {
	const innerWidth = 55
	fmt.Println()
	printSummaryBorder(innerWidth)
	if len(enabledTools) == 0 {
		printSummaryContent("providers: (none selected)")
	} else {
		colored := make([]string, 0, len(enabledTools))
		for _, tool := range enabledTools {
			colored = append(colored, toolDisplayName(tool))
		}
		printSummaryContent("providers: " + strings.Join(colored, ", "))
	}
	printSummaryBorder(innerWidth)
}

func printSummaryBorder(innerWidth int) {
	fmt.Printf("--||%s||--\n", strings.Repeat("=", innerWidth+2))
}

// appendStandaloneEntries appends the standalone usage-provider names found in
// raw (comma-separated entries allowed) to dst, skipping names already present.
func appendStandaloneEntries(dst, raw []string) []string {
	for _, part := range splitConfigEntries(raw) {
		{
			p, ok := usage.LookupStandalone(part)
			if !ok {
				continue
			}
			dup := false
			for _, existing := range dst {
				if strings.EqualFold(existing, p.Name) {
					dup = true
					break
				}
			}
			if !dup {
				dst = append(dst, p.Name)
			}
		}
	}
	return dst
}

// mergeStandaloneIntoOrder keeps standalone usage providers at their original
// positions in agent_order across an interactive save: the picker only lists
// installable tools, so a plain overwrite would push standalone rows to the
// end and change usage/monitor/menubar ordering. Tool entries the user
// deselected are dropped; newly selected tools are appended after the
// carried-over order.
func mergeStandaloneIntoOrder(newOrder, oldOrder []string) []string {
	if len(oldOrder) == 0 {
		return newOrder
	}
	selected := make(map[string]bool, len(newOrder))
	for _, name := range newOrder {
		selected[update.NormalizeToolName(name)] = true
	}
	merged := make([]string, 0, len(newOrder)+len(oldOrder))
	seen := make(map[string]bool, len(newOrder)+len(oldOrder))
	appendName := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			merged = append(merged, name)
		}
	}
	for _, part := range splitConfigEntries(oldOrder) {
		{
			if p, ok := usage.LookupStandalone(part); ok {
				appendName(p.Name)
				continue
			}
			normalized := update.NormalizeToolName(part)
			if selected[normalized] {
				appendName(normalized)
			}
		}
	}
	for _, name := range newOrder {
		appendName(update.NormalizeToolName(name))
	}
	return merged
}

func printSummaryContent(content string) {
	fmt.Printf("  %s\n", content)
}

// configPickerAvailable is swappable in tests, which run without a terminal.
var configPickerAvailable = func(cmd *cobra.Command) bool {
	return isTerminalPrompt(cmd.InOrStdin(), cmd.OutOrStdout())
}

var configCmd = &cobra.Command{
	Use:     "config",
	GroupID: "manage",
	Short:   "⚙️ Manage configuration (interactive selection if no sub-command)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if !configPickerAvailable(cmd) {
			return errors.New("the interactive picker needs a terminal; use oct config list or oct config set")
		}
		newEnabledTools, newOrder, cancelled, action, err := runInteractiveConfig(cmd.Context(), cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("configuration prompt failed: %w", err)
		}
		if cancelled {
			fmt.Fprintln(cmd.OutOrStdout(), "Configuration cancelled.")
			return nil
		}
		if action != nil {
			// The picker was left via an account row; run that account action
			// only, leaving the tool selection untouched.
			switch action.kind {
			case "reconnect":
				return runReconnectCodexAccountFlow(cmd, action.alias, action.home)
			case "disconnect":
				return runDisconnectCodexAccountFlow(cmd, action.alias)
			default:
				return runAddCodexAccountFlow(cmd)
			}
		}
		// The interactive picker only lists installable tools; keep any
		// standalone usage providers the user enabled by name or in agent_order.
		oldOrder := viper.GetStringSlice("agent_order")
		newEnabledTools = appendStandaloneEntries(newEnabledTools, viper.GetStringSlice("enabled_tools"))
		newEnabledTools = appendStandaloneEntries(newEnabledTools, oldOrder)
		newOrder = mergeStandaloneIntoOrder(newOrder, oldOrder)
		setEnabledTools(newEnabledTools)
		viper.Set("agent_order", newOrder)
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config updated successfully.")
		if len(newEnabledTools) > 0 {
			if err := setupTokens(newEnabledTools); err != nil {
				return err
			}
		}
		printConfigSummary(newEnabledTools)
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set",
	Short: "Set configuration value",
}

var configSetToolsCmd = &cobra.Command{
	Use:   "tools <tool1,tool2,...|all|none>",
	Short: "Set enabled tools",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// splitConfigEntries tolerates empty parts ("a,,b", trailing comma)
		// like every other enabled_tools consumer.
		tools := splitConfigEntries([]string{args[0]})
		if len(tools) == 1 && strings.EqualFold(tools[0], "none") {
			tools = nil
		} else if len(tools) == 0 {
			return fmt.Errorf("no tool provided (use none to disable every tool)")
		}
		validTools := []string{}
		for _, tool := range tools {
			if strings.EqualFold(tool, update.AllTools) {
				validTools = append(validTools, update.AllTools)
				continue
			}
			found := false
			for _, t := range update.Tools {
				if t.MatchesName(tool) {
					validTools = append(validTools, t.BinaryName)
					found = true
					break
				}
			}
			if !found {
				// Standalone usage providers have no update.Tool entry but are
				// valid enabled_tools values (usage-only rows).
				if p, ok := usage.LookupStandalone(tool); ok {
					validTools = append(validTools, p.Name)
					found = true
				}
			}
			if !found {
				return fmt.Errorf("unknown tool: %s", tool)
			}
		}
		setEnabledTools(validTools)
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config updated.")
		return nil
	},
}

var configSetMenubarTitleModeCmd = &cobra.Command{
	Use:   "menubar-title-mode <oct|compact>",
	Short: "Set menubar title display mode",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mode := strings.ToLower(strings.TrimSpace(args[0]))
		if mode != "oct" && mode != "compact" {
			return fmt.Errorf("invalid menubar title mode %q: use oct or compact", mode)
		}
		viper.Set("menubar_title_mode", mode)
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Menubar title mode set to %s.\n", mode)
		return nil
	},
}

var configSetTelemetryEnabledCmd = &cobra.Command{
	Use:   "telemetry-enabled <true|false>",
	Short: "Enable or disable usage analytics",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "true" && args[0] != "false" {
			return fmt.Errorf("invalid telemetry-enabled value: use true or false")
		}
		viper.Set("telemetry_enabled", args[0] == "true")
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config updated.")
		return nil
	},
}

var configResetCmd = &cobra.Command{
	Use:   "reset",
	Short: "Reset tool selection, title mode and session refresh to defaults",
	Long: `Enable every tool, reset the menubar title mode, and turn scheduled session
refresh off. Accounts, credentials, alerts and other settings are kept.
Asks first on a terminal unless --yes is given.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if yes, _ := cmd.Flags().GetBool("yes"); !yes && isTerminalPrompt(cmd.InOrStdin(), cmd.OutOrStdout()) {
			ok, err := promptYesNo("Reset tool selection, menubar title mode and session refresh? (accounts, credentials and alerts are kept)", false)
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(cmd.OutOrStdout(), "Cancelled.")
				return nil
			}
		}
		setEnabledTools([]string{update.AllTools})
		viper.Set("menubar_title_mode", "oct")
		scheduler, err := scheduleStatusScheduler()
		if err != nil {
			return fmt.Errorf("scheduler unavailable: %w", err)
		}
		if err := saveSessionRefresh(scheduler, false, schedule.DailyInterval, schedule.DefaultHour); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config reset to defaults.")
		return nil
	},
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "Show current configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		if configListJSON {
			snapshot, err := buildConfigSnapshot(configPathForDisplay())
			if err != nil {
				return err
			}
			if configListProbeVersions {
				attachToolVersions(cmd.Context(), &snapshot)
			}
			encoder := json.NewEncoder(out)
			encoder.SetIndent("", "  ")
			return encoder.Encode(snapshot)
		}
		fmt.Fprintln(out, "=== one-click-tools config ===")
		fmt.Fprintf(out, "Config file: %s\n\n", configPathForDisplay())

		enabledTools := update.ConfiguredTools()
		titleMode := normalizedMenubarTitleMode(viper.GetString("menubar_title_mode"))
		fmt.Fprintf(out, "Menubar title mode: %s\n", titleMode)
		fmt.Fprintf(out, "Usage analytics enabled: %t\n", viper.GetBool("telemetry_enabled"))
		// The registered job, like the JSON output and the settings window: the
		// saved value alone can say "enabled" with no job behind it.
		refresh, err := buildSessionRefreshSnapshot()
		if err != nil {
			fmt.Fprintf(out, "Session refresh: unknown (%v)\n\n", err)
		} else {
			fmt.Fprintf(out, "Session refresh enabled: %v\n", refresh.Enabled)
			fmt.Fprintf(out, "Session refresh interval: %s\n", refresh.Interval)
			fmt.Fprintf(out, "Session refresh hour: %d\n\n", refresh.Hour)
		}
		fmt.Fprintln(out, "Enabled tools (agent-update):")

		for _, t := range update.Tools {
			if configToolEnabled(enabledTools, t) {
				fmt.Fprintf(out, "  ✓ %s\n", t.Colorize(t.Name))
			} else {
				fmt.Fprintf(out, "  ✗ %s\n", t.Colorize(t.Name))
			}
		}

		// Standalone usage providers ride in enabled_tools but are not
		// agent-update targets; report them so this text view covers every
		// provider the JSON snapshot (and the menubar) shows.
		fmt.Fprintln(out, "\nStandalone usage providers (usage-only):")
		shownStandalone := map[string]bool{}
		foundStandalone := false
		for _, part := range splitConfigEntries(enabledTools) {
			{
				p, ok := usage.LookupStandalone(part)
				if !ok || shownStandalone[p.Name] {
					continue
				}
				shownStandalone[p.Name] = true
				foundStandalone = true
				fmt.Fprintf(out, "  ✓ %s\n", p.Name)
			}
		}
		if !foundStandalone {
			fmt.Fprintln(out, "  (none)")
		}
		return nil
	},
}

var configListProbeVersions bool

// attachToolVersions fills each installable tool's installed version by
// running the same manager-resolution probe agent-update uses (ExplainPlans).
// Best-effort: individual probe failures leave the version empty (the
// menubar hides the label), and the whole pass is time-bounded so a wedged
// probe cannot hang a settings load.
func attachToolVersions(ctx context.Context, snapshot *configSnapshot) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var tools []update.Tool
	for _, status := range snapshot.Tools {
		if tool, ok := canonicalConfigTool(status.BinaryName); ok {
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		return
	}
	versions := make(map[string]string, len(tools))
	for _, plan := range update.ExplainPlans(ctx, tools) {
		versions[plan.Tool.BinaryName] = displayVersion(plan.VersionBefore)
	}
	for i := range snapshot.Tools {
		if version, ok := versions[snapshot.Tools[i].BinaryName]; ok {
			snapshot.Tools[i].Version = version
		}
	}
}

// displayVersion cleans a tool's raw --version output into the short string
// the settings chip shows: the trailing parenthetical is dropped
// ("2.1.288 (Claude Code)") and a version-like token is extracted from
// wordy outputs ("opencode v2.0.20" -> "2.0.20"). The raw string is what
// agent-update reports, so this cleanup stays in the snapshot layer.
func displayVersion(raw string) string {
	version := strings.TrimSpace(raw)
	if idx := strings.Index(version, " ("); idx > 0 {
		version = strings.TrimSpace(version[:idx])
	}
	for _, token := range strings.Fields(version) {
		if !versionLike(token) {
			continue
		}
		token = strings.TrimPrefix(strings.TrimPrefix(token, "v"), "V")
		return strings.TrimRight(token, ".")
	}
	return version
}

// versionLike reports whether a token reads as a version: an optional "v"
// prefix followed by a digit ("1.2.3", "v2.0.20", "2026.09.18-9a7762b").
func versionLike(token string) bool {
	token = strings.TrimPrefix(strings.TrimPrefix(token, "v"), "V")
	if token == "" || token[0] < '0' || token[0] > '9' {
		return false
	}
	return true
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.Flags().BoolVar(&configDeviceAuth, "device-auth", false,
		"use 'codex login --device-auth' when adding or reconnecting a codex account")
	configCmd.AddCommand(configListCmd)
	configListCmd.Flags().BoolVar(&configListProbeVersions, "probe-versions", false,
		"with --json, also probe each tool's installed version (slower)")
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configResetCmd)
	configResetCmd.Flags().BoolP("yes", "y", false, "Reset without the confirmation prompt")
	configSetCmd.AddCommand(configSetToolsCmd)
	configSetCmd.AddCommand(configSetMenubarTitleModeCmd)
	configSetCmd.AddCommand(configSetTelemetryEnabledCmd)
	configCmd.AddCommand(configAccountCmd)
	configAccountCmd.AddCommand(configAccountAddCmd)
	configAccountCmd.AddCommand(configAccountRemoveCmd)
	configAccountCmd.AddCommand(configAccountListCmd)
}
