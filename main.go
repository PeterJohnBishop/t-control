package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/peterjohnbishop/t-control/tui"
)

func main() {
	m := tui.NewPackageManagerModel()
	p := tea.NewProgram(m)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}
