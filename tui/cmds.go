package tui

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// FetchUnifiedPackages merges official repo packages, AUR packages,
// installed status, and pending updates without version backfilling overhead.
func FetchUnifiedPackages() tea.Cmd {
	return func() tea.Msg {
		// 1. Collect pending updates (`yay -Qu`)
		updates := make(map[string]bool)
		upCmd := exec.Command("yay", "-Qu")
		upCmd.Env = append(os.Environ(), "LC_ALL=C")
		if upOut, err := upCmd.Output(); err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(upOut))
			for scanner.Scan() {
				fields := strings.Fields(scanner.Text())
				if len(fields) >= 1 {
					updates[fields[0]] = true
				}
			}
		}

		// 2. Collect all installed packages (`pacman -Qq`)
		installedSet := make(map[string]bool)
		qqCmd := exec.Command("pacman", "-Qq")
		qqCmd.Env = append(os.Environ(), "LC_ALL=C")
		if qqOut, err := qqCmd.Output(); err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(qqOut))
			for scanner.Scan() {
				if name := strings.TrimSpace(scanner.Text()); name != "" {
					installedSet[name] = true
				}
			}
		}

		// 3. Collect installed package descriptions (`expac -Q "%n\t%d"`) for search filtering
		localDesc := make(map[string]string)
		expacQ := exec.Command("expac", "-Q", "%n\t%d")
		expacQ.Env = append(os.Environ(), "LC_ALL=C")
		if eqOut, err := expacQ.Output(); err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(eqOut))
			for scanner.Scan() {
				if name, desc, ok := strings.Cut(scanner.Text(), "\t"); ok {
					localDesc[name] = desc
				}
			}
		}

		var packages []Package
		seen := make(map[string]bool)

		// 4. Collect official repo packages (`expac -S "%r\t%n\t%d"`)
		expacS := exec.Command("expac", "-S", "%r\t%n\t%d")
		expacS.Env = append(os.Environ(), "LC_ALL=C")
		if esOut, err := expacS.Output(); err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(esOut))
			for scanner.Scan() {
				parts := strings.SplitN(scanner.Text(), "\t", 3)
				if len(parts) < 3 {
					continue
				}
				repo, name, desc := parts[0], parts[1], parts[2]
				if seen[name] {
					continue
				}
				packages = append(packages, Package{
					Name:        name,
					Description: desc,
					Repo:        repo,
					IsAUR:       false,
					IsInstalled: installedSet[name],
					HasUpdate:   updates[name],
				})
				seen[name] = true
			}
		} else {
			// Fallback to `pacman -Slq` if expac is unavailable
			slCmd := exec.Command("pacman", "-Slq")
			slCmd.Env = append(os.Environ(), "LC_ALL=C")
			slOut, slErr := slCmd.Output()
			if slErr != nil {
				return packageErrMsg{Bin: "pacman", Args: []string{"-Slq"}, Err: slErr}
			}
			scanner := bufio.NewScanner(bytes.NewReader(slOut))
			for scanner.Scan() {
				name := strings.TrimSpace(scanner.Text())
				if name == "" || seen[name] {
					continue
				}
				packages = append(packages, Package{
					Name:        name,
					Description: localDesc[name],
					Repo:        "repo",
					IsAUR:       false,
					IsInstalled: installedSet[name],
					HasUpdate:   updates[name],
				})
				seen[name] = true
			}
		}

		// 5. Collect AUR package names (`yay -Slqa`)
		aurCmd := exec.Command("yay", "-Slqa")
		aurCmd.Env = append(os.Environ(), "LC_ALL=C")
		if aurOut, err := aurCmd.Output(); err == nil {
			aurScanner := bufio.NewScanner(bytes.NewReader(aurOut))
			for aurScanner.Scan() {
				name := strings.TrimSpace(aurScanner.Text())
				if name == "" || seen[name] {
					continue
				}
				packages = append(packages, Package{
					Name:        name,
					Description: localDesc[name],
					Repo:        "aur",
					IsAUR:       true,
					IsInstalled: installedSet[name],
					HasUpdate:   updates[name],
				})
				seen[name] = true
			}
		}

		return UnifiedPackagesMsg{Packages: packages}
	}
}

// FetchPackageDetails queries `-Qi` if installed, or `-Si` if not yet installed.
func FetchPackageDetails(pkg Package) tea.Cmd {
	return func() tea.Msg {
		flag := "-Si"
		if pkg.IsInstalled {
			flag = "-Qi"
		}
		bin := "pacman"
		if pkg.IsAUR {
			bin = "yay"
		}

		args := []string{flag, pkg.Name}
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=C")

		out, err := cmd.Output()
		if err != nil {
			return packageErrMsg{Bin: bin, Args: args, Err: err}
		}

		blocks := strings.Split(strings.TrimSpace(string(out)), "\n\n")
		results := make([]PackageDetails, 0, len(blocks))

		for _, block := range blocks {
			raw := parseKeyValueBlock(block)
			if len(raw) == 0 {
				continue
			}
			results = append(results, mapRawToDetails(raw))
		}

		return PackageDetailsMsg{Details: results}
	}
}

// runInTerminalPopup spawns a floating Ghostty terminal window running the given yay arguments,
// waits for the window to close, and returns any resulting error.
func runInTerminalPopup(title string, yayArgs ...string) error {
	shellCmd := `yay "$@"; status=$?; if [ $status -ne 0 ]; then echo ""; read -p "Command failed (exit $status). Press Enter to close..."; fi; exit $status`

	args := append([]string{
		"--class=tui-popup",
		"--title=" + title,
		"-e",
		"sh", "-c", shellCmd, "--",
	}, yayArgs...)

	cmd := exec.Command("ghostty", args...)
	return cmd.Run()
}

// InstallPackageCmd opens a floating terminal popup to run `yay -S <pkg>`.
func InstallPackageCmd(pkgName string) tea.Cmd {
	return func() tea.Msg {
		err := runInTerminalPopup("Install "+pkgName, "-S", pkgName)
		return PackageInstalledMsg{
			Name: pkgName,
			Err:  err,
		}
	}
}

// SystemUpgradeCmd opens a floating terminal popup to run `yay -Syu`.
func SystemUpgradeCmd() tea.Cmd {
	return func() tea.Msg {
		err := runInTerminalPopup("System Upgrade", "-Syu")
		return SystemUpgradedMsg{
			Err: err,
		}
	}
}

// RemovePackageCmd opens a floating terminal popup to run `yay -R` or `yay -Rns`.
func RemovePackageCmd(pkgName string, withDeps bool) tea.Cmd {
	flag := "-R"
	if withDeps {
		flag = "-Rns"
	}
	return func() tea.Msg {
		err := runInTerminalPopup("Remove "+pkgName, flag, pkgName)
		return PackageRemovedMsg{
			Name: pkgName,
			Err:  err,
		}
	}
}
