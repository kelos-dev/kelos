package main

import (
	"context"
	"fmt"
	"os"

	"github.com/kelos-dev/kelos/internal/capture"
	"github.com/kelos-dev/kelos/internal/results"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "publish" {
		if err := publish(); err != nil {
			fmt.Fprintln(os.Stderr, "kelos-capture: publish:", err)
			os.Exit(1)
		}
		return
	}
	os.Exit(capture.Run())
}

func publish() error {
	store, key, err := results.NewGCS()
	if err != nil {
		return err
	}

	data, err := os.ReadFile(os.Getenv(results.ReceiptEnv))
	if err != nil {
		return err
	}
	receipt, err := results.ParseReceipt(string(data), os.Getenv(results.TaskUIDEnv))
	if err != nil {
		return err
	}

	if err := results.Publish(context.Background(), store, key, os.Getenv(results.DirectoryEnv)); err != nil {
		return err
	}
	receipt.Key = key
	return receipt.Write()
}
