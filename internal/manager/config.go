package manager

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

var ErrHelpRequested = errors.New("help requested")

func UsageText() string {
	return strings.Join([]string{
		"Usage:",
		"  pi-llama-manager --model-dir <dir> --manifest <file> --server-bin <file> --pi-agent-dir <dir>",
		"",
		"Flags:",
		"  --model-dir     path to the GGUF model directory",
		"  --manifest      path to the model manifest YAML file",
		"  --server-bin    path to the llama-server executable",
		"  --pi-agent-dir  path to the PI agent directory",
		"",
	}, "\n")
}

func ParseRuntimeConfig(args []string) (runtimeConfig, error) {
	flags := flag.NewFlagSet("pi-llama-manager", flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	var cfg runtimeConfig
	var piAgentDir string

	flags.StringVar(&cfg.modelDir, "model-dir", "", "path to the GGUF model directory")
	flags.StringVar(&cfg.manifestPath, "manifest", "", "path to the model manifest YAML file")
	flags.StringVar(&cfg.serverBin, "server-bin", "", "path to the llama-server executable")
	flags.StringVar(&piAgentDir, "pi-agent-dir", "", "path to the PI agent directory")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return runtimeConfig{}, ErrHelpRequested
		}
		return runtimeConfig{}, err
	}
	if flags.NArg() != 0 {
		return runtimeConfig{}, fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), ", "))
	}

	required := []struct {
		name  string
		value string
	}{
		{name: "--model-dir", value: cfg.modelDir},
		{name: "--manifest", value: cfg.manifestPath},
		{name: "--server-bin", value: cfg.serverBin},
		{name: "--pi-agent-dir", value: piAgentDir},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return runtimeConfig{}, fmt.Errorf("%s is required", field.name)
		}
	}

	cfg.modelDir = filepath.Clean(cfg.modelDir)
	cfg.manifestPath = filepath.Clean(cfg.manifestPath)
	cfg.serverBin = filepath.Clean(cfg.serverBin)
	cfg.serverDir = filepath.Dir(cfg.serverBin)
	cfg.piAgentDir = filepath.Clean(piAgentDir)
	cfg.piModelsPath = filepath.Join(cfg.piAgentDir, piModelsJSONName)
	cfg.generatedINIPath = filepath.Join(cfg.piAgentDir, generatedININame)
	cfg.managedStatePath = filepath.Join(cfg.piAgentDir, managedStateName)

	return cfg, nil
}
