package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

const version = "0.0.1-dev"

const usage = `Usage: cypher [command]

  watch       Monitor eligible GitHub issues using cypher.yaml
  --version   Print the Cypher version
  --help      Show this help`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintln(stdout, usage)
		return nil
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "--help", "-help", "-h":
		fmt.Fprintln(stdout, usage)
	case "--version", "-version":
		fmt.Fprintln(stdout, "Cypher", version)
	case "watch":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err := watch(ctx, "cypher.yaml", stdout, stderr)
		if ctx.Err() != nil && errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	default:
		return errors.New(usage)
	}
	return nil
}
