package update

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

type Manager string

const (
	Npm                  Manager = "npm"
	Brew                 Manager = "brew"
	Pnpm                 Manager = "pnpm"
	Yarn                 Manager = "yarn"
	Cargo                Manager = "cargo"
	GoInstall            Manager = "go-install"
	Pip                  Manager = "pip"
	ClaudeNative         Manager = "claude-native"
	OpenCodeNative       Manager = "opencode-native"
	CopilotNative        Manager = "copilot-native"
	CursorNative         Manager = "cursor-native"
	CursorAgent          Manager = "cursor-agent"
	AntigravityUpdater   Manager = "antigravity-updater"
	AntigravityInstaller Manager = "antigravity-installer"
	ClaudeInstaller      Manager = "claude-installer"
	CodexInstaller       Manager = "codex-installer"
	CopilotInstaller     Manager = "copilot-installer"
	KimiInstaller        Manager = "kimi-installer"
	QwenInstaller        Manager = "qwen-installer"
	OpenCodeInstaller    Manager = "opencode-installer"
	Unknown              Manager = "unknown"
)

// npmFreeInstallScripts maps each script installer to the tool's official
// one-line install script (the upstreams' documented non-npm install path).
var npmFreeInstallScripts = map[Manager]string{
	ClaudeInstaller:   "https://claude.ai/install.sh",
	CodexInstaller:    "https://github.com/openai/codex/releases/latest/download/install.sh",
	CopilotInstaller:  "https://gh.io/copilot-install",
	KimiInstaller:     "https://code.kimi.com/kimi-code/install.sh",
	QwenInstaller:     "https://qwen-code-assets.oss-cn-hangzhou.aliyuncs.com/installation/install-qwen-standalone.sh",
	OpenCodeInstaller: "https://opencode.ai/install",
}

// httpsOnlyCurl starts every curl whose output is piped into a shell: the
// request and any redirect must stay on https, with TLS 1.2 or newer.
const httpsOnlyCurl = "curl --proto '=https' --proto-redir '=https' --tlsv1.2"

func curlToBash(flags, url string) string {
	return httpsOnlyCurl + " " + flags + " " + url + " | bash"
}

// remoteScript returns the shell pipeline of a manager that downloads a vendor
// script and executes it; ok is false for every other manager.
func (m Manager) remoteScript() (pipeline string, ok bool) {
	switch m {
	case CursorAgent:
		return curlToBash("-fsS", "https://cursor.com/install"), true
	case AntigravityInstaller:
		return curlToBash("-fsSL", "https://antigravity.google/cli/install.sh"), true
	}
	if url, ok := npmFreeInstallScripts[m]; ok {
		return curlToBash("-fsSL", url), true
	}
	return "", false
}

// npmFreeInstallerManagers maps the normalized binary names of tools that
// publish an official standalone install script, used when the default npm
// install cannot run because npm itself is missing. Tools absent from this
// map (MiniMax, Command Code) are npm-only upstream and get guidance instead.
var npmFreeInstallerManagers = map[string]Manager{
	"claude":   ClaudeInstaller,
	"codex":    CodexInstaller,
	"copilot":  CopilotInstaller,
	"kimi":     KimiInstaller,
	"qwen":     QwenInstaller,
	"opencode": OpenCodeInstaller,
}

// managerProbeBinary names the backing executable of package-manager
// managers; script installer managers run curl|bash and have none.
var managerProbeBinary = map[Manager]string{
	Npm:       "npm",
	Brew:      "brew",
	Pnpm:      "pnpm",
	Yarn:      "yarn",
	Cargo:     "cargo",
	GoInstall: "go",
	Pip:       "python3",
}

var (
	binaryLookup          = lookPathWithBootstrap
	commandOutput         = defaultCommandOutput
	errExecutableNotFound = exec.ErrNotFound
)

// installerGOOS allows the fallback selection to be checked on non-Windows
// test hosts without attempting to execute a shell installer.
var installerGOOS = runtime.GOOS
var noChangePatterns = map[Manager][]string{
	Npm:                {"up to date"},
	Pnpm:               {"already up to date"},
	Yarn:               {"already up to date"},
	Brew:               {"already installed", "up-to-date"},
	ClaudeNative:       {"already up to date", "already on the latest version"},
	OpenCodeNative:     {"already up to date", "already on the latest version"},
	CopilotNative:      {"already up to date", "already on the latest version"},
	CursorNative:       {"already up to date", "already on the latest version"},
	CursorAgent:        {"already up to date", "already on the latest version"},
	AntigravityUpdater: {"already up to date", "already on the latest version", "no update available"},
	Cargo:              {"is already installed", "use --force to override"},
	Pip:                {"requirement already satisfied"},
}

// failedExitNoChangePhrases lists what may turn a non-zero exit into "already
// up to date": only an explicit "nothing to do" statement. npm, pnpm, yarn and
// pip have none; pip, for one, prints "requirement already satisfied" for
// dependencies of an install that goes on to fail.
var failedExitNoChangePhrases = map[Manager][]string{
	Brew:               {"already installed", "already up-to-date"},
	Cargo:              {"is already installed"},
	ClaudeNative:       {"already up to date", "already on the latest version"},
	OpenCodeNative:     {"already up to date", "already on the latest version"},
	CopilotNative:      {"already up to date", "already on the latest version"},
	CursorAgent:        {"already up to date", "already on the latest version"},
	AntigravityUpdater: {"already up to date", "already on the latest version", "no update available"},
}

// failureReport matches output that says something went wrong.
var failureReport = regexp.MustCompile(`(?im)^[^a-z0-9\n]*(error\b|fatal\b|npm err)|\berror:|\b(failed|failure|unable|cannot|can't|could not|couldn't)\b|[✗✖]`)

// legacyBrewNoChange is how Homebrew before 2.2.0 said nothing was outdated,
// exiting 1; later releases warn and exit 0.
var legacyBrewNoChange = regexp.MustCompile(`(?m)^Error: (\S+ \S+ already installed)\s*$`)

// noChangeDespiteError reports whether the output of a command that exited
// non-zero still only says there was nothing to do.
func (m Manager) noChangeDespiteError(output string) bool {
	if m == Brew {
		output = legacyBrewNoChange.ReplaceAllString(output, "$1")
	}
	if failureReport.MatchString(output) {
		return false
	}
	return containsAnyFold(output, failedExitNoChangePhrases[m])
}

// DetectManager resolves the manager that owns t's installed copy.
func DetectManager(ctx context.Context, t Tool) Manager {
	m, _ := detectManagerWithReason(ctx, t)
	return m
}

// detectManagerWithReason pairs DetectManager's resolution with the reason it
// was picked. Having exactly one pipeline keeps `--explain` output and the
// install run from ever disagreeing about why a manager was chosen.
func detectManagerWithReason(ctx context.Context, t Tool) (Manager, string) {
	if m, ok := managerFromPackagePrefix(t.Package); ok {
		return m, "package prefix"
	}

	if isClaudeNativeTool(t) {
		return ClaudeNative, "active native binary"
	}

	if isAntigravityTool(t) {
		if hasInstalledBinary(t) {
			return AntigravityUpdater, "active binary updater"
		}
		return AntigravityInstaller, "tool-specific installer"
	}

	if isOpenCodeTool(t) && hasInstalledBinary(t) {
		return OpenCodeNative, "active binary updater"
	}

	if isCopilotTool(t) && hasInstalledBinary(t) {
		return CopilotNative, "active binary updater"
	}

	if isCursorTool(t) {
		if hasCursorUpdater(ctx) {
			return CursorNative, "active binary updater"
		}
		return CursorAgent, "tool-specific installer"
	}

	if m, ok := detectManagerFromBinaryPath(ctx, t); ok {
		return m, "active binary path"
	}

	if matchesInstalledPackage(ctx, Brew, t) {
		return Brew, "installed package lookup"
	}
	if matchesInstalledPackage(ctx, Pnpm, t) {
		return Pnpm, "installed package lookup"
	}
	if matchesInstalledPackage(ctx, Yarn, t) {
		return Yarn, "installed package lookup"
	}
	if matchesInstalledPackage(ctx, Npm, t) {
		return Npm, "installed package lookup"
	}

	return Unknown, ""
}

func ResolveManagerForInstall(ctx context.Context, t Tool) Manager {
	if detected := DetectManager(ctx, t); detected != Unknown {
		return detected
	}
	return installDefaultManager(t)
}

// installDefaultManager resolves the fall-back manager for a tool no
// detection step claimed. When the default would be npm but npm itself is
// missing, tools with an official standalone install script use that instead
// on platforms where the shell installer can run; npm-only tools and Windows
// keep the npm manager so the run reports actionable guidance.
func installDefaultManager(t Tool) Manager {
	m, ok := defaultManagerForTool(t)
	if !ok {
		return Unknown
	}
	if m == Npm && m.missingBinary() != "" {
		if installer, ok := npmFreeInstallerFor(t); ok {
			return installer
		}
	}
	return m
}

// missingBinary returns the name of the manager's backing executable when it
// cannot be found (bootstrap-augmented PATH, same lookup the install command
// uses), or "" when the manager can run or has no backing binary to probe.
func (m Manager) missingBinary() string {
	probe, ok := managerProbeBinary[m]
	if !ok {
		return ""
	}
	if _, err := binaryLookup(probe); err != nil {
		return probe
	}
	return ""
}

func npmFreeInstallerFor(t Tool) (Manager, bool) {
	if installerGOOS == "windows" {
		return Unknown, false
	}
	m, ok := npmFreeInstallerManagers[NormalizeToolName(t.BinaryName)]
	return m, ok
}

func (m Manager) InstallCommand(t Tool) *exec.Cmd {
	return m.InstallCommandCtx(context.Background(), t)
}

func (m Manager) InstallCommandCtx(ctx context.Context, t Tool) *exec.Cmd {
	if pipeline, ok := m.remoteScript(); ok {
		return commandContextWithEnv(ctx, "bash", "-o", "pipefail", "-c", pipeline)
	}
	switch m {
	case ClaudeNative:
		return commandContextWithEnv(ctx, firstAvailableBinary(t), "update")
	case OpenCodeNative:
		return commandContextWithEnv(ctx, firstAvailableBinary(t), "upgrade")
	case CopilotNative:
		return commandContextWithEnv(ctx, firstAvailableBinary(t), "update")
	case AntigravityUpdater:
		return commandContextWithEnv(ctx, firstAvailableBinary(t), "update")
	case CursorNative:
		return commandContextWithEnv(ctx, cursorBinary, "update")
	case Brew:
		return commandContextWithEnv(ctx, "brew", "upgrade", t.BrewTarget())
	case Pnpm:
		return commandContextWithEnv(ctx, "pnpm", "add", "-g", t.Package)
	case Yarn:
		return commandContextWithEnv(ctx, "yarn", "global", "add", t.Package)
	case Cargo:
		return commandContextWithEnv(ctx, "cargo", "install", packageWithoutManagerPrefix(t.Package), "--locked")
	case GoInstall:
		return commandContextWithEnv(ctx, "go", "install", packageWithoutManagerPrefix(t.Package)+"@latest")
	case Pip:
		return commandContextWithEnv(ctx, "python3", "-m", "pip", "install", "--upgrade", packageWithoutManagerPrefix(t.Package))
	default:
		return commandContextWithEnv(ctx, "npm", "install", "-g", t.Package)
	}
}

func (m Manager) GetInstalledVersion(ctx context.Context, t Tool) string {
	switch m {
	case ClaudeNative, OpenCodeNative, CopilotNative, CursorNative, CursorAgent, AntigravityUpdater, AntigravityInstaller,
		ClaudeInstaller, CodexInstaller, CopilotInstaller, KimiInstaller, QwenInstaller, OpenCodeInstaller:
		return versionFromBinary(ctx, t)
	case Brew:
		out, _ := probeOutput(commandContextWithEnv(ctx, "brew", "list", "--versions", t.BrewTarget()))
		parts := strings.Fields(strings.TrimSpace(string(out)))
		if len(parts) >= 2 {
			return parts[1]
		}
		out, _ = probeOutput(commandContextWithEnv(ctx, "brew", "list", "--versions", "--cask", t.BrewTarget()))
		parts = strings.Fields(strings.TrimSpace(string(out)))
		if len(parts) >= 2 {
			return parts[1]
		}
		return versionFromBinary(ctx, t)
	case Pnpm:
		out, _ := probeOutput(commandContextWithEnv(ctx, "pnpm", "list", "-g", t.Package, "--depth=0"))
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, t.Package) {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					return parts[len(parts)-1]
				}
			}
		}
		return ""
	case Yarn:
		out, _ := probeOutput(commandContextWithEnv(ctx, "yarn", "global", "list", "--pattern", t.Package))
		return parseVersionFromAtSuffix(string(out), t.Package)
	case Cargo:
		out, _ := probeOutput(commandContextWithEnv(ctx, "cargo", "install", "--list"))
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), packageWithoutManagerPrefix(t.Package)+" ") {
				fields := strings.Fields(strings.TrimSuffix(strings.TrimSpace(line), ":"))
				if len(fields) >= 2 {
					return strings.TrimPrefix(fields[1], "v")
				}
			}
		}
		return ""
	case GoInstall:
		out, _ := probeOutput(commandContextWithEnv(ctx, t.BinaryName, "--version"))
		return strings.TrimSpace(string(out))
	case Pip:
		out, _ := probeOutput(commandContextWithEnv(ctx, "python3", "-m", "pip", "show", packageWithoutManagerPrefix(t.Package)))
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(strings.ToLower(line), "version:") {
				return strings.TrimSpace(strings.TrimPrefix(line, "Version:"))
			}
		}
		return ""
	default:
		out, _ := probeOutput(commandContextWithEnv(ctx, "npm", "list", "-g", t.Package, "--depth=0"))
		return parseVersionFromAtSuffix(string(out), t.Package)
	}
}

// defaultCommandOutput runs a probe with the caller's context so a hung
// manager command is killed by the overall install ceiling.
func defaultCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return boundedCombinedOutput(commandContextWithEnv(ctx, name, args...))
}

func parseVersionFromAtSuffix(output, pkg string) string {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, pkg+"@") {
			if idx := strings.LastIndex(line, "@"); idx >= 0 {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	return ""
}

// IsNoChangeOutput is for a command that exited zero; see noChangeDespiteError
// for the non-zero case.
func (m Manager) IsNoChangeOutput(output string) bool {
	return containsAnyFold(output, noChangePatterns[m])
}

func containsAnyFold(output string, patterns []string) bool {
	out := strings.ToLower(output)
	for _, p := range patterns {
		if strings.Contains(out, p) {
			return true
		}
	}
	return false
}

func managerFromPackagePrefix(pkg string) (Manager, bool) {
	pkg = strings.TrimSpace(strings.ToLower(pkg))
	switch {
	case strings.HasPrefix(pkg, "cargo:"):
		return Cargo, true
	case strings.HasPrefix(pkg, "go:"):
		return GoInstall, true
	case strings.HasPrefix(pkg, "pip:"):
		return Pip, true
	default:
		return Unknown, false
	}
}

func packageWithoutManagerPrefix(pkg string) string {
	parts := strings.SplitN(pkg, ":", 2)
	if len(parts) == 2 {
		return strings.TrimSpace(parts[1])
	}
	return pkg
}

func isCursorTool(t Tool) bool {
	return t.MatchesName("cursor-agent") || t.MatchesName("cursor") || t.MatchesName("agent")
}

// cursorBinary is the only name oct runs for Cursor's own updater: the
// aliases `cursor` and `agent` may belong to other programs.
const cursorBinary = "cursor-agent"

// cursorProbeTimeout bounds the help probe for Cursor's update subcommand.
const cursorProbeTimeout = 5 * time.Second

// hasCursorUpdater reports whether the installed Cursor CLI has its own update
// subcommand. Only the canonical binary is asked, never an alias, and only a
// usage line naming the subcommand counts: the CLI also takes free-form prompt
// words, so a successful exit alone proves nothing.
func hasCursorUpdater(ctx context.Context) bool {
	if path, err := binaryLookup(cursorBinary); err != nil || strings.TrimSpace(path) == "" {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, cursorProbeTimeout)
	defer cancel()
	out, err := memoizedCommandOutput(probeCtx, cursorBinary, "update", "--help")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == "Usage:" && slices.Contains(fields, "update") {
			return true
		}
	}
	return false
}

func isClaudeTool(t Tool) bool {
	return t.MatchesName("claude") || t.MatchesName("claude-code")
}

func isClaudeNativeTool(t Tool) bool {
	if !isClaudeTool(t) {
		return false
	}
	for _, binary := range preferredBinaries(t) {
		path, err := binaryLookup(binary)
		if err != nil || strings.TrimSpace(path) == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		if isClaudeNativePath(resolved) {
			return true
		}
	}
	return false
}

func isClaudeNativePath(path string) bool {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" {
		return false
	}
	nativeVersionDir := string(os.PathSeparator) + filepath.Join(".local", "share", "claude", "versions") + string(os.PathSeparator)
	return strings.Contains(path, nativeVersionDir)
}

func isAntigravityTool(t Tool) bool {
	return t.MatchesName("agy") || t.MatchesName("antigravity") || t.MatchesName("gemini") || t.MatchesName("gemini-cli")
}

func isOpenCodeTool(t Tool) bool {
	return t.MatchesName("opencode") || t.MatchesName("opencode-ai")
}

func isCopilotTool(t Tool) bool {
	return t.MatchesName("copilot")
}

func hasInstalledBinary(t Tool) bool {
	for _, binary := range preferredBinaries(t) {
		path, err := binaryLookup(binary)
		if err == nil && strings.TrimSpace(path) != "" {
			return true
		}
	}
	return false
}

func firstAvailableBinary(t Tool) string {
	for _, binary := range preferredBinaries(t) {
		path, err := binaryLookup(binary)
		if err == nil && strings.TrimSpace(path) != "" {
			return binary
		}
	}
	return t.BinaryName
}

func preferredBinaries(t Tool) []string {
	seen := map[string]bool{}
	candidates := make([]string, 0, 1+len(t.BinaryAliases))
	for _, candidate := range append([]string{t.BinaryName}, t.BinaryAliases...) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		candidates = append(candidates, candidate)
	}
	return candidates
}
