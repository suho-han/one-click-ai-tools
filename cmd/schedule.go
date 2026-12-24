package cmd

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/schedule"
)

// scheduleStatusScheduler is the scheduler source for the read-only status
// output, replaceable in tests.
var scheduleStatusScheduler = schedule.GetScheduler

var scheduleCmd = &cobra.Command{
	Use:     "schedule",
	GroupID: "manage",
	Short:   "🗓️ Manage scheduled maintenance tasks",
	Long: `Show, enable, or disable scheduled maintenance tasks (agent-update,
session-refresh) via the platform scheduler (launchd/cron/SchTasks).`,
	Example: `  oct schedule --task agent-update                         show status
  oct schedule enable --task agent-update --interval daily --hour 9
  oct schedule enable --task session-refresh --interval 6h
  oct schedule disable --task agent-update
  oct schedule config --interval 12h --hour 8              saved session-refresh config`,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := scheduleStatusScheduler()
		if err != nil {
			return fmt.Errorf("scheduler unavailable: %w", err)
		}
		task, err := selectedScheduleTask(cmd)
		if err != nil {
			return fmt.Errorf("invalid task: %w", err)
		}
		status, err := s.Status(task)
		if err != nil {
			return fmt.Errorf("failed to read schedule status: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Schedule status (%s): %s\n", task, status)
		printScheduleProblem(cmd.OutOrStdout(), s, task, status)
		return nil
	},
}

var enableCmd = &cobra.Command{
	Use:   "enable",
	Short: "Enable a scheduled maintenance task",
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := schedule.GetScheduler()
		if err != nil {
			return fmt.Errorf("scheduler unavailable: %w", err)
		}

		rawInterval, _ := cmd.Flags().GetString("interval")
		interval, err := schedule.ParseInterval(rawInterval)
		if err != nil {
			return fmt.Errorf("invalid interval: %w", err)
		}
		hourStr, _ := cmd.Flags().GetString("hour")
		hour, err := schedule.ParseHour(hourStr)
		if err != nil {
			return fmt.Errorf("invalid hour: %w", err)
		}
		task, err := selectedScheduleTask(cmd)
		if err != nil {
			return fmt.Errorf("invalid task: %w", err)
		}

		if err := s.Enable(task, interval, hour); err != nil {
			return fmt.Errorf("failed to enable schedule: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Schedule enabled for %s (%s)\n", task, schedule.FormatSchedule(interval, hour))
		return nil
	},
}

var disableCmd = &cobra.Command{
	Use:   "disable",
	Short: "Disable a scheduled maintenance task",
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := schedule.GetScheduler()
		if err != nil {
			return fmt.Errorf("scheduler unavailable: %w", err)
		}
		task, err := selectedScheduleTask(cmd)
		if err != nil {
			return fmt.Errorf("invalid task: %w", err)
		}

		if err := s.Disable(task); err != nil {
			return fmt.Errorf("failed to disable schedule: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Schedule disabled for %s\n", task)
		return nil
	},
}

var scheduleConfigCmd = &cobra.Command{
	Use:   "config",
	Short: "Show or update saved session-refresh schedule config",
	RunE: func(cmd *cobra.Command, args []string) error {
		task, err := selectedScheduleTask(cmd)
		if err != nil {
			return fmt.Errorf("invalid task: %w", err)
		}
		if task != schedule.SessionRefreshTask {
			return errors.New("schedule config currently supports session-refresh only")
		}

		s, err := scheduleStatusScheduler()
		if err != nil {
			return fmt.Errorf("scheduler unavailable: %w", err)
		}

		enabled, interval, hour := sessionRefreshScheduleConfig()
		status, err := s.Status(task)
		if err != nil {
			return fmt.Errorf("failed to read schedule status: %w", err)
		}
		changed := cmd.Flags().Changed("enabled") || cmd.Flags().Changed("interval") || cmd.Flags().Changed("hour")

		if !changed {
			fmt.Fprintf(cmd.OutOrStdout(), "Schedule config (%s): enabled=%v interval=%s hour=%02d status=%s\n", task, enabled, interval, hour, status)
			printScheduleProblem(cmd.OutOrStdout(), s, task, status)
			return nil
		}

		explicitDisable := false
		if cmd.Flags().Changed("enabled") {
			enabled, _ = cmd.Flags().GetBool("enabled")
			explicitDisable = !enabled
		} else if strings.EqualFold(status, "enabled") {
			enabled = true
		}

		if cmd.Flags().Changed("interval") {
			rawInterval, _ := cmd.Flags().GetString("interval")
			interval, err = schedule.ParseInterval(rawInterval)
			if err != nil {
				return fmt.Errorf("invalid interval: %w", err)
			}
		}

		if cmd.Flags().Changed("hour") {
			hourStr, _ := cmd.Flags().GetString("hour")
			hour, err = schedule.ParseHour(hourStr)
			if err != nil {
				return fmt.Errorf("invalid hour: %w", err)
			}
		}

		// Capture the platform scheduler state before touching it: if the
		// config write fails below, the scheduler is restored so it never
		// contradicts the config file — the same discipline
		// applyConfigUpdateAndSave applies to config API writes.
		previous, err := s.Describe(task)
		if err != nil {
			return fmt.Errorf("failed to read the current schedule: %w", err)
		}

		if enabled {
			if err := s.Enable(task, interval, hour); err != nil {
				return fmt.Errorf("failed to enable schedule: %w", err)
			}
		} else if explicitDisable {
			if err := s.Disable(task); err != nil {
				return fmt.Errorf("failed to disable schedule: %w", err)
			}
		}

		viper.Set("session_refresh_enabled", enabled)
		viper.Set("session_refresh_interval", interval)
		viper.Set("session_refresh_hour", hour)
		if err := writeConfig(); err != nil {
			saveErr := fmt.Errorf("failed to write config: %w", err)
			var restoreErr error
			if previous.Enabled {
				restoreErr = s.Enable(task, previous.Interval, previous.Hour)
			} else {
				restoreErr = s.Disable(task)
			}
			if restoreErr != nil {
				return errors.Join(saveErr, fmt.Errorf("failed to restore the previous schedule: %w", restoreErr))
			}
			return saveErr
		}

		if enabled {
			fmt.Fprintf(cmd.OutOrStdout(), "Schedule config updated and enabled for %s (%s)\n", task, schedule.FormatSchedule(interval, hour))
			return nil
		}
		if explicitDisable {
			fmt.Fprintf(cmd.OutOrStdout(), "Schedule config updated and disabled for %s\n", task)
			return nil
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Schedule config updated for %s (%s, not enabled)\n", task, schedule.FormatSchedule(interval, hour))
		return nil
	},
}

// printScheduleProblem adds one line when an enabled job looks broken. It is
// advisory: a Describe failure must not fail a working status command.
func printScheduleProblem(w io.Writer, s schedule.Scheduler, task schedule.Task, status string) {
	if status != "enabled" {
		return
	}
	state, err := s.Describe(task)
	if err != nil || state.Problem == "" {
		return
	}
	advice := fmt.Sprintf("Check ~/.oct/logs/%s.log for the cause.", task)
	if strings.HasPrefix(state.Problem, "program not found") {
		// A bare re-enable would reset the schedule to the flag defaults, so
		// spell out the current one.
		command := fmt.Sprintf("oct schedule enable --task %s", task)
		if state.Interval == "" {
			command += "` with your --interval and --hour"
		} else {
			command += " --interval " + state.Interval
			if schedule.IntervalUsesHour(state.Interval) {
				command += fmt.Sprintf(" --hour %d", state.Hour)
			}
			command += "`"
		}
		advice = fmt.Sprintf("Run `%s to register the current oct path.", command)
	}
	fmt.Fprintf(w, "Problem: %s. %s\n", state.Problem, advice)
}

func selectedScheduleTask(cmd *cobra.Command) (schedule.Task, error) {
	raw, _ := cmd.Flags().GetString("task")
	return schedule.ParseTask(raw)
}

func sessionRefreshScheduleConfig() (bool, string, int) {
	enabled := viper.GetBool("session_refresh_enabled")
	interval, err := schedule.ParseInterval(viper.GetString("session_refresh_interval"))
	if err != nil {
		interval = schedule.DailyInterval
	}
	hour := viper.GetInt("session_refresh_hour")
	if hour < 0 || hour > 23 {
		hour = schedule.DefaultHour
	}
	return enabled, interval, hour
}

func init() {
	rootCmd.AddCommand(scheduleCmd)
	scheduleCmd.AddCommand(enableCmd)
	scheduleCmd.AddCommand(disableCmd)
	scheduleCmd.AddCommand(scheduleConfigCmd)

	enableCmd.Flags().String("interval", "daily", "Update interval (weekly, daily, 12h, 6h, or 1h)")
	enableCmd.Flags().String("hour", strconv.Itoa(schedule.DefaultHour), "Hour of the day (0-23)")
	for _, c := range []*cobra.Command{scheduleCmd, enableCmd, disableCmd} {
		c.Flags().String("task", string(schedule.AgentUpdateTask), "Scheduled task (agent-update or session-refresh)")
	}
	scheduleConfigCmd.Flags().String("task", string(schedule.SessionRefreshTask), "Scheduled task (session-refresh)")
	scheduleConfigCmd.Flags().Bool("enabled", false, "Enable or disable the saved schedule")
	scheduleConfigCmd.Flags().String("interval", "", "Saved interval (weekly, daily, 12h, 6h, or 1h)")
	scheduleConfigCmd.Flags().String("hour", "", "Hour of the day for weekly/daily schedules (0-23)")
}
