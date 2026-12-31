package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

const version = "0.0.1-dev"

const usage = `Usage: cypher [command]

  watch [--config PATH]  Monitor eligible GitHub issues (default: cypher.yaml)
  --version              Print the Cypher version
  --help                 Show this help`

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
	if len(args) != 1 && args[0] != "watch" {
		return errors.New(usage)
	}
	switch args[0] {
	case "--help", "-help", "-h":
		fmt.Fprintln(stdout, usage)
	case "--version", "-version":
		fmt.Fprintln(stdout, "Cypher", version)
	case "watch":
		flags := flag.NewFlagSet("watch", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		path := flags.String("config", "cypher.yaml", "path to the YAML configuration file")
		if err := flags.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, usage)
			return nil
		} else if err != nil {
			return err
		}
		if flags.NArg() != 0 || *path == "" {
			return errors.New(usage)
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err := watch(ctx, *path, stdout, stderr)
		if ctx.Err() != nil && errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	default:
		return errors.New(usage)
	}
	return nil
}
