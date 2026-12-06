package tui

type detailDebounceMsg struct {
	seq int
}

type packageErrMsg struct {
	Bin  string   `json:"bin"`
	Args []string `json:"args"`
	Err  error    `json:"err"`
}

type UnifiedPackagesMsg struct {
	Packages []Package `json:"packages"`
}

type PackageDetailsMsg struct {
	Details []PackageDetails `json:"details"`
}

type PackageInstalledMsg struct {
	Name string `json:"name"`
	Err  error  `json:"err"`
}

type SystemUpgradedMsg struct {
	Err error `json:"err"`
}

type PackageRemovedMsg struct {
	Name string `json:"name"`
	Err  error  `json:"err"`
}

type Package struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Repo        string `json:"repo"` // "core", "extra", "multilib", "aur"
	IsAUR       bool   `json:"is_aur"`
	IsInstalled bool   `json:"is_installed"`
	HasUpdate   bool   `json:"has_update"`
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
