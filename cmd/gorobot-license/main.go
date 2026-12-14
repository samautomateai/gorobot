package main

import (
	"fmt"
	"os"
	"strings"
)

func verify(raw []byte) error {
	s := string(raw)
	for _, marker := range []string{"Apache License", "Version 2.0, January 2004", "1. Definitions.", "2. Grant of Copyright License.", "3. Grant of Patent License.", "4. Redistribution.", "5. Submission of Contributions.", "6. Trademarks.", "7. Disclaimer of Warranty.", "8. Limitation of Liability.", "9. Accepting Warranty or Additional Liability.", "END OF TERMS AND CONDITIONS"} {
		if !strings.Contains(s, marker) {
			return fmt.Errorf("missing licence section: %s", marker)
		}
	}
	return nil
}

func run(path string) error {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = verify(raw)
	}
	return err
}

func main() {
	if err := run("LICENSE"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Apache-2.0 licence section check passed")
}
