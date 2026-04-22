package manager

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildGeneratedConfig(t *testing.T) {
	root := t.TempDir()
	modelDir := filepath.Join(root, "models")
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatalf("mkdir models: %v", err)
	}

	modelFiles := []string{
		"Qwen3-Coder-30B-A3B-Instruct-1M-Q4_K_M.gguf",
		"Ternary-Bonsai-8B-Q2_0.gguf",
		"Ternary-Bonsai-8B-F16.gguf",
	}
	for _, name := range modelFiles {
		if err := os.WriteFile(filepath.Join(modelDir, name), []byte("test"), 0o644); err != nil {
			t.Fatalf("write model file %s: %v", name, err)
		}
	}

	manifestPath := filepath.Join(root, "pi-llama-models.yaml")
	manifest := strings.TrimSpace(`
models:
  - model: Qwen3-Coder-30B-A3B-Instruct-1M-Q4_K_M.gguf
    ctx-size: [16384, 65536]
  - model: Ternary-Bonsai-8B-Q2_0.gguf
    ctx-size: [32768]
  - model: Ternary-Bonsai-8B-F16.gguf
    ctx-size: [32768]
`) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	generated, err := buildGeneratedConfig(modelDir, manifestPath)
	if err != nil {
		t.Fatalf("buildGeneratedConfig: %v", err)
	}

	expectedIDs := []string{
		"qwen3-coder-30b-a3b-instruct-1m-q4-k-m-16k",
		"qwen3-coder-30b-a3b-instruct-1m-q4-k-m-64k",
		"ternary-bonsai-8b-q2-0-32k",
		"ternary-bonsai-8b-f16-32k",
	}
	if len(generated.ManagedIDs) != len(expectedIDs) {
		t.Fatalf("managed id count mismatch: got %d want %d", len(generated.ManagedIDs), len(expectedIDs))
	}
	for index, id := range expectedIDs {
		if generated.ManagedIDs[index] != id {
			t.Fatalf("managed id %d mismatch: got %s want %s", index, generated.ManagedIDs[index], id)
		}
	}

	expectedNames := []string{
		"Qwen3 Coder 30B 16k",
		"Qwen3 Coder 30B 64k",
		"Ternary Bonsai 8B Q2_0 32k",
		"Ternary Bonsai 8B F16 32k",
	}
	for index, name := range expectedNames {
		if generated.PIModels[index].Name != name {
			t.Fatalf("pi model name %d mismatch: got %s want %s", index, generated.PIModels[index].Name, name)
		}
	}

	if !strings.Contains(generated.Preset, filepath.Join(modelDir, "Qwen3-Coder-30B-A3B-Instruct-1M-Q4_K_M.gguf")) {
		t.Fatalf("generated preset does not contain absolute qwen path: %s", generated.Preset)
	}
}

func TestLoadManifestRejectsMultipleYAMLDocuments(t *testing.T) {
	root := t.TempDir()
	manifestPath := filepath.Join(root, "pi-llama-models.yaml")
	manifest := strings.TrimSpace(`
models:
  - model: Qwen3-Coder-30B-A3B-Instruct-1M-Q4_K_M.gguf
    ctx-size: [16384]
---
models:
  - model: Ternary-Bonsai-8B-Q2_0.gguf
    ctx-size: [32768]
`) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	_, err := loadManifest(manifestPath)
	if err == nil {
		t.Fatal("loadManifest succeeded for multiple YAML documents")
	}
	if !strings.Contains(err.Error(), "must contain exactly one YAML document") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseRuntimeConfigBuildsManagedPaths(t *testing.T) {
	root := t.TempDir()

	cfg, err := ParseRuntimeConfig([]string{
		"--model-dir", filepath.Join(root, "models"),
		"--manifest", filepath.Join(root, "pi-llama-models.yaml"),
		"--server-bin", filepath.Join(root, "runtime", "llama-server"),
		"--pi-agent-dir", filepath.Join(root, "pi-agent"),
	})
	if err != nil {
		t.Fatalf("ParseRuntimeConfig: %v", err)
	}

	if cfg.modelDir != filepath.Join(root, "models") {
		t.Fatalf("modelDir mismatch: got %s", cfg.modelDir)
	}
	if cfg.serverDir != filepath.Join(root, "runtime") {
		t.Fatalf("serverDir mismatch: got %s", cfg.serverDir)
	}
	if cfg.piModelsPath != filepath.Join(root, "pi-agent", "models.json") {
		t.Fatalf("piModelsPath mismatch: got %s", cfg.piModelsPath)
	}
	if cfg.generatedINIPath != filepath.Join(root, "pi-agent", "llama-router.generated.ini") {
		t.Fatalf("generatedINIPath mismatch: got %s", cfg.generatedINIPath)
	}
	if cfg.managedStatePath != filepath.Join(root, "pi-agent", "llama-router.managed.json") {
		t.Fatalf("managedStatePath mismatch: got %s", cfg.managedStatePath)
	}
}

func TestParseRuntimeConfigRequiresAllPathFlags(t *testing.T) {
	_, err := ParseRuntimeConfig([]string{
		"--model-dir", "models",
		"--manifest", "pi-llama-models.yaml",
		"--server-bin", "runtime/llama-server",
	})
	if err == nil {
		t.Fatal("ParseRuntimeConfig succeeded without --pi-agent-dir")
	}
	if !strings.Contains(err.Error(), "--pi-agent-dir is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseRuntimeConfigHelpRequested(t *testing.T) {
	_, err := ParseRuntimeConfig([]string{"-h"})
	if !errors.Is(err, ErrHelpRequested) {
		t.Fatalf("expected ErrHelpRequested, got %v", err)
	}
}

func TestHasQuarantineAttributeDetectsListedAttribute(t *testing.T) {
	originalListExtendedAttributes := listExtendedAttributes
	listExtendedAttributes = func(path string) ([]byte, error) {
		if path != "/tmp/llama-server" {
			t.Fatalf("unexpected path: %s", path)
		}
		return []byte("com.apple.quarantine\nuser.test\n"), nil
	}
	t.Cleanup(func() {
		listExtendedAttributes = originalListExtendedAttributes
	})

	quarantined, err := hasQuarantineAttribute("/tmp/llama-server")
	if err != nil {
		t.Fatalf("hasQuarantineAttribute: %v", err)
	}
	if !quarantined {
		t.Fatal("expected quarantine attribute to be detected")
	}
}

func TestHasQuarantineAttributeFailsOnXattrError(t *testing.T) {
	originalListExtendedAttributes := listExtendedAttributes
	listExtendedAttributes = func(string) ([]byte, error) {
		return []byte("Operation not permitted"), errors.New("exit status 1")
	}
	t.Cleanup(func() {
		listExtendedAttributes = originalListExtendedAttributes
	})

	quarantined, err := hasQuarantineAttribute("/tmp/llama-server")
	if err == nil {
		t.Fatal("hasQuarantineAttribute succeeded despite xattr failure")
	}
	if quarantined {
		t.Fatal("quarantine attribute should not be reported on xattr failure")
	}
	if !strings.Contains(err.Error(), "Operation not permitted") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdatePIConfigReplacesPreviousManagedIDs(t *testing.T) {
	root := t.TempDir()
	piModelsPath := filepath.Join(root, "models.json")
	generatedINIPath := filepath.Join(root, "generated.ini")
	managedStatePath := filepath.Join(root, "managed.json")

	original := map[string]any{
		"providers": map[string]any{
			"llama-cpp": map[string]any{
				"models": []any{
					map[string]any{"id": "keep-me", "name": "Keep Me"},
					map[string]any{"id": "old-managed-1", "name": "Old 1"},
					map[string]any{"id": "old-managed-2", "name": "Old 2"},
				},
			},
		},
	}
	if err := atomicWriteJSON(piModelsPath, original); err != nil {
		t.Fatalf("write original models.json: %v", err)
	}
	if err := atomicWriteJSON(managedStatePath, managedState{ManagedIDs: []string{"old-managed-1", "old-managed-2"}}); err != nil {
		t.Fatalf("write managed state: %v", err)
	}

	generated := generatedConfig{
		Preset: "version = 1\n",
		PIModels: []piModel{
			{ID: "new-managed-1", Name: "New 1"},
			{ID: "new-managed-2", Name: "New 2"},
		},
		ManagedIDs: []string{"new-managed-1", "new-managed-2"},
	}

	if err := updatePIConfig(piModelsPath, generatedINIPath, managedStatePath, generated); err != nil {
		t.Fatalf("updatePIConfig: %v", err)
	}

	var updated map[string]any
	if err := readJSONFile(piModelsPath, &updated); err != nil {
		t.Fatalf("read updated models.json: %v", err)
	}

	providers := updated["providers"].(map[string]any)
	llamaCPP := providers["llama-cpp"].(map[string]any)
	models := llamaCPP["models"].([]any)
	if len(models) != 3 {
		t.Fatalf("models length mismatch: got %d want 3", len(models))
	}

	gotIDs := make([]string, 0, len(models))
	for _, raw := range models {
		entry := raw.(map[string]any)
		gotIDs = append(gotIDs, entry["id"].(string))
	}

	expectedIDs := []string{"keep-me", "new-managed-1", "new-managed-2"}
	for index, id := range expectedIDs {
		if gotIDs[index] != id {
			t.Fatalf("model id %d mismatch: got %s want %s", index, gotIDs[index], id)
		}
	}

	managedData, err := os.ReadFile(managedStatePath)
	if err != nil {
		t.Fatalf("read managed state: %v", err)
	}
	var managed managedState
	if err := json.Unmarshal(managedData, &managed); err != nil {
		t.Fatalf("decode managed state: %v", err)
	}
	if len(managed.ManagedIDs) != 2 || managed.ManagedIDs[0] != "new-managed-1" || managed.ManagedIDs[1] != "new-managed-2" {
		t.Fatalf("managed state mismatch: %#v", managed.ManagedIDs)
	}

	if content, err := os.ReadFile(generatedINIPath); err != nil {
		t.Fatalf("read generated ini: %v", err)
	} else if string(content) != generated.Preset {
		t.Fatalf("generated ini mismatch: got %q want %q", string(content), generated.Preset)
	}
}

func TestUpdatePIConfigRejectsUnmanagedIDConflictOnFirstRun(t *testing.T) {
	root := t.TempDir()
	piModelsPath := filepath.Join(root, "models.json")
	generatedINIPath := filepath.Join(root, "generated.ini")
	managedStatePath := filepath.Join(root, "managed.json")

	original := map[string]any{
		"providers": map[string]any{
			"llama-cpp": map[string]any{
				"models": []any{
					map[string]any{"id": "keep-me", "name": "Keep Me"},
					map[string]any{"id": "new-managed-1", "name": "User Managed Name"},
				},
			},
		},
	}
	if err := atomicWriteJSON(piModelsPath, original); err != nil {
		t.Fatalf("write original models.json: %v", err)
	}

	generated := generatedConfig{
		Preset: "version = 1\n",
		PIModels: []piModel{
			{ID: "new-managed-1", Name: "New 1"},
		},
		ManagedIDs: []string{"new-managed-1"},
	}

	err := updatePIConfig(piModelsPath, generatedINIPath, managedStatePath, generated)
	if err == nil {
		t.Fatal("updatePIConfig succeeded on first-run unmanaged id conflict")
	}
	if !strings.Contains(err.Error(), "already contains unmanaged ids that conflict") {
		t.Fatalf("unexpected error: %v", err)
	}

	var updated map[string]any
	if err := readJSONFile(piModelsPath, &updated); err != nil {
		t.Fatalf("read updated models.json: %v", err)
	}

	models := updated["providers"].(map[string]any)["llama-cpp"].(map[string]any)["models"].([]any)
	if len(models) != 2 {
		t.Fatalf("models length mismatch: got %d want 2", len(models))
	}
	conflictingModel := models[1].(map[string]any)
	if conflictingModel["id"] != "new-managed-1" || conflictingModel["name"] != "User Managed Name" {
		t.Fatalf("conflicting unmanaged model was modified: %#v", conflictingModel)
	}

	if _, err := os.Stat(generatedINIPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("generated ini should not exist after conflict: %v", err)
	}
	if _, err := os.Stat(managedStatePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("managed state should not exist after conflict: %v", err)
	}
}

func TestUpdatePIConfigRollsBackWhenManagedStateWriteFails(t *testing.T) {
	root := t.TempDir()
	piModelsPath := filepath.Join(root, "models.json")
	generatedINIPath := filepath.Join(root, "generated.ini")
	managedStatePath := filepath.Join(root, "managed.json")

	originalModels := map[string]any{
		"providers": map[string]any{
			"llama-cpp": map[string]any{
				"models": []any{
					map[string]any{"id": "keep-me", "name": "Keep Me"},
					map[string]any{"id": "old-managed-1", "name": "Old 1"},
				},
			},
		},
	}
	if err := atomicWriteJSON(piModelsPath, originalModels); err != nil {
		t.Fatalf("write original models.json: %v", err)
	}

	originalPreset := "version = 1\n[old-managed-1]\nmodel = /tmp/original.gguf\n"
	if err := atomicWriteText(generatedINIPath, originalPreset); err != nil {
		t.Fatalf("write original generated ini: %v", err)
	}

	originalManagedState := managedState{ManagedIDs: []string{"old-managed-1"}}
	if err := atomicWriteJSON(managedStatePath, originalManagedState); err != nil {
		t.Fatalf("write original managed state: %v", err)
	}

	originalModelsData, err := os.ReadFile(piModelsPath)
	if err != nil {
		t.Fatalf("read original models.json: %v", err)
	}
	originalPresetData, err := os.ReadFile(generatedINIPath)
	if err != nil {
		t.Fatalf("read original generated ini: %v", err)
	}
	originalManagedData, err := os.ReadFile(managedStatePath)
	if err != nil {
		t.Fatalf("read original managed state: %v", err)
	}

	generated := generatedConfig{
		Preset: "version = 1\n[new-managed-1]\nmodel = /tmp/new.gguf\n",
		PIModels: []piModel{
			{ID: "new-managed-1", Name: "New 1"},
			{ID: "new-managed-2", Name: "New 2"},
		},
		ManagedIDs: []string{"new-managed-1", "new-managed-2"},
	}

	err = updatePIConfigWithWriter(piModelsPath, generatedINIPath, managedStatePath, generated, func(path string, content string) error {
		if path == managedStatePath {
			return errors.New("forced managed state failure")
		}
		return atomicWriteText(path, content)
	})
	if err == nil {
		t.Fatal("updatePIConfigWithWriter succeeded despite forced managed state failure")
	}
	if !strings.Contains(err.Error(), "forced managed state failure") {
		t.Fatalf("unexpected error: %v", err)
	}

	modelsData, err := os.ReadFile(piModelsPath)
	if err != nil {
		t.Fatalf("read models.json after rollback: %v", err)
	}
	if string(modelsData) != string(originalModelsData) {
		t.Fatalf("models.json was not rolled back:\n got: %q\nwant: %q", string(modelsData), string(originalModelsData))
	}

	presetData, err := os.ReadFile(generatedINIPath)
	if err != nil {
		t.Fatalf("read generated ini after rollback: %v", err)
	}
	if string(presetData) != string(originalPresetData) {
		t.Fatalf("generated ini was not rolled back:\n got: %q\nwant: %q", string(presetData), string(originalPresetData))
	}

	managedData, err := os.ReadFile(managedStatePath)
	if err != nil {
		t.Fatalf("read managed state after rollback: %v", err)
	}
	if string(managedData) != string(originalManagedData) {
		t.Fatalf("managed state changed despite rollback:\n got: %q\nwant: %q", string(managedData), string(originalManagedData))
	}
}

func TestRunRollsBackPIConfigWhenExecFails(t *testing.T) {
	root := t.TempDir()

	modelDir := filepath.Join(root, "models")
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatalf("mkdir models: %v", err)
	}

	modelName := "Qwen3-Coder-30B-A3B-Instruct-1M-Q4_K_M.gguf"
	if err := os.WriteFile(filepath.Join(modelDir, modelName), []byte("test"), 0o644); err != nil {
		t.Fatalf("write model file: %v", err)
	}

	manifestPath := filepath.Join(root, "pi-llama-models.yaml")
	manifest := strings.TrimSpace(`
models:
  - model: Qwen3-Coder-30B-A3B-Instruct-1M-Q4_K_M.gguf
    ctx-size: [16384]
`) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	runtimeDir := filepath.Join(root, "runtime")
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		t.Fatalf("mkdir runtime: %v", err)
	}
	serverBin := filepath.Join(runtimeDir, "llama-server")
	if err := os.WriteFile(serverBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write server bin: %v", err)
	}

	piAgentDir := filepath.Join(root, "pi-agent")
	if err := os.MkdirAll(piAgentDir, 0o755); err != nil {
		t.Fatalf("mkdir pi-agent: %v", err)
	}

	piModelsPath := filepath.Join(piAgentDir, "models.json")
	generatedINIPath := filepath.Join(piAgentDir, "llama-router.generated.ini")
	managedStatePath := filepath.Join(piAgentDir, "llama-router.managed.json")

	originalModels := map[string]any{
		"providers": map[string]any{
			"llama-cpp": map[string]any{
				"models": []any{
					map[string]any{"id": "keep-me", "name": "Keep Me"},
					map[string]any{"id": "old-managed-1", "name": "Old 1"},
				},
			},
		},
	}
	if err := atomicWriteJSON(piModelsPath, originalModels); err != nil {
		t.Fatalf("write original models.json: %v", err)
	}

	originalPreset := "version = 1\n[old-managed-1]\nmodel = /tmp/original.gguf\n"
	if err := atomicWriteText(generatedINIPath, originalPreset); err != nil {
		t.Fatalf("write original generated ini: %v", err)
	}

	originalManagedState := managedState{ManagedIDs: []string{"old-managed-1"}}
	if err := atomicWriteJSON(managedStatePath, originalManagedState); err != nil {
		t.Fatalf("write original managed state: %v", err)
	}

	cfg, err := ParseRuntimeConfig([]string{
		"--model-dir", modelDir,
		"--manifest", manifestPath,
		"--server-bin", serverBin,
		"--pi-agent-dir", piAgentDir,
	})
	if err != nil {
		t.Fatalf("ParseRuntimeConfig: %v", err)
	}

	originalModelsData, err := os.ReadFile(piModelsPath)
	if err != nil {
		t.Fatalf("read original models.json: %v", err)
	}
	originalPresetData, err := os.ReadFile(generatedINIPath)
	if err != nil {
		t.Fatalf("read original generated ini: %v", err)
	}
	originalManagedData, err := os.ReadFile(managedStatePath)
	if err != nil {
		t.Fatalf("read original managed state: %v", err)
	}

	originalListExtendedAttributes := listExtendedAttributes
	listExtendedAttributes = func(path string) ([]byte, error) {
		if path != serverBin {
			t.Fatalf("unexpected quarantine check path: %s", path)
		}
		return []byte{}, nil
	}
	t.Cleanup(func() {
		listExtendedAttributes = originalListExtendedAttributes
	})

	originalExecLlamaServer := execLlamaServer
	execLlamaServer = func(path string, args []string, env []string) error {
		if path != serverBin {
			t.Fatalf("unexpected exec path: %s", path)
		}
		if len(args) != 7 {
			t.Fatalf("unexpected exec arg count: %d", len(args))
		}
		if args[0] != serverBin || args[1] != "--models-preset" || args[2] != generatedINIPath || args[3] != "--host" || args[4] != host || args[5] != "--port" || args[6] != port {
			t.Fatalf("unexpected exec args: %#v", args)
		}
		return errors.New("exec format error")
	}
	t.Cleanup(func() {
		execLlamaServer = originalExecLlamaServer
	})

	err = Run(cfg)
	if err == nil {
		t.Fatal("Run succeeded despite exec failure")
	}
	if !strings.Contains(err.Error(), "rolled back PI config changes") {
		t.Fatalf("expected rollback error, got: %v", err)
	}

	modelsData, err := os.ReadFile(piModelsPath)
	if err != nil {
		t.Fatalf("read models.json after rollback: %v", err)
	}
	if string(modelsData) != string(originalModelsData) {
		t.Fatalf("models.json was not rolled back:\n got: %q\nwant: %q", string(modelsData), string(originalModelsData))
	}

	presetData, err := os.ReadFile(generatedINIPath)
	if err != nil {
		t.Fatalf("read generated ini after rollback: %v", err)
	}
	if string(presetData) != string(originalPresetData) {
		t.Fatalf("generated ini was not rolled back:\n got: %q\nwant: %q", string(presetData), string(originalPresetData))
	}

	managedData, err := os.ReadFile(managedStatePath)
	if err != nil {
		t.Fatalf("read managed state after rollback: %v", err)
	}
	if string(managedData) != string(originalManagedData) {
		t.Fatalf("managed state was not rolled back:\n got: %q\nwant: %q", string(managedData), string(originalManagedData))
	}
}
