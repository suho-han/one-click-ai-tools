package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

// usageWatchAlertInterval is the alert evaluation cadence inside watch mode:
// usage snapshots refresh every minute, but alert state only needs to be
// evaluated a few times per hour. Overridable in tests.
var usageWatchAlertInterval = 5 * time.Minute

type usageWatchOptions struct {
	interval      time.Duration
	alertInterval time.Duration
	noHistory     bool
	noTrend       bool
	noAlerts      bool
	notify        bool
	stdin         io.Reader
	stdout        io.Writer
	stderr        io.Writer
	now           func() time.Time
	fetch         func(context.Context) ([]usage.UsageResult, error)
	alert         func(*cobra.Command, []usage.UsageResult, bool)
	reloadConfig  func() error
}

// reloadUsageWatchConfig re-reads the config file before each watch fetch so
// the long-lived helper observes provider, credential, and alert changes
// saved by the menubar. A missing file is not an error (fresh install or
// tests); a malformed file keeps the previous config active and reports the
// parse error so the watch loop can warn and continue.
func reloadUsageWatchConfig() error {
	if err := viper.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	dropStaleAlertDefault()
	return nil
}

// runUsageWatch keeps one long-lived `oct usage --json --watch` process alive
// for the menubar: it emits one NDJSON snapshot immediately, then again on
// each --interval tick or each "refresh" line on stdin, and exits cleanly
// when stdin reaches EOF (the parent closed the pipe) or the context is
// cancelled. Keeping the process resident avoids spawning `oct` every minute
// and lets provider scan caches live in this process's memory.
func runUsageWatch(ctx context.Context, cmd *cobra.Command, opts usageWatchOptions) error {
	// Direct RunE calls in tests may not go through Execute, which is what
	// installs the command context; never dereference a nil context here.
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.stdin == nil {
		opts.stdin = strings.NewReader("")
	}
	if opts.stdout == nil {
		opts.stdout = os.Stdout
	}
	if opts.stderr == nil {
		opts.stderr = cmd.ErrOrStderr()
	}
	if opts.now == nil {
		opts.now = time.Now
	}
	if opts.fetch == nil {
		opts.fetch = usageFetcher
	}
	if opts.alert == nil {
		opts.alert = maybeSendUsageAlerts
	}
	if opts.reloadConfig == nil {
		opts.reloadConfig = reloadUsageWatchConfig
	}
	if opts.alertInterval <= 0 {
		opts.alertInterval = usageWatchAlertInterval
	}

	// Unbuffered event channel: refresh requests are delivered in order and
	// the final close is observed only after every queued line was handled.
	events := make(chan struct{})
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(opts.stdin)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) != "refresh" {
				continue
			}
			select {
			case events <- struct{}{}:
			case <-ctx.Done():
				return
			}
		}
	}()

	var lastAlert time.Time
	emit := func(initial bool) error {
		if err := opts.reloadConfig(); err != nil {
			fmt.Fprintf(opts.stderr, "[oct] watch config reload failed (keeping previous config): %v\n", err)
		}
		results, err := opts.fetch(ctx)
		if err != nil {
			return fmt.Errorf("fetch usage: %w", err)
		}
		now := opts.now()
		if !opts.noAlerts && (lastAlert.IsZero() || now.Sub(lastAlert) >= opts.alertInterval) {
			lastAlert = now
			opts.alert(cmd, results, opts.notify)
		}
		trends := recordAndLoadTrends(cmd, results, opts.noHistory, opts.noTrend)
		markReconnectAvailability(results)
		data, err := usage.FormatJSONWithTrends(results, trends, false)
		if err != nil {
			return fmt.Errorf("print usage json: %w", err)
		}
		if _, err := fmt.Fprintln(opts.stdout, string(data)); err != nil {
			return fmt.Errorf("write usage snapshot: %w", err)
		}
		return nil
	}

	if err := emit(true); err != nil {
		return err
	}

	var tick <-chan time.Time
	if opts.interval > 0 {
		ticker := time.NewTicker(opts.interval)
		defer ticker.Stop()
		tick = ticker.C
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case _, ok := <-events:
			if !ok {
				return nil
			}
			if err := emit(false); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				fmt.Fprintf(opts.stderr, "[oct] watch refresh failed: %v\n", err)
			}
		case <-tick:
			if err := emit(false); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				fmt.Fprintf(opts.stderr, "[oct] watch refresh failed: %v\n", err)
			}
		}
	}
}
