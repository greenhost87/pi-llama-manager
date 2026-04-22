package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/greenhost87/pi-llama-manager/internal/manager"
)

func main() {
	cfg, err := manager.ParseRuntimeConfig(os.Args[1:])
	if err != nil {
		if errors.Is(err, manager.ErrHelpRequested) {
			fmt.Fprint(os.Stdout, manager.UsageText())
			return
		}

		fmt.Fprintf(os.Stderr, "ERROR: %s\n\n%s", err, manager.UsageText())
		os.Exit(1)
	}

	if err := manager.Run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		os.Exit(1)
	}
}
