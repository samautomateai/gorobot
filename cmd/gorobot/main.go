package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("GoRobot 0.0.1-dev (RF target 7.5.1)")
		return
	}
	fmt.Fprintln(os.Stderr, "Native execution not implemented; use --version")
	os.Exit(2)
}
