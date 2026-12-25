package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

func MigrateLegacyConfig() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	legacyPath := filepath.Join(home, ".oct", "config")
	newPath := filepath.Join(home, ".oct", "config.yaml")

	// If new config already exists, skip migration
	if _, err := os.Stat(newPath); err == nil {
		return nil
	}

	// If legacy config doesn't exist, nothing to migrate
	if _, err := os.Stat(legacyPath); os.IsNotExist(err) {
		return nil
	}

	file, err := os.Open(legacyPath)
	if err != nil {
		return err
	}

	var enabledTools []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "enabled_tools=") {
			value := strings.TrimPrefix(line, "enabled_tools=")
			if value != "all" && value != "" {
				for _, tool := range strings.Split(value, ",") {
					if tool = strings.TrimSpace(tool); tool != "" {
						enabledTools = append(enabledTools, tool)
					}
				}
			}
		}
	}
	// A partial read (I/O error) must not migrate an empty enabled_tools and
	// archive the original away as .bak.
	scanErr := scanner.Err()
	// Close explicitly instead of defer: Windows refuses to rename a file
	// that is still open, and the .bak rename below would fail there.
	if err := file.Close(); err != nil && scanErr == nil {
		scanErr = err
	}
	if scanErr != nil {
		return fmt.Errorf("reading legacy config %s: %w", legacyPath, scanErr)
	}

	viper.Set("enabled_tools", enabledTools)

	// Create directory if not exists
	err = os.MkdirAll(filepath.Dir(newPath), 0o700)
	if err != nil {
		return err
	}

	// The migrated config can carry secrets (e.g. github_api_token), so it
	// must never exist at the process umask's default permissions — not even
	// transiently. Write through a 0600 temp file and rename into place;
	// the temp is closed before the rename because Windows refuses to
	// rename a file that is still open. The temp keeps the target's
	// extension so viper can infer the config format from the name.
	tmp, err := os.CreateTemp(filepath.Dir(newPath), "*"+filepath.Ext(newPath))
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := viper.WriteConfigAs(tmpName); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpName, newPath); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "Migrated legacy config from %s to %s\n", legacyPath, newPath)

	// Optionally backup legacy config
	return os.Rename(legacyPath, legacyPath+".bak")
}
