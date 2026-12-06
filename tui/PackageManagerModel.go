// Package tui implements the terminal based control surface
package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type PackageManagerModel struct {
	AllPackages       []Package
	InstalledPackages []Package // Active filtered list displayed in the left pane
	SelectedPackage   int
	SelectedDetails   *PackageDetails
	DetailsCache      map[string]PackageDetails
	detailSeq         int
	Loading           bool
	PopupActive       bool
	Mode              FilterMode
	Searching         bool
	SearchQuery       string
	Status            string
	Height            int
	Width             int
	Err               error
}

func NewPackageManagerModel() PackageManagerModel {
	return PackageManagerModel{
		DetailsCache: make(map[string]PackageDetails),
		Loading:      true,
		Mode:         FilterAll,
		Status:       "LOADING REPOS & AUR...",
	}
}

func (pm PackageManagerModel) Init() tea.Cmd {
	return FetchUnifiedPackages()
}

func (pm PackageManagerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case packageErrMsg:
		pm.Err = msg.Err
		pm.Loading = false
		pm.Status = "ERROR"
		return pm, nil

	case UnifiedPackagesMsg:
		pm.Loading = false
		pm.Err = nil
		pm.AllPackages = msg.Packages
		pm.DetailsCache = make(map[string]PackageDetails)
		pm.applyFilter()
		pm.updateStatus()

		if len(pm.InstalledPackages) > 0 {
			return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
		}
		pm.SelectedDetails = nil
		return pm, nil

	case detailDebounceMsg:
		// Ignore ticks from packages we already scrolled past
		if msg.seq != pm.detailSeq || len(pm.InstalledPackages) == 0 {
			return pm, nil
		}
		cur := pm.InstalledPackages[pm.SelectedPackage]
		if cached, ok := pm.DetailsCache[cur.Name]; ok {
			pm.SelectedDetails = &cached
			return pm, nil
		}
		return pm, FetchPackageDetails(cur)

	case PackageDetailsMsg:
		if len(msg.Details) > 0 {
			d := msg.Details[0]
			pm.DetailsCache[d.Name] = d

			// Only update the visible right-hand pane if we are still on this package
			if len(pm.InstalledPackages) > 0 && pm.InstalledPackages[pm.SelectedPackage].Name == d.Name {
				pm.SelectedDetails = &d
			}
		}
		return pm, nil

	case PackageInstalledMsg:
		pm.PopupActive = false
		if msg.Err != nil {
			pm.Status = fmt.Sprintf("INSTALL FAILED: %v", msg.Err)
			return pm, nil
		}
		pm.Loading = true
		pm.Status = fmt.Sprintf("INSTALLED %s — REFRESHING...", msg.Name)
		return pm, FetchUnifiedPackages()

	case SystemUpgradedMsg:
		pm.PopupActive = false
		if msg.Err != nil {
			pm.Status = fmt.Sprintf("SYSTEM UPGRADE FAILED: %v", msg.Err)
			return pm, nil
		}
		pm.Loading = true
		pm.Status = "SYSTEM UPGRADED — REFRESHING..."
		return pm, FetchUnifiedPackages()

	case PackageRemovedMsg:
		pm.PopupActive = false
		if msg.Err != nil {
			pm.Status = fmt.Sprintf("REMOVE FAILED: %v", msg.Err)
			return pm, nil
		}
		pm.Loading = true
		pm.Status = fmt.Sprintf("REMOVED %s — REFRESHING...", msg.Name)
		return pm, FetchUnifiedPackages()

	case tea.WindowSizeMsg:
		pm.Height = msg.Height
		pm.Width = msg.Width
		return pm, nil

	case tea.KeyPressMsg:
		// Ignore background keystrokes while the floating terminal popup is open (except Ctrl+C)
		if pm.PopupActive {
			if msg.String() == "ctrl+c" {
				return pm, tea.Quit
			}
			return pm, nil
		}

		if pm.Searching {
			return pm.handleSearchKey(msg)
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
					return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
				}
			}

		case "up", "k":
			if pm.SelectedPackage > 0 {
				pm.SelectedPackage--
				return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
			}

		case "down", "j":
			if pm.SelectedPackage < len(pm.InstalledPackages)-1 {
				pm.SelectedPackage++
				return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
			}

		case "pgup", "ctrl+u":
			if len(pm.InstalledPackages) > 0 {
				pm.SelectedPackage = max(0, pm.SelectedPackage-15)
				return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
			}

		case "pgdown", "ctrl+d":
			if len(pm.InstalledPackages) > 0 {
				pm.SelectedPackage = min(len(pm.InstalledPackages)-1, pm.SelectedPackage+15)
				return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
			}

		case "enter":
			if len(pm.InstalledPackages) > 0 {
				pkg := pm.InstalledPackages[pm.SelectedPackage]
				if !pkg.IsInstalled || pkg.HasUpdate {
					pm.PopupActive = true
					pm.Status = fmt.Sprintf("INSTALLING %s IN POPUP...", pkg.Name)
					return pm, InstallPackageCmd(pkg.Name)
				}
				pm.Status = fmt.Sprintf("%s is already installed and up to date", pkg.Name)
			}

		case "A":
			return pm.setFilterMode(FilterAll)

		case "a":
			return pm.setFilterMode(FilterAUR)

		case "p":
			return pm.setFilterMode(FilterPacman)

		case "U":
			pm.PopupActive = true
			pm.Status = "RUNNING SYSTEM UPGRADE IN POPUP..."
			return pm, SystemUpgradeCmd()

		case "u":
			if pm.Mode == FilterUpdates {
				return pm.setFilterMode(FilterAll)
			}
			return pm.setFilterMode(FilterUpdates)

		case "i":
			if pm.Mode == FilterInstalled {
				return pm.setFilterMode(FilterAll)
			}
			return pm.setFilterMode(FilterInstalled)

		case "d":
			if len(pm.InstalledPackages) > 0 {
				pkg := pm.InstalledPackages[pm.SelectedPackage]
				if pkg.IsInstalled {
					pm.PopupActive = true
					pm.Status = fmt.Sprintf("REMOVING %s IN POPUP...", pkg.Name)
					return pm, RemovePackageCmd(pkg.Name, false)
				}
				pm.Status = fmt.Sprintf("%s is not installed", pkg.Name)
			}

		case "D":
			if len(pm.InstalledPackages) > 0 {
				pkg := pm.InstalledPackages[pm.SelectedPackage]
				if pkg.IsInstalled {
					pm.PopupActive = true
					pm.Status = fmt.Sprintf("REMOVING %s (+ DEPS) IN POPUP...", pkg.Name)
					return pm, RemovePackageCmd(pkg.Name, true)
				}
				pm.Status = fmt.Sprintf("%s is not installed", pkg.Name)
			}

		case "r":
			pm.Loading = true
			pm.Status = "REFRESHING..."
			return pm, FetchUnifiedPackages()
		}
	}

	return pm, nil
}

func (pm PackageManagerModel) setFilterMode(mode FilterMode) (tea.Model, tea.Cmd) {
	pm.Mode = mode
	pm.applyFilter()
	pm.updateStatus()
	if len(pm.InstalledPackages) > 0 {
		return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
	}
	pm.SelectedDetails = nil
	return pm, nil
}

func (pm PackageManagerModel) handleSearchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return pm, tea.Quit

	case "enter":
		pm.Searching = false
		return pm, nil

	case "esc":
		pm.Searching = false
		if pm.SearchQuery != "" {
			pm.SearchQuery = ""
			pm.applyFilter()
			pm.updateStatus()
			if len(pm.InstalledPackages) > 0 {
				return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
			}
		}
		return pm, nil

	case "backspace":
		if len(pm.SearchQuery) > 0 {
			runes := []rune(pm.SearchQuery)
			pm.SearchQuery = string(runes[:len(runes)-1])
			return pm.onFilterChanged()
		}
		return pm, nil

	case "up":
		if pm.SelectedPackage > 0 {
			pm.SelectedPackage--
			return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
		}
		return pm, nil

	case "down":
		if pm.SelectedPackage < len(pm.InstalledPackages)-1 {
			pm.SelectedPackage++
			return pm, pm.fetchOrCacheDetails(pm.InstalledPackages[pm.SelectedPackage])
		}
		return pm, nil
	}

	if msg.Text != "" {
		pm.SearchQuery += msg.Text
		return pm.onFilterChanged()
	}
	if key := msg.String(); len(key) == 1 {
		pm.SearchQuery += key
		return pm.onFilterChanged()
	}

	return pm, nil
}

func (pm PackageManagerModel) onFilterChanged() (tea.Model, tea.Cmd) {
	prevName := ""
	if pm.SelectedPackage >= 0 && pm.SelectedPackage < len(pm.InstalledPackages) {
		prevName = pm.InstalledPackages[pm.SelectedPackage].Name
	}

	pm.applyFilter()
	pm.updateStatus()

	if len(pm.InstalledPackages) == 0 {
		pm.SelectedDetails = nil
		return pm, nil
	}

	newPkg := pm.InstalledPackages[pm.SelectedPackage]
	if newPkg.Name != prevName {
		return pm, pm.fetchOrCacheDetails(newPkg)
	}
	return pm, nil
}

func (pm *PackageManagerModel) fetchOrCacheDetails(pkg Package) tea.Cmd {
	// Invalidate any pending timer from a previous cursor position
	pm.detailSeq++

	if cached, ok := pm.DetailsCache[pkg.Name]; ok {
		pm.SelectedDetails = &cached
		return nil
	}

	pm.SelectedDetails = nil
	seq := pm.detailSeq
	return tea.Tick(detailDebounceDelay, func(time.Time) tea.Msg {
		return detailDebounceMsg{seq: seq}
	})
}

func (pm *PackageManagerModel) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(pm.SearchQuery))
	filtered := make([]Package, 0, len(pm.AllPackages))

	for _, pkg := range pm.AllPackages {
		switch pm.Mode {
		case FilterAUR:
			if !pkg.IsAUR {
				continue
			}
		case FilterPacman:
			if pkg.IsAUR {
				continue
			}
		case FilterInstalled:
			if !pkg.IsInstalled {
				continue
			}
		case FilterUpdates:
			if !pkg.HasUpdate {
				continue
			}
		}

		if query != "" && !strings.Contains(strings.ToLower(pkg.Name), query) &&
			!strings.Contains(strings.ToLower(pkg.Description), query) {
			continue
		}
		filtered = append(filtered, pkg)
	}

	pm.InstalledPackages = filtered
	if pm.SelectedPackage >= len(pm.InstalledPackages) {
		pm.SelectedPackage = 0
	}
}

func (pm *PackageManagerModel) updateStatus() {
	scope := "[ AUR, PACMAN ]"
	switch pm.Mode {
	case FilterAUR:
		scope = "[ AUR ]"
	case FilterPacman:
		scope = "[ PACMAN ]"
	case FilterInstalled:
		scope = "[ INSTALLED ]"
	case FilterUpdates:
		scope = "[ UPDATE AVAILABLE ]"
	}
	pm.Status = fmt.Sprintf("%s | %d / %d pkgs", scope, len(pm.InstalledPackages), len(pm.AllPackages))
}

func (pm PackageManagerModel) View() tea.View {
	width := max(60, pm.Width)
	height := max(20, pm.Height)
	divider := strings.Repeat("─", width)

	var b strings.Builder

	// Header + Legend
	fmt.Fprintf(&b, "%sSource Repositories%s | %s\n",
		ansiBold, ansiReset, pm.Status)

	// Search bar
	if pm.Searching {
		fmt.Fprintf(&b, "Search: /%s█  (Enter: keep • Esc: clear)\n", pm.SearchQuery)
	} else if pm.SearchQuery != "" {
		fmt.Fprintf(&b, "Search: /%s  (/: edit • Esc: clear)\n", pm.SearchQuery)
	} else {
		b.WriteString("Search: (press '/' to filter packages)\n")
	}

	fmt.Fprintf(&b, "\n%sInstalled%s • %sUpdate Available%s • %s%s%sAUR\n", ansiPink, ansiReset,
		ansiPurple, ansiReset,
		ansiBlue, archLogo, ansiReset)

	b.WriteString(divider + "\n")

	if pm.Err != nil {
		fmt.Fprintf(&b, "\nError: %v\n\nPress 'r' to retry or 'q' to quit.\n", pm.Err)
		v := tea.NewView(b.String())
		v.AltScreen = true
		return v
	}

	if pm.Loading {
		b.WriteString("\nLoading official repositories and AUR index...\n")
		v := tea.NewView(b.String())
		v.AltScreen = true
		return v
	}

	if len(pm.InstalledPackages) == 0 {
		if pm.Mode == FilterUpdates && pm.SearchQuery == "" {
			b.WriteString("\nAll packages are up to date.\n")
		} else {
			fmt.Fprintf(&b, "\nNo packages matching %q.\n", pm.SearchQuery)
		}
		v := tea.NewView(b.String())
		v.AltScreen = true
		return v
	}

	// Side-by-side split: left pane (package names only), right pane (full details)
	// Header/search/legend/dividers/footer consume 5 lines total
	visibleRows := max(8, height-7)

	leftWidth := 34
	if width < 85 {
		leftWidth = width / 3
	}
	rightWidth := max(24, width-leftWidth-3)

	start := 0
	if pm.SelectedPackage >= visibleRows {
		start = pm.SelectedPackage - visibleRows + 1
	}
	end := min(len(pm.InstalledPackages), start+visibleRows)

	detailLines := pm.renderDetailsLines(rightWidth)

	for row := 0; row < visibleRows; row++ {
		pkgIdx := start + row
		var leftCol string
		if pkgIdx < end {
			pkg := pm.InstalledPackages[pkgIdx]
			leftCol = renderLeftPaneRow(pkg, pkgIdx == pm.SelectedPackage, leftWidth)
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
	b.WriteString(divider + "\n")
	b.WriteString("/: search • enter: install • A: all • a: AUR • p: pacman • i: installed • u: updates • U: upgrade • d/D: remove/with-dependencies • r: refresh • q: quit")

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}
