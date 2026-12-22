package main

import (
	"context"
	"fmt"
	"os"

	"github.com/kelos-dev/kelos/internal/results"
)

func main() {
	store, _, err := results.NewGCS()
	if err == nil {
		err = results.Retrieve(context.Background(), store, os.Args[1:], os.Stdout)
	} else if len(os.Args) > 2 {
		err = fmt.Errorf("results %q: %w", os.Args[2], err)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kelos-results:", err)
		os.Exit(1)
	}
}
