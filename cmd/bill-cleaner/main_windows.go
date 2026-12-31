//go:build !cli

package main

import "os"

func main() {
	if err := runDesktop(os.Args[1:], nil); err != nil {
		notice(0, err.Error(), 0x10)
		os.Exit(1)
	}
}
