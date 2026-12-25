package schedule

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/suho-han/one-click-ai-tools/internal/fsutil"
	"github.com/suho-han/one-click-ai-tools/internal/syscmd"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
)

type launchAgentTemplateData struct {
	Label                string
	BinaryPath           string
	Command              string
	Args                 []string
	Interval             string
	Hour                 int
	StartIntervalSeconds int
	LogPath              string
}

type MacOS struct {
	LabelPrefix string
}

const plistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>{{xml .Label}}</string>
    <key>ProgramArguments</key>
    <array>
        <string>{{xml .BinaryPath}}</string>
        <string>{{xml .Command}}</string>{{range .Args}}
        <string>{{xml .}}</string>{{end}}
    </array>
    {{if gt .StartIntervalSeconds 0}}
    <key>StartInterval</key>
    <integer>{{.StartIntervalSeconds}}</integer>
    {{else}}
    <key>StartCalendarInterval</key>
    {{if eq .Interval "weekly"}}
    <dict>
        <key>Hour</key><integer>{{.Hour}}</integer>
        <key>Minute</key><integer>0</integer>
        <key>Weekday</key><integer>1</integer>
    </dict>
    {{else}}
    <dict>
        <key>Hour</key><integer>{{.Hour}}</integer>
        <key>Minute</key><integer>0</integer>
    </dict>
    {{end}}
    {{end}}
    <key>StandardOutPath</key>
    <string>{{xml .LogPath}}</string>
    <key>StandardErrorPath</key>
    <string>{{xml .LogPath}}</string>
</dict>
</plist>`

// xmlEscape escapes text destined for XML string elements so paths containing
// & < > ' " cannot break the plist.
func xmlEscape(s string) string {
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		return ""
	}
	return b.String()
}

func renderLaunchAgentPlist(w io.Writer, data launchAgentTemplateData) error {
	tmpl, err := template.New("plist").Funcs(template.FuncMap{
		"xml": xmlEscape,
	}).Parse(plistTemplate)
	if err != nil {
		return err
	}
	return tmpl.Execute(w, data)
}

func (m *MacOS) Enable(task Task, interval string, hour int) error {
	interval, err := validateScheduleTiming(interval, hour)
	if err != nil {
		return err
	}
	cfg, err := taskDetails(task)
	if err != nil {
		return err
	}

	home, err := homeDirPath()
	if err != nil {
		return err
	}
	binPath := resolveBinaryPath()

	logPath := filepath.Join(home, ".oct", "logs", cfg.LogFile)
	data := launchAgentTemplateData{
		Label:                launchAgentLabel(m.LabelPrefix, task),
		BinaryPath:           binPath,
		Command:              cfg.Command,
		Args:                 cfg.Args,
		Interval:             interval,
		Hour:                 hour,
		StartIntervalSeconds: startIntervalSeconds(interval),
		LogPath:              logPath,
	}

	plistPath := launchAgentPath(home, m.LabelPrefix, task)
	if err := os.MkdirAll(filepath.Join(home, ".oct", "logs"), 0o755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return fmt.Errorf("create LaunchAgents dir: %w", err)
	}

	var buf bytes.Buffer
	if err := renderLaunchAgentPlist(&buf, data); err != nil {
		return err
	}
	previous, readErr := os.ReadFile(plistPath)
	if readErr != nil && !os.IsNotExist(readErr) {
		return fmt.Errorf("read launch agent: %w", readErr)
	}
	// Atomic write: launchctl must never load a half-written plist.
	if err := fsutil.WriteFileAtomic(plistPath, buf.Bytes(), 0o644); err != nil {
		return err
	}

	_ = syscmd.Run("launchctl", "unload", plistPath)
	if output, err := syscmd.CombinedOutput("launchctl", "load", plistPath); err != nil {
		loadErr := fmt.Errorf("launchctl load failed: %v, output: %s", err, string(output))
		return errors.Join(loadErr, restoreLaunchAgent(plistPath, previous))
	}

	return nil
}

// restoreLaunchAgent puts back the agent a failed Enable replaced. With none
// before, the new plist goes away, or it would read as an enabled schedule.
func restoreLaunchAgent(plistPath string, previous []byte) error {
	if previous == nil {
		return os.Remove(plistPath)
	}
	if err := fsutil.WriteFileAtomic(plistPath, previous, 0o644); err != nil {
		return fmt.Errorf("restore previous launch agent: %w", err)
	}
	if output, err := syscmd.CombinedOutput("launchctl", "load", plistPath); err != nil {
		return fmt.Errorf("reload previous launch agent: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (m *MacOS) Disable(task Task) error {
	home, err := homeDirPath()
	if err != nil {
		return err
	}
	plistPath := launchAgentPath(home, m.LabelPrefix, task)
	status, err := m.Status(task)
	if err != nil {
		return err
	}
	if status == "enabled" {
		args := launchctlUnloadArgs(plistPath, launchAgentLabel(m.LabelPrefix, task))
		if out, err := syscmd.CombinedOutput("launchctl", args...); err != nil {
			return fmt.Errorf("launchctl %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		if err := verifyDisabled(m, task); err != nil {
			return err
		}
	}
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// launchctlUnloadArgs unloads by plist, or by label once the plist is gone and
// unload has nothing to read.
func launchctlUnloadArgs(plistPath, label string) []string {
	if _, err := os.Stat(plistPath); os.IsNotExist(err) {
		return []string{"remove", label}
	}
	return []string{"unload", plistPath}
}

// launchctlNotFoundExit is the exit status launchctl returns when the given
// label is not loaded in the queried domain.
const launchctlNotFoundExit = 113

// realLaunchctlList reports whether the label is loaded. "Not loaded" is a
// normal outcome (false, nil); any other launchctl failure is surfaced as an
// error so it cannot masquerade as a disabled task.
func realLaunchctlList(label string) (bool, error) {
	cmd, ctx, cancel := syscmd.Command("launchctl", "list", label)
	defer cancel()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := syscmd.WrapError(ctx, "launchctl list", cmd.Run())
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == launchctlNotFoundExit {
		return false, nil
	}
	if strings.Contains(stderr.String(), "Could not find service") {
		return false, nil
	}
	return false, fmt.Errorf("launchctl list %s failed: %v, output: %s", label, err, strings.TrimSpace(stderr.String()))
}

func (m *MacOS) Status(task Task) (string, error) {
	loaded, err := launchctlList(launchAgentLabel(m.LabelPrefix, task))
	if err != nil {
		return "", err
	}
	if loaded {
		return "enabled", nil
	}
	return "disabled", nil
}

// launchAgentProblem reports why an installed agent cannot be working: its
// program is gone, or its last run failed. Best effort: anything that cannot be
// determined is not reported.
func launchAgentProblem(label string, plist []byte) string {
	// A bare name (see resolveBinaryPath) is looked up by launchd, not here.
	if program := plistProgram(plist); filepath.IsAbs(program) {
		if _, err := os.Stat(program); os.IsNotExist(err) {
			return "program not found: " + program
		}
	}
	status, ok := launchctlLastExitStatus(label)
	if !ok || status == 0 {
		return ""
	}
	// launchd reports the raw wait status: signal in the low bits, exit code above.
	if signal := status & 0x7f; signal != 0 {
		return fmt.Sprintf("last run was terminated by signal %d", signal)
	}
	return fmt.Sprintf("last run exited with status %d", status>>8)
}

// plistProgram returns the executable launchd would start: Program if present,
// otherwise the first of ProgramArguments.
func plistProgram(data []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	key, firstArg := "", ""
	for {
		tok, err := dec.Token()
		if err != nil {
			return firstArg
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "key":
			key = readElementCharData(dec)
		case "string":
			value := readElementCharData(dec)
			switch key {
			case "Program":
				return value
			case "ProgramArguments":
				firstArg = value
			}
			key = ""
		}
	}
}

// realLaunchctlLastExitStatus reads LastExitStatus from `launchctl list
// <label>`; ok is false when the job is not loaded or the field is absent.
func realLaunchctlLastExitStatus(label string) (int, bool) {
	out, err := syscmd.Output("launchctl", "list", label)
	if err != nil {
		return 0, false
	}
	return parseLastExitStatus(string(out))
}

func parseLastExitStatus(output string) (int, bool) {
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != `"LastExitStatus"` {
			continue
		}
		status, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(value), ";"))
		return status, err == nil
	}
	return 0, false
}

func startIntervalSeconds(interval string) int {
	switch interval {
	case TwelveHourInterval:
		return 12 * 60 * 60
	case SixHourInterval:
		return 6 * 60 * 60
	case OneHourInterval:
		return 60 * 60
	default:
		return 0
	}
}

func launchAgentLabel(prefix string, task Task) string {
	cfg, err := taskDetails(task)
	if err != nil {
		return prefix + ".unknown"
	}
	return prefix + "." + cfg.LabelSuffix
}

func launchAgentPath(home, prefix string, task Task) string {
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel(prefix, task)+".plist")
}
