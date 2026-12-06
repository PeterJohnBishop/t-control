package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	archLogo   = " " // Nerd Font Arch Linux glyph (U+F303)
	ansiPink   = "\x1b[38;5;212m"
	ansiPurple = "\x1b[38;5;141m"
	ansiBlue   = "\x1b[38;5;39m"
	ansiBold   = "\x1b[1m"
	ansiReset  = "\x1b[0m"
)

const detailDebounceDelay = 120 * time.Millisecond

type FilterMode int

const (
	FilterAll FilterMode = iota
	FilterAUR
	FilterPacman
	FilterInstalled
	FilterUpdates
)

func renderLeftPaneRow(pkg Package, selected bool, width int) string {
	cursor := "  "
	if selected {
		cursor = "> "
	}

	prefix := "  "
	if pkg.IsAUR {
		prefix = ansiBlue + archLogo + ansiReset
	}

	color := ""
	if pkg.HasUpdate {
		color = ansiPurple
	} else if pkg.IsInstalled {
		color = ansiPink
	}

	// Reserve 4 visible runes for cursor (2) + prefix (2)
	maxNameLen := max(8, width-4)
	nameField := truncateRunes(pkg.Name, maxNameLen)
	visibleLen := 4 + utf8.RuneCountInString(nameField)

	coloredName := nameField
	if color != "" {
		coloredName = color + nameField + ansiReset
	}

	styled := cursor + prefix + coloredName
	if visibleLen < width {
		return styled + strings.Repeat(" ", width-visibleLen)
	}
	return styled
}

func (pm PackageManagerModel) renderDetailsLines(width int) []string {
	if pm.SelectedDetails == nil {
		return []string{"Loading package details..."}
	}

	d := pm.SelectedDetails
	valWidth := max(16, width-15)

	var lines []string
	appendWrapped := func(label, value string) {
		wrapped := wrapText(value, valWidth)
		for i, line := range wrapped {
			if i == 0 {
				lines = append(lines, fmt.Sprintf("%s%-14s%s %s", ansiBold, label+":", ansiReset, line))
			} else {
				lines = append(lines, strings.Repeat(" ", 15)+line)
			}
		}
	}

	appendWrapped("Name", d.Name)
	appendWrapped("Version", d.Version)
	appendWrapped("Description", fallbackNone(d.Description))
	appendWrapped("Architecture", fallbackNone(d.Architecture))
	appendWrapped("URL", fallbackNone(d.URL))
	appendWrapped("Licenses", formatSlice(d.Licenses))
	appendWrapped("Groups", formatSlice(d.Groups))
	appendWrapped("Provides", formatSlice(d.Provides))
	appendWrapped("Depends On", formatSlice(d.DependsOn))
	appendWrapped("Required By", formatSlice(d.RequiredBy))
	appendWrapped("Conflicts", formatSlice(d.ConflictsWith))
	appendWrapped("Replaces", formatSlice(d.Replaces))
	appendWrapped("Installed Size", fallbackNone(d.InstalledSize))
	appendWrapped("Packager", fallbackNone(d.Packager))
	appendWrapped("Build Date", fallbackNone(d.BuildDate))
	appendWrapped("Install Date", fallbackNone(d.InstallDate))
	appendWrapped("Install Reason", fallbackNone(d.InstallReason))

	if len(d.OptionalDeps) > 0 {
		lines = append(lines, fmt.Sprintf("%sOptional Deps:%s", ansiBold, ansiReset))
		for _, opt := range d.OptionalDeps {
			for _, wLine := range wrapText("• "+opt, max(16, width-2)) {
				lines = append(lines, "  "+wLine)
			}
		}
	}

	return lines
}

func wrapText(text string, width int) []string {
	if width <= 4 || utf8.RuneCountInString(text) <= width {
		return []string{text}
	}

	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}

	var result []string
	current := words[0]
	for _, word := range words[1:] {
		if utf8.RuneCountInString(current)+1+utf8.RuneCountInString(word) <= width {
			current += " " + word
		} else {
			result = append(result, current)
			current = word
		}
	}
	result = append(result, current)
	return result
}

func fallbackNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "N/A"
	}
	return s
}

func formatSlice(items []string) string {
	if len(items) == 0 {
		return "None"
	}
	return strings.Join(items, ", ")
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if maxLen <= 3 || len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}
