# pi-llama-manager

`pi-llama-manager` validates a GGUF manifest, updates the PI agent model registry, generates a `llama.cpp` preset, and then `exec`s `llama-server` with that generated preset.

The project does not assume any machine-specific runtime layout. Every runtime path is passed explicitly on the command line.

## Requirements

- Go 1.26
- macOS
- a directory with local `.gguf` files
- a `llama.cpp` build that includes `llama-server`
- a PI agent directory that already contains `models.json`

## Build

```sh
go build -o ./pi-llama-manager ./cmd/pi-llama-manager
```

## Run

After building the binary, run it through `scripts/run.sh` with four required arguments:

```sh
./scripts/run.sh \
  /path/to/models \
  /absolute/path/to/pi-llama-manager/pi-llama-models.yaml \
  /path/to/llama.cpp/llama-server \
  /path/to/pi-agent
```

Argument order is fixed:

1. model directory
2. manifest path
3. `llama-server` binary path
4. PI agent directory path

If macOS quarantines the runtime, clear it before starting:

```sh
xattr -dr com.apple.quarantine /path/to/llama.cpp
```

## Manifest

Check [pi-llama-models.yaml](pi-llama-models.yaml). Every `.gguf` file present directly in `--model-dir` must be declared under `models`; undeclared `.gguf` files make validation fail, and `ctx-size` is always a list.

Only top-level `.gguf` files are supported. `pi-llama-manager` scans `--model-dir/*.gguf` and does not recurse into subdirectories. Manifest entries must therefore point to files that live directly inside `--model-dir`.

```yaml
models:
  - model: Qwen3-Coder-30B-A3B-Instruct-1M-Q4_K_M.gguf
    ctx-size: [32768, 65536]
```

From this entry `pi-llama-manager` generates the model names `Qwen3 Coder 30B 32k` and `Qwen3 Coder 30B 64k`.

## Behavior

- requires every `.gguf` in `--model-dir` to be declared in `--manifest`
- scans only top-level `*.gguf` files directly inside `--model-dir`
- does not support nested model paths under `--model-dir`
- updates `models.json` inside `--pi-agent-dir`
- writes `llama-router.generated.ini` inside `--pi-agent-dir`
- writes `llama-router.managed.json` inside `--pi-agent-dir`
- executes `llama-server` on `http://127.0.0.1:8080`
- does not support hot reload; to apply a different manifest or model directory, stop the current server and run `pi-llama-manager` again with the new paths

## Source Layout

- `cmd/pi-llama-manager` contains the CLI entrypoint
- `internal/manager` contains manifest validation, PI config updates, and `llama-server` startup

## Module

- Go module path: `github.com/greenhost87/pi-llama-manager`
