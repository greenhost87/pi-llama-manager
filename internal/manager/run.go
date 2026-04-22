package manager

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

var execLlamaServer = syscall.Exec

func Run(cfg runtimeConfig) error {
	if err := requireDirectory(cfg.modelDir, "model directory"); err != nil {
		return err
	}
	if err := requireFile(cfg.manifestPath, "manifest"); err != nil {
		return err
	}
	if err := requireExecutable(cfg.serverBin, "llama-server binary"); err != nil {
		return err
	}
	if err := requireDirectory(cfg.piAgentDir, "PI agent directory"); err != nil {
		return err
	}
	if err := requireFile(cfg.piModelsPath, "PI models.json"); err != nil {
		return err
	}

	quarantined, err := hasQuarantineAttribute(cfg.serverBin)
	if err != nil {
		return err
	}
	if quarantined {
		return fmt.Errorf("llama-server is quarantined: run 'xattr -dr com.apple.quarantine %s' first", cfg.serverDir)
	}

	generated, err := buildGeneratedConfig(cfg.modelDir, cfg.manifestPath)
	if err != nil {
		return err
	}

	managedFileSnapshots, err := snapshotManagedFiles(
		cfg.piModelsPath,
		cfg.generatedINIPath,
		cfg.managedStatePath,
	)
	if err != nil {
		return err
	}

	if err := updatePIConfig(cfg.piModelsPath, cfg.generatedINIPath, cfg.managedStatePath, generated); err != nil {
		return err
	}

	fmt.Printf("Wrote preset: %s\n", cfg.generatedINIPath)
	fmt.Printf("Updated PI config: %s\n", cfg.piModelsPath)
	fmt.Printf("Managed model ids: %s\n", strings.Join(generated.ManagedIDs, ", "))
	fmt.Printf("Starting llama-server on http://%s:%s\n", host, port)

	args := []string{
		cfg.serverBin,
		"--models-preset", cfg.generatedINIPath,
		"--host", host,
		"--port", port,
	}
	if err := execLlamaServer(cfg.serverBin, args, os.Environ()); err != nil {
		if rollbackErr := rollbackTextFiles(managedFileSnapshots, atomicWriteText); rollbackErr != nil {
			return fmt.Errorf("failed to exec llama-server: %w; failed to roll back PI config changes: %v", err, rollbackErr)
		}
		return fmt.Errorf("failed to exec llama-server: %w; rolled back PI config changes", err)
	}

	return nil
}

func snapshotManagedFiles(paths ...string) ([]textFileSnapshot, error) {
	snapshots := make([]textFileSnapshot, 0, len(paths))
	for _, path := range paths {
		snapshot, err := snapshotTextFile(path)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, nil
}
