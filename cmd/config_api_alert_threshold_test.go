package cmd

import "testing"

func TestAlertConfigUpdateThresholdPercentAndDefault(t *testing.T) {
	const stored = "usage_alert_threshold_percent: 80\nusage_alert_thresholds:\n  default: 80\n  \"5h\": 90\n"
	for _, tc := range []struct {
		name, payload string
		want          float64
	}{
		{"percent only moves the default", `{"alert":{"threshold_percent":85}}`, 85},
		{"percent with other thresholds only", `{"alert":{"threshold_percent":85,"thresholds":{"7d":92}}}`, 85},
		{"explicit default wins", `{"alert":{"threshold_percent":85,"thresholds":{"default":75}}}`, 75},
		{"no percent keeps the default", `{"alert":{"cooldown_minutes":30}}`, 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := alertConfigFile(t, stored)
			alertRun(t, path, "config", "update", "--payload", tc.payload)
			got := alertShown(t, path).GlobalThresholds
			if got["default"] != tc.want || got["5h"] != 90 {
				t.Fatalf("thresholds = %v, want default=%v 5h=90", got, tc.want)
			}
		})
	}
}
