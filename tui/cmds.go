package tui

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type packageErrMsg struct {
	Bin  string   `json:"bin"`
	Args []string `json:"args"`
	Err  error    `json:"err"`
}

type InstalledPackagesMsg struct {
	Package []Package `json:"package"`
}

type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type PackageDetails struct {
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	Description   string   `json:"description"`
	Architecture  string   `json:"architecture"`
	URL           string   `json:"url"`
	Licenses      []string `json:"licenses"`
	Groups        []string `json:"groups"`
	Provides      []string `json:"provides"`
	DependsOn     []string `json:"depends_on"`
	OptionalDeps  []string `json:"optional_deps"`
	RequiredBy    []string `json:"required_by"`
	OptionalFor   []string `json:"optional_for"`
	ConflictsWith []string `json:"conflicts_with"`
	Replaces      []string `json:"replaces"`
	InstalledSize string   `json:"installed_size"`
	Packager      string   `json:"packager"`
	BuildDate     string   `json:"build_date"`
	InstallDate   string   `json:"install_date"`
	InstallReason string   `json:"install_reason"`
	InstallScript string   `json:"install_script"`
	ValidatedBy   []string `json:"validated_by"`
}

type PackageDetailsMsg struct {
	Details []PackageDetails `json:"details"`
}

// parseKeyValueBlock parses a single pacman/yay -Qi output block into a flat key-value map.
func parseKeyValueBlock(block string) map[string]string {
	fields := make(map[string]string)
	var lastKey string

	for line := range strings.SplitSeq(block, "\n") {
		if strings.HasPrefix(line, " ") && lastKey != "" {
			// Preserve newlines for Optional Deps since each entry has a description
			if lastKey == "Optional Deps" {
				fields[lastKey] += "\n" + strings.TrimSpace(line)
			} else {
				fields[lastKey] += " " + strings.TrimSpace(line)
			}
			continue
		}

		if before, after, ok := strings.Cut(line, ":"); ok {
			key := strings.TrimSpace(before)
			val := strings.TrimSpace(after)
			fields[key] = val
			lastKey = key
		}
	}
	return fields
}

// parseSpaceList splits space-separated fields and converts "None" into an empty slice.
func parseSpaceList(val string) []string {
	if val == "" || val == "None" {
		return []string{}
	}
	return strings.Fields(val)
}

// parseOptionalDeps splits newline-delimited optional dependencies cleanly.
func parseOptionalDeps(val string) []string {
	if val == "" || val == "None" {
		return []string{}
	}
	lines := strings.Split(val, "\n")
	deps := make([]string, 0, len(lines))
	for _, l := range lines {
		if trimmed := strings.TrimSpace(l); trimmed != "" {
			deps = append(deps, trimmed)
		}
	}
	return deps
}

// FetchInstalledPackages runs `<bin> -Q` (with optional extra flags like "-m" for AUR/foreign or "-e" for explicit)
// and returns a slice of PackageSummary structs.
func FetchInstalledPackages(bin string, flags ...string) tea.Cmd {
	return func() tea.Msg {
		args := append([]string{"-Q"}, flags...)
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=C")

		out, err := cmd.Output()
		if err != nil {
			return packageErrMsg{
				Bin:  bin,
				Args: args,
				Err:  err,
			}
		}

		var packages []Package
		scanner := bufio.NewScanner(bytes.NewReader(out))
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) >= 2 {
				packages = append(packages, Package{
					Name:    fields[0],
					Version: fields[1],
				})
			}
		}

		return InstalledPackagesMsg{
			packages,
		}
	}
}

// FetchInstalledPackageDetails runs `<bin> -Qi` for specific packages (or all installed packages if none are passed)
// and returns strongly typed PackageDetails structs.
func FetchInstalledPackageDetails(bin string, pkgNames ...string) tea.Cmd {
	return func() tea.Msg {
		args := append([]string{"-Qi"}, pkgNames...)
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=C")

		out, err := cmd.Output()
		if err != nil {
			return packageErrMsg{
				bin,
				args,
				err,
			}
		}

		blocks := strings.Split(strings.TrimSpace(string(out)), "\n\n")
		results := make([]PackageDetails, 0, len(blocks))

		for _, block := range blocks {
			raw := parseKeyValueBlock(block)
			if len(raw) == 0 {
				continue
			}

			details := PackageDetails{
				Name:          raw["Name"],
				Version:       raw["Version"],
				Description:   raw["Description"],
				Architecture:  raw["Architecture"],
				URL:           raw["URL"],
				Licenses:      parseSpaceList(raw["Licenses"]),
				Groups:        parseSpaceList(raw["Groups"]),
				Provides:      parseSpaceList(raw["Provides"]),
				DependsOn:     parseSpaceList(raw["Depends On"]),
				OptionalDeps:  parseOptionalDeps(raw["Optional Deps"]),
				RequiredBy:    parseSpaceList(raw["Required By"]),
				OptionalFor:   parseSpaceList(raw["Optional For"]),
				ConflictsWith: parseSpaceList(raw["Conflicts With"]),
				Replaces:      parseSpaceList(raw["Replaces"]),
				InstalledSize: raw["Installed Size"],
				Packager:      raw["Packager"],
				BuildDate:     raw["Build Date"],
				InstallDate:   raw["Install Date"],
				InstallReason: raw["Install Reason"],
				InstallScript: raw["Install Script"],
				ValidatedBy:   parseSpaceList(raw["Validated By"]),
			}
			results = append(results, details)
		}

		return PackageDetailsMsg{
			results,
		}
	}
}
