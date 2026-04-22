package manager

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type textFileWrite struct {
	path    string
	content string
}

type textFileSnapshot struct {
	path    string
	exists  bool
	content string
}

type textFileWriter func(path string, content string) error

func updatePIConfig(piModelsPath string, generatedINIPath string, managedStatePath string, generated generatedConfig) error {
	return updatePIConfigWithWriter(piModelsPath, generatedINIPath, managedStatePath, generated, atomicWriteText)
}

func updatePIConfigWithWriter(piModelsPath string, generatedINIPath string, managedStatePath string, generated generatedConfig, writeTextFile textFileWriter) error {
	var piConfig map[string]any
	if err := readJSONFile(piModelsPath, &piConfig); err != nil {
		return err
	}

	providersValue, ok := piConfig["providers"]
	if !ok {
		return fmt.Errorf("%s is missing providers object", piModelsPath)
	}
	providers, ok := providersValue.(map[string]any)
	if !ok {
		return fmt.Errorf("%s is missing providers object", piModelsPath)
	}

	llamaCPPValue, ok := providers["llama-cpp"]
	if !ok {
		return fmt.Errorf("%s is missing providers.llama-cpp object", piModelsPath)
	}
	llamaCPP, ok := llamaCPPValue.(map[string]any)
	if !ok {
		return fmt.Errorf("%s is missing providers.llama-cpp object", piModelsPath)
	}

	existingModelsValue, ok := llamaCPP["models"]
	if !ok {
		return fmt.Errorf("%s is missing providers.llama-cpp.models array", piModelsPath)
	}
	existingModels, ok := existingModelsValue.([]any)
	if !ok {
		return fmt.Errorf("%s is missing providers.llama-cpp.models array", piModelsPath)
	}

	previousManagedIDs := make([]string, 0)
	if _, err := os.Stat(managedStatePath); err == nil {
		var state managedState
		if err := readJSONFile(managedStatePath, &state); err != nil {
			return err
		}
		if state.ManagedIDs == nil {
			return fmt.Errorf("%s must contain managed_ids as an array of strings", managedStatePath)
		}
		previousManagedIDs = state.ManagedIDs
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to stat managed state %s: %w", managedStatePath, err)
	}

	replaceableIDs := map[string]struct{}{}
	for _, id := range previousManagedIDs {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("%s must contain managed_ids as an array of strings", managedStatePath)
		}
		replaceableIDs[id] = struct{}{}
	}

	filteredModels := make([]any, 0, len(existingModels))
	remainingIDs := map[string]struct{}{}
	for _, entry := range existingModels {
		modelEntry, ok := entry.(map[string]any)
		if !ok {
			return fmt.Errorf("%s contains a non-object entry in providers.llama-cpp.models", piModelsPath)
		}
		entryIDValue, ok := modelEntry["id"]
		if !ok {
			return fmt.Errorf("%s contains a model entry without a string id", piModelsPath)
		}
		entryID, ok := entryIDValue.(string)
		if !ok {
			return fmt.Errorf("%s contains a model entry without a string id", piModelsPath)
		}
		if _, replaceable := replaceableIDs[entryID]; replaceable {
			continue
		}
		filteredModels = append(filteredModels, modelEntry)
		remainingIDs[entryID] = struct{}{}
	}

	conflicts := make([]string, 0)
	for _, model := range generated.PIModels {
		if _, exists := remainingIDs[model.ID]; exists {
			conflicts = append(conflicts, model.ID)
		}
	}
	if len(conflicts) > 0 {
		sort.Strings(conflicts)
		return fmt.Errorf("providers.llama-cpp.models already contains unmanaged ids that conflict with pi-llama-manager-managed ids: %s", strings.Join(conflicts, ", "))
	}

	newModels := make([]any, 0, len(filteredModels)+len(generated.PIModels))
	newModels = append(newModels, filteredModels...)
	for _, model := range generated.PIModels {
		newModels = append(newModels, map[string]any{
			"id":   model.ID,
			"name": model.Name,
		})
	}
	llamaCPP["models"] = newModels

	piConfigJSON, err := marshalIndentedJSON(piConfig)
	if err != nil {
		return err
	}
	managedStateJSON, err := marshalIndentedJSON(managedState{ManagedIDs: generated.ManagedIDs})
	if err != nil {
		return err
	}

	if err := writeTextFilesTransactionally([]textFileWrite{
		{path: generatedINIPath, content: generated.Preset},
		{path: piModelsPath, content: piConfigJSON},
		{path: managedStatePath, content: managedStateJSON},
	}, writeTextFile); err != nil {
		return err
	}

	return nil
}

func readJSONFile(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("file not found: %s", path)
		}
		return fmt.Errorf("failed to read %s: %w", path, err)
	}

	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", path, err)
	}
	return nil
}

func atomicWriteJSON(path string, payload any) error {
	data, err := marshalIndentedJSON(payload)
	if err != nil {
		return err
	}
	return atomicWriteText(path, data)
}

func marshalIndentedJSON(payload any) (string, error) {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to encode JSON payload: %w", err)
	}
	return string(data) + "\n", nil
}

func writeTextFilesTransactionally(writes []textFileWrite, writeTextFile textFileWriter) error {
	snapshots := make([]textFileSnapshot, 0, len(writes))
	for _, write := range writes {
		snapshot, err := snapshotTextFile(write.path)
		if err != nil {
			return err
		}
		snapshots = append(snapshots, snapshot)
	}

	applied := 0
	for _, write := range writes {
		if err := writeTextFile(write.path, write.content); err != nil {
			if rollbackErr := rollbackTextFiles(snapshots[:applied], writeTextFile); rollbackErr != nil {
				return fmt.Errorf("%w; rollback failed: %v", err, rollbackErr)
			}
			return err
		}
		applied++
	}

	return nil
}

func snapshotTextFile(path string) (textFileSnapshot, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		return textFileSnapshot{
			path:    path,
			exists:  true,
			content: string(data),
		}, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return textFileSnapshot{path: path}, nil
	}
	return textFileSnapshot{}, fmt.Errorf("failed to read %s for rollback snapshot: %w", path, err)
}

func rollbackTextFiles(snapshots []textFileSnapshot, writeTextFile textFileWriter) error {
	rollbackErrors := make([]string, 0)
	for index := len(snapshots) - 1; index >= 0; index-- {
		snapshot := snapshots[index]
		if snapshot.exists {
			if err := writeTextFile(snapshot.path, snapshot.content); err != nil {
				rollbackErrors = append(rollbackErrors, fmt.Sprintf("%s: %v", snapshot.path, err))
			}
			continue
		}

		if err := os.Remove(snapshot.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			rollbackErrors = append(rollbackErrors, fmt.Sprintf("%s: %v", snapshot.path, err))
		}
	}
	if len(rollbackErrors) > 0 {
		return errors.New(strings.Join(rollbackErrors, "; "))
	}
	return nil
}

func atomicWriteText(path string, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create parent directory for %s: %w", path, err)
	}

	tempFile, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file for %s: %w", path, err)
	}

	tempPath := tempFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()

	if _, err := tempFile.WriteString(content); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("failed to write temp file for %s: %w", path, err)
	}
	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file for %s: %w", path, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("failed to replace %s atomically: %w", path, err)
	}

	cleanup = false
	return nil
}
