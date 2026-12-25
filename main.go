// gazetea is a feed reader for the terminal, with pictures.
package main

import (
	"fmt"
	"os"

	"github.com/kyrenaios/gazetea/internal/cli"
)

func main() {
	if err := cli.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "gazetea:", err)
		os.Exit(1)
	}
}
