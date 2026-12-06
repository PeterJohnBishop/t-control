package tui

import "strings"

func mapRawToDetails(raw map[string]string) PackageDetails {
	return PackageDetails{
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
}

func parseKeyValueBlock(block string) map[string]string {
	fields := make(map[string]string)
	var lastKey string

	for line := range strings.SplitSeq(block, "\n") {
		if strings.HasPrefix(line, " ") && lastKey != "" {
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

func parseSpaceList(val string) []string {
	if val == "" || val == "None" {
		return []string{}
	}
	return strings.Fields(val)
}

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
