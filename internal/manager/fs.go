package manager

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var listExtendedAttributes = func(path string) ([]byte, error) {
	return exec.Command("xattr", path).CombinedOutput()
}

func requireDirectory(path string, description string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s not found: %s", description, path)
		}
		return fmt.Errorf("failed to stat %s %s: %w", description, path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory: %s", description, path)
	}
	return nil
}

func requireFile(path string, description string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s not found: %s", description, path)
		}
		return fmt.Errorf("failed to stat %s %s: %w", description, path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory, expected a file: %s", description, path)
	}
	return nil
}

func requireExecutable(path string, description string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s not found: %s", description, path)
		}
		return fmt.Errorf("failed to stat %s %s: %w", description, path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory, expected an executable file: %s", description, path)
	}
	if info.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not executable: %s", description, path)
	}
	return nil
}

func hasQuarantineAttribute(path string) (bool, error) {
	output, err := listExtendedAttributes(path)
	if err != nil {
		details := strings.TrimSpace(string(output))
		if details == "" {
			details = err.Error()
		}
		return false, fmt.Errorf("failed to list extended attributes for %s: %s", path, details)
	}

	for _, attribute := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(attribute) == quarantineAttrKey {
			return true, nil
		}
	}
	return false, nil
}

func resolveExistingPath(path string) (string, error) {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("failed to make path absolute %s: %w", path, err)
	}
	return filepath.EvalSymlinks(absolutePath)
}
