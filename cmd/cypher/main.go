package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

const version = "0.0.1-dev"

const usage = `Usage: cypher <command> [options]

  watch       Monitor eligible issues and optionally queue verified tasks
  --version   Print the Cypher version
  --help      Show this help

Run cypher watch --help for watch options.`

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
	switch args[0] {
	case "watch":
		return runWatch(args[1:], stdout, stderr)
	case "--help", "-help", "-h":
		if len(args) != 1 {
			return errors.New(usage)
		}
		fmt.Fprintln(stdout, usage)
	case "--version", "-version":
		if len(args) != 1 {
			return errors.New(usage)
		}
		fmt.Fprintln(stdout, "Cypher", version)
	default:
		return errors.New(usage)
	}
	return nil
}
