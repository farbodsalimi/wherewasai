package main

import (
	"fmt"
	"os"

	"github.com/farbodsalimi/wherewasai/internal/wherewasai"
)

func main() {
	if err := wherewasai.Run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
