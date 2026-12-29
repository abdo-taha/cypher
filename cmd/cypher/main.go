package main

import (
	"flag"
	"fmt"
)

const version = "0.0.1-dev"

func main() {
	showVersion := flag.Bool("version", false, "print the Cypher version")
	flag.Parse()

	if *showVersion {
		printVersion()
		return
	}

	flag.Usage()
}

func printVersion() {
	fmt.Println("Cypher", version)
}
