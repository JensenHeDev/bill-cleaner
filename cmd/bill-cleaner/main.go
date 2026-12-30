package main

import (
	"fmt"
	"os"
)

const version = "0.1.0-dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("bill-cleaner %s\n", version)
		return
	}
	fmt.Println("bill-cleaner: local-first personal bill parser & deduplicator (use --version)")
}
