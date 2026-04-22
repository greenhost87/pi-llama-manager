package manager

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

func buildGeneratedConfig(modelDir string, manifestPath string) (generatedConfig, error) {
	resolvedModelDir, err := filepath.EvalSymlinks(modelDir)
	if err != nil {
		return generatedConfig{}, fmt.Errorf("failed to resolve model directory %s: %w", modelDir, err)
	}

	expectedGGUFs, err := listExpectedGGUFs(resolvedModelDir)
	if err != nil {
		return generatedConfig{}, err
	}
	if len(expectedGGUFs) == 0 {
		return generatedConfig{}, fmt.Errorf("no .gguf files found in %s", resolvedModelDir)
	}

	manifest, err := loadManifest(manifestPath)
	if err != nil {
		return generatedConfig{}, err
	}
	if len(manifest.Models) == 0 {
		return generatedConfig{}, fmt.Errorf("manifest %s must contain a non-empty models array", manifestPath)
	}

	manifestModelPaths := make([]string, 0, len(manifest.Models))
	seenManifestModels := map[string]struct{}{}
	generatedSections := make([]string, 0)
	generatedEntries := make([]generatedEntry, 0)
	generatedIDs := map[string]struct{}{}

	for index, model := range manifest.Models {
		context := fmt.Sprintf("manifest models[%d]", index+1)

		modelValue := strings.TrimSpace(model.Model)
		if modelValue == "" {
			return generatedConfig{}, fmt.Errorf("%s field model must not be empty", context)
		}
		if filepath.IsAbs(modelValue) {
			return generatedConfig{}, fmt.Errorf("%s field model must be relative to %s: %s", context, resolvedModelDir, modelValue)
		}

		modelPath, err := resolveExistingPath(filepath.Join(resolvedModelDir, filepath.Clean(modelValue)))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return generatedConfig{}, fmt.Errorf("%s field model points to a missing path: %s", context, filepath.Join(resolvedModelDir, filepath.Clean(modelValue)))
			}
			return generatedConfig{}, fmt.Errorf("failed to resolve %s field model %s: %w", context, modelValue, err)
		}

		if !strings.EqualFold(filepath.Ext(modelPath), ".gguf") {
			return generatedConfig{}, fmt.Errorf("%s field model is not a .gguf file: %s", context, modelPath)
		}
		if filepath.Dir(modelPath) != resolvedModelDir {
			return generatedConfig{}, fmt.Errorf("%s field model must point into %s: %s", context, resolvedModelDir, modelPath)
		}
		if _, exists := seenManifestModels[modelPath]; exists {
			return generatedConfig{}, fmt.Errorf("%s duplicates model file already declared elsewhere: %s", context, filepath.Base(modelPath))
		}
		seenManifestModels[modelPath] = struct{}{}
		manifestModelPaths = append(manifestModelPaths, modelPath)

		if len(model.CtxSize) == 0 {
			return generatedConfig{}, fmt.Errorf("%s field ctx-size must be a non-empty array of integers", context)
		}

		seenCtxSizes := map[int]struct{}{}
		ctxSizes := make([]int, 0, len(model.CtxSize))
		for ctxIndex, ctxSize := range model.CtxSize {
			ctxContext := fmt.Sprintf("%s field ctx-size[%d]", context, ctxIndex+1)
			if ctxSize <= 0 {
				return generatedConfig{}, fmt.Errorf("%s field ctx-size must be greater than zero", ctxContext)
			}
			if _, exists := seenCtxSizes[ctxSize]; exists {
				return generatedConfig{}, fmt.Errorf("%s duplicates an earlier ctx-size value: %d", ctxContext, ctxSize)
			}
			seenCtxSizes[ctxSize] = struct{}{}
			ctxSizes = append(ctxSizes, ctxSize)
		}

		nGPULayers := 99
		if model.NGPULayers != nil {
			if *model.NGPULayers <= 0 {
				return generatedConfig{}, fmt.Errorf("%s field n-gpu-layers must be greater than zero", context)
			}
			nGPULayers = *model.NGPULayers
		}

		var chatTemplate *string
		if model.ChatTemplate != nil {
			value := strings.TrimSpace(*model.ChatTemplate)
			if value == "" {
				return generatedConfig{}, fmt.Errorf("%s field chat-template must not be empty", context)
			}
			chatTemplate = &value
		}

		for _, ctxSize := range ctxSizes {
			modelID, err := buildModelID(modelPath, ctxSize)
			if err != nil {
				return generatedConfig{}, err
			}
			if _, exists := generatedIDs[modelID]; exists {
				return generatedConfig{}, fmt.Errorf("generated model id is duplicated: %s", modelID)
			}
			generatedIDs[modelID] = struct{}{}

			lines := []string{
				fmt.Sprintf("[%s]", modelID),
				fmt.Sprintf("model = %s", modelPath),
				fmt.Sprintf("ctx-size = %d", ctxSize),
				fmt.Sprintf("n-gpu-layers = %d", nGPULayers),
			}
			if chatTemplate != nil {
				lines = append(lines, fmt.Sprintf("chat-template = %s", *chatTemplate))
			}
			if model.Jinja != nil {
				lines = append(lines, fmt.Sprintf("jinja = %t", *model.Jinja))
			}
			if model.LoadOnStartup != nil {
				lines = append(lines, fmt.Sprintf("load-on-startup = %t", *model.LoadOnStartup))
			}
			generatedSections = append(generatedSections, strings.Join(lines, "\n"))

			rawTokens, err := tokenizeModelName(modelPath)
			if err != nil {
				return generatedConfig{}, err
			}
			generatedEntries = append(generatedEntries, generatedEntry{
				ID:        modelID,
				CtxSize:   ctxSize,
				RawTokens: rawTokens,
			})
		}
	}

	if err := assignDisplayNames(generatedEntries); err != nil {
		return generatedConfig{}, err
	}

	manifestSet := map[string]struct{}{}
	for _, modelPath := range manifestModelPaths {
		manifestSet[modelPath] = struct{}{}
	}

	missingModels := make([]string, 0)
	for _, modelPath := range expectedGGUFs {
		if _, exists := manifestSet[modelPath]; !exists {
			missingModels = append(missingModels, modelPath)
		}
	}
	if len(missingModels) > 0 {
		return generatedConfig{}, fmt.Errorf("manifest is missing model entries for: %s", strings.Join(missingModels, ", "))
	}

	piModels := make([]piModel, 0, len(generatedEntries))
	managedIDs := make([]string, 0, len(generatedEntries))
	for _, entry := range generatedEntries {
		piModels = append(piModels, piModel{ID: entry.ID, Name: entry.DisplayName})
		managedIDs = append(managedIDs, entry.ID)
	}

	return generatedConfig{
		Preset:     strings.Join([]string{"version = 1", "", strings.Join(generatedSections, "\n\n"), ""}, "\n"),
		PIModels:   piModels,
		ManagedIDs: managedIDs,
	}, nil
}

func listExpectedGGUFs(modelDir string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(modelDir, "*.gguf"))
	if err != nil {
		return nil, fmt.Errorf("failed to enumerate .gguf files in %s: %w", modelDir, err)
	}

	resolvedPaths := make([]string, 0, len(matches))
	for _, match := range matches {
		resolvedPath, err := resolveExistingPath(match)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve model path %s: %w", match, err)
		}
		resolvedPaths = append(resolvedPaths, resolvedPath)
	}

	sort.Strings(resolvedPaths)
	return resolvedPaths, nil
}

func loadManifest(path string) (manifestFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return manifestFile{}, fmt.Errorf("failed to read manifest %s: %w", path, err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	var manifest manifestFile
	if err := decoder.Decode(&manifest); err != nil {
		return manifestFile{}, fmt.Errorf("failed to parse YAML manifest %s: %w", path, err)
	}
	var extraDocument any
	if err := decoder.Decode(&extraDocument); err != nil {
		if errors.Is(err, io.EOF) {
			return manifest, nil
		}
		return manifestFile{}, fmt.Errorf("failed to parse YAML manifest %s: %w", path, err)
	}

	return manifestFile{}, fmt.Errorf("manifest %s must contain exactly one YAML document", path)
}
