package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/schedule"
)

// fakeConfigScheduler records scheduler calls so the config API's
// agent-update schedule surface can be tested without touching launchd.
type fakeConfigScheduler struct {
	current     schedule.CurrentSchedule
	refresh     schedule.CurrentSchedule // session-refresh job
	describeErr error
	enabled     []schedule.CurrentSchedule
	disabled    int
}

func (f *fakeConfigScheduler) Enable(task schedule.Task, interval string, hour int) error {
	if task == schedule.SessionRefreshTask {
		f.refresh = schedule.CurrentSchedule{Enabled: true, Interval: interval, Hour: hour}
		return nil
	}
	f.enabled = append(f.enabled, schedule.CurrentSchedule{Enabled: true, Interval: interval, Hour: hour})
	f.current = schedule.CurrentSchedule{Enabled: true, Interval: interval, Hour: hour}
	return nil
}

func (f *fakeConfigScheduler) Disable(task schedule.Task) error {
	if task == schedule.SessionRefreshTask {
		f.refresh = schedule.CurrentSchedule{}
		return nil
	}
	f.disabled++
	f.current = schedule.CurrentSchedule{}
	return nil
}

func (f *fakeConfigScheduler) Status(schedule.Task) (string, error) {
	if f.current.Enabled {
		return "enabled", nil
	}
	return "disabled", nil
}

func (f *fakeConfigScheduler) Describe(task schedule.Task) (schedule.CurrentSchedule, error) {
	if task == schedule.SessionRefreshTask && f.refresh.Enabled {
		return f.refresh, f.describeErr
	}
	return f.current, f.describeErr
}

func withFakeConfigScheduler(t *testing.T, fake *fakeConfigScheduler) {
	t.Helper()
	orig := configScheduleScheduler
	configScheduleScheduler = func() (schedule.Scheduler, error) { return fake, nil }
	t.Cleanup(func() { configScheduleScheduler = orig })
}

// boolPtr/intPtr come from config_api_test.go.

func TestApplyAgentUpdateScheduleUpdate(t *testing.T) {
	tests := []struct {
		name        string
		current     schedule.CurrentSchedule
		describeErr error
		payload     *configScheduleUpdatePayload
		wantEnable  *schedule.CurrentSchedule
		wantDisable int
		wantErr     bool
	}{
		{
			name:    "nil payload never touches the scheduler",
			current: schedule.CurrentSchedule{Enabled: true, Interval: "daily", Hour: 8},
			payload: nil,
		},
		{
			name:    "matching enabled schedule is skipped",
			current: schedule.CurrentSchedule{Enabled: true, Interval: "daily", Hour: 8},
			payload: &configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "daily", Hour: intPtr(8)},
		},
		{
			name:    "matching hourly schedule ignores the hour",
			current: schedule.CurrentSchedule{Enabled: true, Interval: "1h", Hour: 0},
			payload: &configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "1h", Hour: intPtr(5)},
		},
		{
			name:       "changed interval enables with the new value",
			current:    schedule.CurrentSchedule{Enabled: true, Interval: "daily", Hour: 8},
			payload:    &configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "weekly", Hour: intPtr(8)},
			wantEnable: &schedule.CurrentSchedule{Enabled: true, Interval: "weekly", Hour: 8},
		},
		{
			name:       "off to daily enables with the payload hour",
			current:    schedule.CurrentSchedule{},
			payload:    &configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "daily", Hour: intPtr(7)},
			wantEnable: &schedule.CurrentSchedule{Enabled: true, Interval: "daily", Hour: 7},
		},
		{
			name:        "disable runs only when currently enabled",
			current:     schedule.CurrentSchedule{Enabled: true, Interval: "daily", Hour: 8},
			payload:     &configScheduleUpdatePayload{Enabled: boolPtr(false)},
			wantDisable: 1,
		},
		{
			name:    "disable on an already disabled schedule is skipped",
			current: schedule.CurrentSchedule{},
			payload: &configScheduleUpdatePayload{Enabled: boolPtr(false)},
		},
		{
			name:    "enabled with unknown interval round-trips when unchanged",
			current: schedule.CurrentSchedule{Enabled: true},
			payload: &configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "", Hour: intPtr(9)},
		},
		{
			name:    "enabled with unknown interval from a disabled state is rejected",
			current: schedule.CurrentSchedule{},
			payload: &configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "", Hour: intPtr(9)},
			wantErr: true,
		},
		{
			name:    "hour outside 0-23 is rejected",
			current: schedule.CurrentSchedule{},
			payload: &configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "daily", Hour: intPtr(24)},
			wantErr: true,
		},
		{
			name:        "describe failure surfaces instead of rewriting",
			current:     schedule.CurrentSchedule{},
			describeErr: errors.New("launchd unreachable"),
			payload:     &configScheduleUpdatePayload{Enabled: boolPtr(false)},
			wantErr:     true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeConfigScheduler{current: tc.current, describeErr: tc.describeErr}
			withFakeConfigScheduler(t, fake)

			err := applyAgentUpdateScheduleUpdate(tc.payload)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("applyAgentUpdateScheduleUpdate: %v", err)
			}
			if got := len(fake.enabled); (tc.wantEnable != nil) != (got == 1) {
				t.Fatalf("enable calls = %d, want 1=%v", got, tc.wantEnable != nil)
			}
			if tc.wantEnable != nil && fake.enabled[0] != *tc.wantEnable {
				t.Fatalf("enabled with %+v, want %+v", fake.enabled[0], *tc.wantEnable)
			}
			if fake.disabled != tc.wantDisable {
				t.Fatalf("disable calls = %d, want %d", fake.disabled, tc.wantDisable)
			}
		})
	}
}

func TestConfigUpdateRestoresScheduleWhenConfigWriteFails(t *testing.T) {
	for _, tc := range []struct {
		name     string
		previous schedule.CurrentSchedule
		desired  configScheduleUpdatePayload
	}{
		{"enable", schedule.CurrentSchedule{}, configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "daily", Hour: intPtr(8)}},
		{"disable", schedule.CurrentSchedule{Enabled: true, Interval: "daily", Hour: 8}, configScheduleUpdatePayload{Enabled: boolPtr(false)}},
		{"rewrite", schedule.CurrentSchedule{Enabled: true, Interval: "weekly", Hour: 7}, configScheduleUpdatePayload{Enabled: boolPtr(true), Interval: "daily", Hour: intPtr(8)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			blocker := filepath.Join(t.TempDir(), "not-a-directory")
			if err := os.WriteFile(blocker, []byte("block"), 0o600); err != nil {
				t.Fatal(err)
			}
			viper.SetConfigFile(filepath.Join(blocker, "config.yaml"))
			fake := &fakeConfigScheduler{current: tc.previous}
			withFakeConfigScheduler(t, fake)

			err := applyConfigUpdateAndSave(configUpdatePayload{AgentUpdateSchedule: &tc.desired})
			if err == nil || !strings.Contains(err.Error(), "failed to write config") {
				t.Fatalf("save error = %v, want failed config persistence", err)
			}
			if fake.current != tc.previous {
				t.Fatalf("schedule after rejected save = %+v, want restored %+v", fake.current, tc.previous)
			}
			if len(fake.enabled)+fake.disabled != 2 {
				t.Fatalf("scheduler calls = %d, want change and rollback", len(fake.enabled)+fake.disabled)
			}
		})
	}
}

func TestConfigUpdateRejectsIrreversibleUnknownSchedule(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	fake := &fakeConfigScheduler{current: schedule.CurrentSchedule{Enabled: true}}
	withFakeConfigScheduler(t, fake)
	err := applyConfigUpdateAndSave(configUpdatePayload{
		AgentUpdateSchedule: &configScheduleUpdatePayload{Enabled: boolPtr(false)},
	})
	if err == nil || !strings.Contains(err.Error(), "unknown interval") {
		t.Fatalf("update error = %v, want unknown schedule rejection", err)
	}
	if fake.disabled != 0 || !fake.current.Enabled {
		t.Fatalf("unknown schedule changed despite rejection: %+v", fake)
	}
}

func TestConfigListJSONDoesNotInventDisabledScheduleOnInspectionFailure(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.SetConfigFile(filepath.Join(t.TempDir(), "config.yaml"))
	fake := &fakeConfigScheduler{
		current:     schedule.CurrentSchedule{Enabled: true, Interval: "daily", Hour: 8},
		describeErr: errors.New("crontab read failed"),
	}
	withFakeConfigScheduler(t, fake)
	oldJSON := configListJSON
	configListJSON = true
	t.Cleanup(func() { configListJSON = oldJSON })
	var output bytes.Buffer
	configListCmd.SetOut(&output)
	t.Cleanup(func() { configListCmd.SetOut(nil) })

	err := configListCmd.RunE(configListCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "crontab read failed") {
		t.Fatalf("config list error = %v, want scheduler inspection failure", err)
	}
	if output.Len() != 0 {
		t.Fatalf("failed inspection emitted unsafe JSON snapshot: %s", output.String())
	}

	fake.describeErr = nil
	if err := configListCmd.RunE(configListCmd, nil); err != nil {
		t.Fatal(err)
	}
	var recovered configSnapshot
	if err := json.Unmarshal(output.Bytes(), &recovered); err != nil {
		t.Fatal(err)
	}
	if !recovered.AgentUpdateSchedule.Enabled || recovered.AgentUpdateSchedule.Interval != "daily" {
		t.Fatalf("recovered snapshot lost running schedule: %+v", recovered.AgentUpdateSchedule)
	}
}

func TestDisplayVersion(t *testing.T) {
	tests := []struct{ raw, want string }{
		{"2.1.288 (Claude Code)", "2.1.288"},
		{"0.160.0", "0.160.0"},
		{"opencode v2.0.20", "2.0.20"},
		{"GitHub Copilot CLI 1.0.86.", "1.0.86"},
		{"2026.09.18-9a7762b", "2026.09.18-9a7762b"},
		{"1.2.16", "1.2.16"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := displayVersion(tc.raw); got != tc.want {
			t.Fatalf("displayVersion(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

// failingRefreshScheduler refuses to change the session-refresh job.
type failingRefreshScheduler struct{ fakeConfigScheduler }

func (f *failingRefreshScheduler) Enable(task schedule.Task, interval string, hour int) error {
	if task == schedule.SessionRefreshTask {
		return errors.New("job refused")
	}
	return f.fakeConfigScheduler.Enable(task, interval, hour)
}

func (f *failingRefreshScheduler) Disable(task schedule.Task) error {
	if task == schedule.SessionRefreshTask {
		return errors.New("job refused")
	}
	return f.fakeConfigScheduler.Disable(task)
}

// A platform that does not report the timing (Windows, hand-edited jobs) gives
// nothing to restore, so a failed save must leave the job alone.
func TestFailedSaveLeavesSessionRefreshJobAlone(t *testing.T) {
	job := schedule.CurrentSchedule{Enabled: true}
	writable := func(t *testing.T) string { return filepath.Join(t.TempDir(), "config.yaml") }
	blocked := func(t *testing.T) string {
		blocker := filepath.Join(t.TempDir(), "not-a-directory")
		if err := os.WriteFile(blocker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(blocker, "config.yaml")
	}
	for _, tc := range []struct {
		name string
		path func(*testing.T) string
		save func(schedule.Scheduler) error
	}{
		{"settings, invalid field", writable, func(schedule.Scheduler) error {
			return applyConfigUpdateAndSave(configUpdatePayload{SessionRefreshEnabled: boolPtr(false), MenubarTitleMode: "bad"})
		}},
		{"settings, unwritable config", blocked, func(schedule.Scheduler) error {
			return applyConfigUpdateAndSave(configUpdatePayload{SessionRefreshEnabled: boolPtr(false)})
		}},
		{"schedule disable, unwritable config", blocked, func(s schedule.Scheduler) error {
			return saveSessionRefresh(s, false, "daily", 9)
		}},
		{"schedule enable, unwritable config", blocked, func(s schedule.Scheduler) error {
			return saveSessionRefresh(s, true, "6h", 9)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.SetConfigFile(tc.path(t))
			fake := &fakeConfigScheduler{refresh: job}
			withFakeConfigScheduler(t, fake)
			if err := tc.save(fake); err == nil {
				t.Fatal("the save must fail")
			}
			if fake.refresh != job {
				t.Fatalf("job = %+v, want it untouched", fake.refresh)
			}
		})
	}
}

func TestFailedJobChangeRestoresConfigFile(t *testing.T) {
	const saved = "menubar_title_mode: oct # mine\n"
	previous := schedule.CurrentSchedule{Enabled: true, Interval: "weekly", Hour: 7}
	settings := func(schedule.Scheduler) error {
		return applyConfigUpdateAndSave(configUpdatePayload{
			MenubarTitleMode:      "compact",
			SessionRefreshEnabled: boolPtr(true), SessionRefreshInterval: "6h",
			AgentUpdateSchedule: &configScheduleUpdatePayload{Enabled: boolPtr(false)},
		})
	}
	command := func(s schedule.Scheduler) error { return saveSessionRefresh(s, true, "6h", 9) }
	for _, tc := range []struct {
		name   string
		exists bool
		save   func(schedule.Scheduler) error
	}{
		{"settings", true, settings}, {"settings, no file yet", false, settings},
		{"schedule command", true, command}, {"schedule command, no file yet", false, command},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.yaml")
			if tc.exists {
				if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			viper.SetConfigFile(path)
			fake := &failingRefreshScheduler{fakeConfigScheduler{current: previous}}
			orig := configScheduleScheduler
			configScheduleScheduler = func() (schedule.Scheduler, error) { return fake, nil }
			t.Cleanup(func() { configScheduleScheduler = orig })

			if err := tc.save(fake); err == nil || !strings.Contains(err.Error(), "job refused") {
				t.Fatalf("err = %v, want the job failure", err)
			}
			data, err := os.ReadFile(path)
			if tc.exists && string(data) != saved || !tc.exists && !os.IsNotExist(err) {
				t.Fatalf("config after the failure = %q, %v", data, err)
			}
			if fake.current != previous {
				t.Fatalf("agent-update schedule = %+v, want %+v", fake.current, previous)
			}
		})
	}
}

func TestConfigListTextReportsRegisteredSessionRefresh(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("session_refresh_enabled", true)
	viper.Set("session_refresh_interval", "daily")
	fake := &fakeConfigScheduler{}
	withFakeConfigScheduler(t, fake)
	var output bytes.Buffer
	configListCmd.SetOut(&output)
	t.Cleanup(func() { configListCmd.SetOut(nil) })
	list := func(want string) {
		t.Helper()
		output.Reset()
		if err := configListCmd.RunE(configListCmd, nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output.String(), want) {
			t.Fatalf("output = %s\nwant %q", output.String(), want)
		}
	}
	list("Session refresh enabled: false\n")
	fake.refresh = schedule.CurrentSchedule{Enabled: true, Interval: "6h"}
	list("Session refresh enabled: true\nSession refresh interval: 6h\n")
	fake.describeErr = errors.New("crontab read failed")
	list("Session refresh: unknown (")
}
