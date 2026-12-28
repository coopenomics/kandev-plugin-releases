package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
)

// ReleasesPlugin implements the BLAGODEV release control dashboard, MCP tools, and Prometheus exporter.
type ReleasesPlugin struct {
	pluginsdk.UnimplementedPlugin

	dataDir   string
	store     *Store
	collector *Collector

	mu      sync.RWMutex
	matrix  *ReleaseMatrix
	metrics string
	polling bool

	stopBg chan struct{}
}

var (
	_ pluginsdk.Plugin          = (*ReleasesPlugin)(nil)
	_ pluginsdk.ActionHandler   = (*ReleasesPlugin)(nil)
	_ pluginsdk.AgentToolPlugin = (*ReleasesPlugin)(nil)
)

// NewReleasesPlugin initializes storage, loads the last cached snapshot, and starts background polling.
func NewReleasesPlugin(dataDir string) (*ReleasesPlugin, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	store, err := OpenStore(dataDir)
	if err != nil {
		return nil, err
	}
	p := &ReleasesPlugin{
		dataDir:   dataDir,
		store:     store,
		collector: NewCollector(),
		stopBg:    make(chan struct{}),
	}
	if cached, err := store.LoadSnapshot(context.Background()); err == nil && cached != nil {
		p.matrix = cached
		p.metrics = RenderPrometheusMetrics(cached)
	}
	go p.backgroundLoop()
	return p, nil
}

// Close stops background polling and closes SQLite storage.
func (p *ReleasesPlugin) Close() {
	close(p.stopBg)
	_ = p.store.Close()
}

func (p *ReleasesPlugin) backgroundLoop() {
	// Wait briefly for host gRPC connection so config/secrets are available.
	select {
	case <-p.stopBg:
		return
	case <-time.After(3 * time.Second):
	}
	p.PollNow(context.Background())

	for {
		cfg := p.loadConfig(context.Background())
		interval := time.Duration(cfg.PollIntervalSeconds) * time.Second
		if interval < 30*time.Second {
			interval = 30 * time.Second
		}
		select {
		case <-p.stopBg:
			return
		case <-time.After(interval):
			p.PollNow(context.Background())
		}
	}
}

func (p *ReleasesPlugin) loadConfig(ctx context.Context) PluginConfig {
	cfg := DefaultConfig()
	host := p.Host()
	if host != nil {
		if raw, err := host.GetConfig(ctx); err == nil && raw != nil {
			if s := strVal(raw, "gitea_base_url"); s != "" {
				cfg.GiteaBaseURL = s
			}
			if s := strVal(raw, "gitea_org"); s != "" {
				cfg.GiteaOrg = s
			}
			if s := strVal(raw, "catalog_dev_url"); s != "" {
				cfg.CatalogDevURL = s
			}
			if s := strVal(raw, "catalog_test_url"); s != "" {
				cfg.CatalogTestURL = s
			}
			if s := strVal(raw, "catalog_prod_url"); s != "" {
				cfg.CatalogProdURL = s
			}
			if s := strVal(raw, "core_testnet_url"); s != "" {
				cfg.CoreTestnetURL = s
			}
			if s := strVal(raw, "core_prod_url"); s != "" {
				cfg.CoreProdURL = s
			}
			if s := strVal(raw, "github_repo"); s != "" {
				cfg.GitHubRepo = s
			}
			if _, hasExtra := raw["extra_repos"]; hasExtra {
				cfg.ExtraRepos = strVal(raw, "extra_repos")
			}
			if s := strVal(raw, "prometheus_textfile_path"); s != "" {
				cfg.PrometheusTextfilePath = s
			}
			if n := intVal(raw, "poll_interval_seconds"); n >= 30 {
				cfg.PollIntervalSeconds = n
			}
			if tok := strVal(raw, "gitea_token"); tok != "" {
				cfg.GiteaToken = tok
			}
			if tok := strVal(raw, "github_token"); tok != "" {
				cfg.GitHubToken = tok
			}
		}
		if strings.HasPrefix(cfg.GiteaToken, "$secret:") {
			if tok, err := host.RevealSecret(ctx, cfg.GiteaToken); err == nil && strings.TrimSpace(tok) != "" {
				cfg.GiteaToken = strings.TrimSpace(tok)
			}
		}
		if cfg.GiteaToken == "" {
			if tok, ok, err := host.GetSecret(ctx, "gitea_token"); err == nil && ok && strings.TrimSpace(tok) != "" {
				cfg.GiteaToken = strings.TrimSpace(tok)
			}
		}
		if strings.HasPrefix(cfg.GitHubToken, "$secret:") {
			if tok, err := host.RevealSecret(ctx, cfg.GitHubToken); err == nil && strings.TrimSpace(tok) != "" {
				cfg.GitHubToken = strings.TrimSpace(tok)
			}
		}
		if cfg.GitHubToken == "" {
			if tok, ok, err := host.GetSecret(ctx, "github_token"); err == nil && ok && strings.TrimSpace(tok) != "" {
				cfg.GitHubToken = strings.TrimSpace(tok)
			}
		}
	}
	if cfg.GiteaToken == "" {
		cfg.GiteaToken = strings.TrimSpace(os.Getenv("RELEASES_GITEA_TOKEN"))
	}
	if cfg.GitHubToken == "" {
		cfg.GitHubToken = strings.TrimSpace(os.Getenv("RELEASES_GITHUB_TOKEN"))
	}
	cfg.HasGiteaToken = cfg.GiteaToken != ""
	return cfg
}

// PollNow performs a full live collection, evaluates traffic-light rules, persists to SQLite, and writes Prometheus metrics.
func (p *ReleasesPlugin) PollNow(ctx context.Context) *ReleaseMatrix {
	p.mu.Lock()
	if p.polling {
		cur := p.matrix
		p.mu.Unlock()
		return cur
	}
	p.polling = true
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		p.polling = false
		p.mu.Unlock()
	}()

	cfg := p.loadConfig(ctx)
	wsRepos := p.collectWorkspaceRepoURLs(ctx)
	m := p.collector.Collect(ctx, cfg, wsRepos)
	EvaluateMatrix(ctx, p.store, m, time.Now())

	promText := RenderPrometheusMetrics(m)
	_ = p.store.SaveSnapshot(ctx, m)
	_ = WritePrometheusFile(filepath.Join(p.dataDir, "releases.prom"), promText)
	if cfg.PrometheusTextfilePath != "" {
		if err := WritePrometheusFile(cfg.PrometheusTextfilePath, promText); err != nil {
			log.Printf("kandev-plugin-releases: write prometheus textfile %s: %v", cfg.PrometheusTextfilePath, err)
		}
	}

	p.mu.Lock()
	p.matrix = m
	p.metrics = promText
	p.mu.Unlock()
	return m
}

// GetCachedMatrix returns the last snapshot or triggers a poll if none exists.
func (p *ReleasesPlugin) GetCachedMatrix(ctx context.Context) *ReleaseMatrix {
	p.mu.RLock()
	m := p.matrix
	p.mu.RUnlock()
	if m != nil {
		return m
	}
	return p.PollNow(ctx)
}

// collectWorkspaceRepoURLs gathers remote URLs of repositories registered across Kandev workspaces
// so Collector can automatically discover tracked services linked to Blagorost components.
func (p *ReleasesPlugin) collectWorkspaceRepoURLs(ctx context.Context) []string {
	host := p.Host()
	if host == nil {
		return nil
	}
	workspaces, _, err := host.Workspaces().List(ctx, pluginsdk.Page{Limit: 100})
	if err != nil || len(workspaces) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, ws := range workspaces {
		repos, _, err := host.Repositories().List(ctx, ws.ID, pluginsdk.Page{Limit: 200})
		if err != nil {
			continue
		}
		for _, r := range repos {
			u := strings.TrimSpace(r.RemoteURL)
			if u == "" && r.ProviderHost != "" && r.OwnerOrProject != "" && r.ProviderName != "" {
				u = fmt.Sprintf("https://%s/%s/%s", strings.TrimRight(r.ProviderHost, "/"), r.OwnerOrProject, r.ProviderName)
			}
			if u == "" {
				continue
			}
			key := strings.ToLower(u)
			if !seen[key] {
				seen[key] = true
				out = append(out, u)
			}
		}
	}
	return out
}

// HandleAction serves authenticated UI actions declared in manifest.yaml.
func (p *ReleasesPlugin) HandleAction(ctx context.Context, req *pluginsdk.PluginActionRequest) (*pluginsdk.PluginActionResponse, error) {
	workspaceID := strings.TrimSpace(req.Context.WorkspaceID)
	var body map[string]any
	if len(req.Body) > 0 {
		_ = json.Unmarshal(req.Body, &body)
	}
	if body == nil {
		body = map[string]any{}
	}

	switch req.ActionKey {
	case "releases.snapshot":
		m := p.GetCachedMatrix(ctx)
		p.mu.RLock()
		polling := p.polling
		p.mu.RUnlock()
		return jsonOK(map[string]any{
			"matrix":  m,
			"config":  p.loadConfig(ctx),
			"polling": polling,
		}), nil

	case "releases.refresh":
		m := p.PollNow(ctx)
		return jsonOK(map[string]any{
			"matrix":  m,
			"config":  p.loadConfig(ctx),
			"polling": false,
		}), nil

	case "releases.item":
		target := strVal(body, "target")
		m := p.GetCachedMatrix(ctx)
		item := findComponent(m, target)
		if item == nil {
			return jsonError(404, "компонент не найден: "+target), nil
		}
		return jsonOK(map[string]any{
			"item":         item,
			"generated_at": m.GeneratedAt,
			"npm":          m.Npm,
		}), nil

	case "releases.catalog":
		host := p.Host()
		if host == nil {
			return jsonError(500, "plugin host not connected"), nil
		}
		wfs, _, _ := host.Workflows().List(ctx, workspaceID, pluginsdk.Page{Limit: 100})
		repos, _, _ := host.Repositories().List(ctx, workspaceID, pluginsdk.Page{Limit: 200})
		profiles, _, _ := host.AgentProfiles().List(ctx, pluginsdk.Page{Limit: 100})
		return jsonOK(map[string]any{
			"workflows":      wfs,
			"repositories":   repos,
			"agent_profiles": profiles,
		}), nil

	case "releases.launch_agent":
		var lreq LaunchAgentRequest
		if err := json.Unmarshal(req.Body, &lreq); err != nil {
			return jsonError(400, "невалидный JSON: "+err.Error()), nil
		}
		res, err := p.LaunchAgent(ctx, workspaceID, lreq)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "releases.metrics":
		p.mu.RLock()
		txt := p.metrics
		p.mu.RUnlock()
		if txt == "" {
			txt = RenderPrometheusMetrics(p.GetCachedMatrix(ctx))
		}
		return jsonOK(map[string]any{"metrics": txt}), nil

	default:
		return jsonError(404, "unknown action: "+req.ActionKey), nil
	}
}

// InvokeAgentTool serves read-only MCP tools for all agents and coordinators.
func (p *ReleasesPlugin) InvokeAgentTool(ctx context.Context, req *pluginsdk.AgentToolRequest) (*pluginsdk.AgentToolResult, error) {
	args := req.Arguments
	if args == nil {
		args = map[string]any{}
	}
	refresh, _ := args["refresh"].(bool)

	var m *ReleaseMatrix
	if refresh {
		m = p.PollNow(ctx)
	} else {
		m = p.GetCachedMatrix(ctx)
	}
	if m == nil {
		return toolError("release matrix is not available yet"), nil
	}

	switch req.Name {
	case "releases_get_matrix":
		onlyProblems, _ := args["only_problems"].(bool)
		if !onlyProblems {
			return toolJSON(m), nil
		}
		filtered := *m
		filtered.Apps = make([]ComponentRelease, 0)
		for _, a := range m.Apps {
			if a.NeedsAction {
				filtered.Apps = append(filtered.Apps, a)
			}
		}
		return toolJSON(filtered), nil

	case "releases_get_item":
		target := strVal(args, "target")
		if target == "" {
			return toolError("parameter 'target' is required (e.g. 'mono', 'chatcoop', '@voskhod/chatcoop')"), nil
		}
		item := findComponent(m, target)
		if item == nil {
			return toolError(fmt.Sprintf("release target %q not found", target)), nil
		}
		return toolJSON(map[string]any{
			"generated_at": m.GeneratedAt,
			"npm":          m.Npm,
			"catalogs":     m.Catalogs,
			"item":         item,
		}), nil

	default:
		return toolError("unknown tool: " + req.Name), nil
	}
}

func findComponent(m *ReleaseMatrix, target string) *ComponentRelease {
	if m == nil {
		return nil
	}
	t := strings.ToLower(strings.TrimSpace(target))
	if t == "mono" || t == "core" || t == "ядро" {
		cp := m.Core
		return &cp
	}
	for _, a := range m.Apps {
		if strings.ToLower(a.ID) == t || strings.ToLower(a.Slug) == t || strings.ToLower(a.RepoName) == t {
			cp := a
			return &cp
		}
	}
	return nil
}

func jsonOK(v any) *pluginsdk.PluginActionResponse {
	b, _ := json.Marshal(v)
	return &pluginsdk.PluginActionResponse{
		Status:  200,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    b,
	}
}

func jsonError(code int, msg string) *pluginsdk.PluginActionResponse {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return &pluginsdk.PluginActionResponse{
		Status:  code,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    b,
	}
}

func toolJSON(v any) *pluginsdk.AgentToolResult {
	b, _ := json.MarshalIndent(v, "", "  ")
	var structured map[string]any
	_ = json.Unmarshal(b, &structured)
	return &pluginsdk.AgentToolResult{
		Text:              string(b),
		StructuredContent: structured,
	}
}

func toolError(msg string) *pluginsdk.AgentToolResult {
	return &pluginsdk.AgentToolResult{
		IsError: true,
		Text:    msg,
	}
}

func strVal(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func intVal(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	}
	return 0
}
