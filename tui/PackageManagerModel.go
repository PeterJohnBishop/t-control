// Package tui implements the terminal based control surface
package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type PackageManagerModel struct {
	Bin               string // "yay" or "pacman"
	AllPackages       []Package
	InstalledPackages []Package
	SelectedPackage   int
	SelectedDetails   *PackageDetails
	Loading           bool
	FilterAUR         bool
	Searching         bool
	SearchQuery       string
	Status            string // e.g. "READY", "LOADING", "DISCONNECTED"
	Height            int
	Width             int
	Err               error
}

func NewPackageManagerModel() PackageManagerModel {
	return PackageManagerModel{
		Bin:     "yay",
		Loading: true,
		Status:  "LOADING",
	}
}

func (pm PackageManagerModel) Init() tea.Cmd {
	bin := pm.Bin
	if bin == "" {
		bin = "yay"
	}
	return FetchInstalledPackages(bin)
}

func (pm PackageManagerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	bin := pm.Bin
	if bin == "" {
		bin = "yay"
	}

	switch msg := msg.(type) {
	case packageErrMsg:
		pm.Err = msg.Err
		pm.Loading = false
		pm.Status = "DISCONNECTED"
		return pm, nil

	case InstalledPackagesMsg:
		pm.Loading = false
		pm.Err = nil
		pm.AllPackages = msg.Package
		pm.applyFilter()
		pm.updateStatus()

		if len(pm.InstalledPackages) > 0 {
			return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
		}
		pm.SelectedDetails = nil
		return pm, nil

	case PackageDetailsMsg:
		if len(msg.Details) > 0 {
			pm.SelectedDetails = &msg.Details[0]
		}
		return pm, nil

	case tea.WindowSizeMsg:
		pm.Height = msg.Height
		pm.Width = msg.Width
		return pm, nil

	case tea.KeyPressMsg:
		// Handle keystrokes when typing in the search bar
		if pm.Searching {
			return pm.handleSearchKey(msg, bin)
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return pm, tea.Quit

		case "/":
			pm.Searching = true
			return pm, nil

		case "esc":
			if pm.SearchQuery != "" {
				pm.SearchQuery = ""
				pm.applyFilter()
				pm.updateStatus()
				if len(pm.InstalledPackages) > 0 {
					return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
				}
			}

		case "up", "k":
			if pm.SelectedPackage > 0 {
				pm.SelectedPackage--
				return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
			}

		case "down", "j":
			if pm.SelectedPackage < len(pm.InstalledPackages)-1 {
				pm.SelectedPackage++
				return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
			}

		case "pgup", "ctrl+u":
			if len(pm.InstalledPackages) > 0 {
				pm.SelectedPackage = max(0, pm.SelectedPackage-10)
				return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
			}

		case "pgdown", "ctrl+d":
			if len(pm.InstalledPackages) > 0 {
				pm.SelectedPackage = min(len(pm.InstalledPackages)-1, pm.SelectedPackage+10)
				return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
			}

		case "m":
			// Toggle between all installed packages (-Q) and AUR/foreign packages (-Qm)
			pm.FilterAUR = !pm.FilterAUR
			pm.Loading = true
			pm.SelectedDetails = nil
			pm.Status = "LOADING"
			if pm.FilterAUR {
				return pm, FetchInstalledPackages(bin, "-m")
			}
			return pm, FetchInstalledPackages(bin)

		case "r":
			// Refresh current view
			pm.Loading = true
			pm.Status = "REFRESHING"
			if pm.FilterAUR {
				return pm, FetchInstalledPackages(bin, "-m")
			}
			return pm, FetchInstalledPackages(bin)
		}
	}

	return pm, nil
}

func (pm PackageManagerModel) handleSearchKey(msg tea.KeyPressMsg, bin string) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return pm, tea.Quit

	case "enter":
		// Lock in current filter and return to normal navigation
		pm.Searching = false
		return pm, nil

	case "esc":
		// Cancel search and clear filter
		pm.Searching = false
		if pm.SearchQuery != "" {
			pm.SearchQuery = ""
			pm.applyFilter()
			pm.updateStatus()
			if len(pm.InstalledPackages) > 0 {
				return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
			}
		}
		return pm, nil

	case "backspace":
		if len(pm.SearchQuery) > 0 {
			// Remove last rune safely for UTF-8
			runes := []rune(pm.SearchQuery)
			pm.SearchQuery = string(runes[:len(runes)-1])
			return pm.onFilterChanged(bin)
		}
		return pm, nil

	case "up":
		if pm.SelectedPackage > 0 {
			pm.SelectedPackage--
			return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
		}
		return pm, nil

	case "down":
		if pm.SelectedPackage < len(pm.InstalledPackages)-1 {
			pm.SelectedPackage++
			return pm, FetchInstalledPackageDetails(bin, pm.InstalledPackages[pm.SelectedPackage].Name)
		}
		return pm, nil
	}

	// Append typed character(s)
	if msg.Text != "" {
		pm.SearchQuery += msg.Text
		return pm.onFilterChanged(bin)
	}
	if key := msg.String(); len(key) == 1 {
		pm.SearchQuery += key
		return pm.onFilterChanged(bin)
	}

	return pm, nil
}

func (pm PackageManagerModel) onFilterChanged(bin string) (tea.Model, tea.Cmd) {
	prevSelectedName := ""
	if pm.SelectedPackage >= 0 && pm.SelectedPackage < len(pm.InstalledPackages) {
		prevSelectedName = pm.InstalledPackages[pm.SelectedPackage].Name
	}

	pm.applyFilter()
	pm.updateStatus()

	if len(pm.InstalledPackages) == 0 {
		pm.SelectedDetails = nil
		return pm, nil
	}

	newSelectedName := pm.InstalledPackages[pm.SelectedPackage].Name
	if newSelectedName != prevSelectedName {
		pm.SelectedDetails = nil
		return pm, FetchInstalledPackageDetails(bin, newSelectedName)
	}

	return pm, nil
}

func (pm *PackageManagerModel) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(pm.SearchQuery))
	if query == "" {
		pm.InstalledPackages = pm.AllPackages
		if pm.SelectedPackage >= len(pm.InstalledPackages) {
			pm.SelectedPackage = 0
		}
		return
	}

	filtered := make([]Package, 0, len(pm.AllPackages))
	for _, pkg := range pm.AllPackages {
		if strings.Contains(strings.ToLower(pkg.Name), query) {
			filtered = append(filtered, pkg)
		}
	}
	pm.InstalledPackages = filtered
	pm.SelectedPackage = 0
}

func (pm *PackageManagerModel) updateStatus() {
	if pm.SearchQuery != "" {
		pm.Status = fmt.Sprintf("FILTERED (%d/%d)", len(pm.InstalledPackages), len(pm.AllPackages))
	} else {
		pm.Status = fmt.Sprintf("READY (%d packages)", len(pm.AllPackages))
	}
}

func (pm PackageManagerModel) View() tea.View {
	var b strings.Builder

	// Header
	scope := "ALL INSTALLED"
	if pm.FilterAUR {
		scope = "AUR / FOREIGN (-Qm)"
	}
	fmt.Fprintf(&b, "Package Control Surface [%s] | Status: %s\n", scope, pm.Status)

	// Search bar row
	if pm.Searching {
		fmt.Fprintf(&b, "Filter: /%s█  (Enter: keep • Esc: clear)\n", pm.SearchQuery)
	} else if pm.SearchQuery != "" {
		fmt.Fprintf(&b, "Filter: /%s  (/: edit • Esc: clear)\n", pm.SearchQuery)
	} else {
		b.WriteString("Filter: (press '/' to search)\n")
	}

	b.WriteString(strings.Repeat("─", max(40, pm.Width)) + "\n")

	if pm.Err != nil {
		fmt.Fprintf(&b, "\nError: %v\n\nPress 'r' to retry or 'q' to quit.\n", pm.Err)
		v := tea.NewView(b.String())
		v.AltScreen = true
		return v
	}

	if pm.Loading {
		b.WriteString("\nQuerying package database...\n")
		v := tea.NewView(b.String())
		v.AltScreen = true
		return v
	}

	if len(pm.InstalledPackages) == 0 {
		fmt.Fprintf(&b, "\nNo packages matching %q.\n", pm.SearchQuery)
		v := tea.NewView(b.String())
		v.AltScreen = true
		return v
	}

	// Calculate visible rows for the scrollable list (account for 6 header/footer lines)
	visibleRows := pm.Height - 6
	if visibleRows < 5 {
		visibleRows = 15
	}

	start := 0
	if pm.SelectedPackage >= visibleRows {
		start = pm.SelectedPackage - visibleRows + 1
	}
	end := min(len(pm.InstalledPackages), start+visibleRows)

	// Split layout: left column (package list), right column (details)
	leftWidth := 42
	if pm.Width > 0 && pm.Width < 90 {
		leftWidth = pm.Width / 2
	}

	detailLines := pm.renderDetailsLines()

	for row := 0; row < visibleRows; row++ {
		pkgIdx := start + row
		var leftCol string
		if pkgIdx < end {
			pkg := pm.InstalledPackages[pkgIdx]
			cursor := "  "
			if pkgIdx == pm.SelectedPackage {
				cursor = "> "
			}
			entry := fmt.Sprintf("%s%-24s %s", cursor, truncate(pkg.Name, 24), truncate(pkg.Version, 12))
			leftCol = padRight(entry, leftWidth)
		} else {
			leftCol = strings.Repeat(" ", leftWidth)
		}

		var rightCol string
		if row < len(detailLines) {
			rightCol = detailLines[row]
		}

		fmt.Fprintf(&b, "%s │ %s\n", leftCol, rightCol)
	}

	// Footer
	b.WriteString(strings.Repeat("─", max(40, pm.Width)) + "\n")
	b.WriteString("/: search • ↑/↓ j/k: navigate • m: toggle AUR/All • r: refresh • q: quit")

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func (pm PackageManagerModel) renderDetailsLines() []string {
	if pm.SelectedDetails == nil {
		return []string{"Loading package details..."}
	}

	d := pm.SelectedDetails
	lines := []string{
		fmt.Sprintf("Name:         %s", d.Name),
		fmt.Sprintf("Version:      %s", d.Version),
		fmt.Sprintf("Description:  %s", d.Description),
		fmt.Sprintf("Architecture: %s", d.Architecture),
		fmt.Sprintf("URL:          %s", d.URL),
		fmt.Sprintf("Licenses:     %s", strings.Join(d.Licenses, ", ")),
		fmt.Sprintf("Size:         %s", d.InstalledSize),
		fmt.Sprintf("Install Date: %s", d.InstallDate),
		fmt.Sprintf("Reason:       %s", d.InstallReason),
		fmt.Sprintf("Depends On:   %s", formatSlice(d.DependsOn)),
		fmt.Sprintf("Required By:  %s", formatSlice(d.RequiredBy)),
	}

	if len(d.OptionalDeps) > 0 {
		lines = append(lines, "Optional Deps:")
		for _, opt := range d.OptionalDeps {
			lines = append(lines, "  • "+opt)
		}
	}

	return lines
}

func formatSlice(items []string) string {
	if len(items) == 0 {
		return "None"
	}
	return strings.Join(items, ", ")
}

func truncate(s string, maxLen int) string {
	if maxLen <= 3 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func padRight(s string, width int) string {
	if len(s) >= width {
		return s[:width]
	}
	return s + strings.Repeat(" ", width-len(s))
}
