package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/samautomateai/gorobot/internal/runtimeintegrity"
)

func main() {
	path := flag.String("file", "", "local runtime artifact")
	digest := flag.String("sha256", "", "trusted expected SHA-256")
	flag.Parse()
	if *path == "" || *digest == "" {
		fmt.Fprintln(os.Stderr, "file and sha256 are required")
		os.Exit(2)
	}
	file, err := os.Open(*path)
	if err == nil {
		err = runtimeintegrity.Verify(file, *digest)
		file.Close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Artifact digest verified")
}
