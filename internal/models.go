package internal

import "time"

// PluginConfig holds runtime settings loaded from Kandev config/secrets with defaults.
type PluginConfig struct {
	GiteaToken             string `json:"-"`
	GiteaBaseURL           string `json:"gitea_base_url"`
	GiteaOrg               string `json:"gitea_org"`
	CatalogDevURL          string `json:"catalog_dev_url"`
	CatalogTestURL         string `json:"catalog_test_url"`
	CatalogProdURL         string `json:"catalog_prod_url"`
	CoreTestnetURL         string `json:"core_testnet_url"`
	CoreProdURL            string `json:"core_prod_url"`
	GitHubRepo             string `json:"github_repo"`
	GitHubToken            string `json:"-"`
	ExtraRepos             string `json:"extra_repos"`
	PrometheusTextfilePath string `json:"prometheus_textfile_path"`
	PollIntervalSeconds    int    `json:"poll_interval_seconds"`
	HasGiteaToken          bool   `json:"has_gitea_token"`
}

// DefaultConfig returns sensible defaults for the Coopenomics / BLAGODEV contour.
func DefaultConfig() PluginConfig {
	return PluginConfig{
		GiteaBaseURL:           "https://git.coopenomics.world",
		GiteaOrg:               "C9S",
		CatalogDevURL:          "https://catalog-dev.blago.coop",
		CatalogTestURL:         "https://catalog-test.blago.coop",
		CatalogProdURL:         "https://catalog.blago.coop",
		CoreTestnetURL:         "https://testnet.coopenomics.world",
		CoreProdURL:            "https://лк.цифровой-кооператив.рф",
		GitHubRepo:             "coopenomics/mono",
		ExtraRepos:             "C9S/parser2, C9S/provider, C9S/apps-catalog, https://github.com/coopenomics/kandev-plugin-blago, https://github.com/coopenomics/kandev-plugin-releases",
		PrometheusTextfilePath: "/var/lib/node_exporter/textfile_collector/blago_releases.prom",
		PollIntervalSeconds:    180,
	}
}

// CellColor represents the visual traffic-light state of a contour cell.
type CellColor string

const (
	ColorGreen  CellColor = "green"
	ColorYellow CellColor = "yellow"
	ColorRed    CellColor = "red"
	ColorBlue   CellColor = "blue"
	ColorGray   CellColor = "gray"
)

// NpmDistTags captures the latest and dev dist-tags of @coopenomics/extension-sdk.
type NpmDistTags struct {
	Latest string `json:"latest"`
	Dev    string `json:"dev"`
	Error  string `json:"error,omitempty"`
}

// ShowcaseItem mirrors GET /v1/showcase items from apps-catalog.
type ShowcaseItem struct {
	PackageID         string   `json:"package_id"`
	Publisher         string   `json:"publisher"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	Icon              string   `json:"icon"`
	IconURL           string   `json:"icon_url"`
	Images            []string `json:"images"`
	ActiveVersion     string   `json:"active_version"`
	ActivatedAt       string   `json:"activated_at"`
	ModerationPending string   `json:"moderation_pending"`
}

// CatalogProbeStatus reports health and showcase availability of one catalog contour.
type CatalogProbeStatus struct {
	Contour   string `json:"contour"`
	URL       string `json:"url"`
	Status    string `json:"status"` // ok | endpoint_missing | unreachable
	ItemCount int    `json:"item_count"`
	Error     string `json:"error,omitempty"`
}

// CIRunInfo captures the latest release/gate workflow run for a branch.
type CIRunInfo struct {
	Workflow  string `json:"workflow"`
	Status    string `json:"status"` // success | failure | running | waiting | cancelled | unknown
	RunNumber int64  `json:"run_number,omitempty"`
	HeadSHA   string `json:"head_sha,omitempty"`
	Title     string `json:"title,omitempty"`
	URL       string `json:"url,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// ContourState holds complete factual + evaluated state for one contour (dev/testnet/prod).
type ContourState struct {
	Contour           string     `json:"contour"` // dev | testnet | prod
	Branch            string     `json:"branch"`
	GitVersion        string     `json:"git_version,omitempty"`
	GitSHA            string     `json:"git_sha,omitempty"`
	GitCommitMessage  string     `json:"git_commit_message,omitempty"`
	GitCommitAt       string     `json:"git_commit_at,omitempty"`
	CatalogVersion    string     `json:"catalog_version,omitempty"`
	CatalogUpdatedAt  string     `json:"catalog_updated_at,omitempty"`
	LiveVersion       string     `json:"live_version,omitempty"`
	LiveError         string     `json:"live_error,omitempty"`
	ModerationPending string     `json:"moderation_pending,omitempty"`
	LatestCI          *CIRunInfo `json:"latest_ci,omitempty"`
	Color             CellColor  `json:"color"`
	Reason            string     `json:"reason"`
	DriftDetected     bool       `json:"drift_detected"`
	DriftSince        string     `json:"drift_since,omitempty"`
	DriftMinutes      int        `json:"drift_minutes,omitempty"`
}

// Blocker describes an explicit blocking condition (waiting for core, moderation, CI, legal version, etc.).
type Blocker struct {
	Kind     string `json:"kind"`     // dev_sdk_waiting_core | dev_sdk_blocked_main | ci_failed | catalog_drift | moderation_pending | blackbox_pending | core_deploy_drift | core_waiting_apps | legal_version_mismatch | legal_component_closed | legal_version_unset | legal_version_ambiguous
	Severity string `json:"severity"` // critical | warning | info
	Contour  string `json:"contour,omitempty"`
	Label    string `json:"label"`
	Details  string `json:"details"`
	URL      string `json:"url,omitempty"`
}

// LegalVersionCheck captures the result of Blagorost's public read-only
// capitalVerifyRepositoryReleaseVersion query for a component.
type LegalVersionCheck struct {
	OK              bool   `json:"ok"`
	Code            string `json:"code"` // OK | VERSION_MISMATCH | COMPONENT_CLOSED | LEGAL_VERSION_UNSET | COMPONENT_NOT_FOUND | AMBIGUOUS_ACTIVE_COMPONENTS | VERSIONING_DISABLED
	LegalVersion    string `json:"legal_version,omitempty"`
	ReleaseVersion  string `json:"release_version,omitempty"`
	ComponentID     int    `json:"component_id,omitempty"`
	ComponentTitle  string `json:"component_title,omitempty"`
	ComponentStatus string `json:"component_status,omitempty"`
	Message         string `json:"message,omitempty"`
}

// DevSDKDependency represents a mono -dev dependency found in an app's package.json.
type DevSDKDependency struct {
	Branch  string `json:"branch"`
	File    string `json:"file"`
	Package string `json:"package"`
	Version string `json:"version"`
}

// ComponentRelease is one row in the release matrix (mono core, catalog app, or service/plugin).
type ComponentRelease struct {
	ID            string             `json:"id"`   // "mono", "@voskhod/chatcoop", or "C9S/parser2"
	Kind          string             `json:"kind"` // "core" | "app" | "service"
	Slug          string             `json:"slug"` // "mono" or "chatcoop"
	RepoName      string             `json:"repo_name"`
	RepoURL       string             `json:"repo_url"`
	Title         string             `json:"title"`
	Description   string             `json:"description,omitempty"`
	Icon          string             `json:"icon,omitempty"`
	Publisher     string             `json:"publisher,omitempty"`
	Dev           ContourState       `json:"dev"`
	Testnet       ContourState       `json:"testnet"`
	Prod          ContourState       `json:"prod"`
	HotfixBranch  string             `json:"hotfix_branch,omitempty"`
	DevSDKDeps    []DevSDKDependency `json:"dev_sdk_deps,omitempty"`
	BlackboxGate  *CIRunInfo         `json:"blackbox_gate,omitempty"`
	LegalVersion  *LegalVersionCheck `json:"legal_version,omitempty"`
	Blockers      []Blocker          `json:"blockers,omitempty"`
	OverallColor  CellColor          `json:"overall_color"`
	NeedsAction   bool               `json:"needs_action"`
	SummaryBrief  string             `json:"summary_brief"`
}

// MatrixSummary holds top-level counts for dashboard header and nav badge.
type MatrixSummary struct {
	Total       int `json:"total"`
	RedCount    int `json:"red_count"`
	YellowCount int `json:"yellow_count"`
	GreenCount  int `json:"green_count"`
	BlueCount   int `json:"blue_count"`
	BlockedCount int `json:"blocked_count"`
}

// ReleaseMatrix is the complete snapshot rendered by /releases and returned to MCP agents.
type ReleaseMatrix struct {
	GeneratedAt   time.Time            `json:"generated_at"`
	PollDurationMs int64               `json:"poll_duration_ms"`
	Npm           NpmDistTags          `json:"npm"`
	Catalogs      []CatalogProbeStatus `json:"catalogs"`
	Core          ComponentRelease     `json:"core"`
	Apps          []ComponentRelease   `json:"apps"`
	Summary       MatrixSummary        `json:"summary"`
	Warnings      []string             `json:"warnings,omitempty"`
}

// LaunchAgentRequest is passed by UI action releases.launch_agent.
type LaunchAgentRequest struct {
	TargetID       string `json:"target_id"`
	Contour        string `json:"contour"`
	Preset         string `json:"preset"` // investigate | promote_testnet | promote_prod | sync_core | custom
	UserNote       string `json:"user_note"`
	WorkflowID     string `json:"workflow_id"`
	AgentProfileID string `json:"agent_profile_id"`
	RepositoryID   string `json:"repository_id"`
}
