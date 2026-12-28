package internal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"
)

// Collector gathers release truth from catalogs, Gitea, npm, live mono nodes, and GitHub Actions.
type Collector struct {
	http *http.Client
}

// NewCollector builds a Collector with bounded HTTP timeouts.
func NewCollector() *Collector {
	return &Collector{
		http: &http.Client{Timeout: 12 * time.Second},
	}
}

// Collect runs one full poll cycle and returns the raw (pre-evaluated) ReleaseMatrix.
func (c *Collector) Collect(ctx context.Context, cfg PluginConfig, workspaceRepoURLs ...[]string) *ReleaseMatrix {
	started := time.Now()
	m := &ReleaseMatrix{
		GeneratedAt: started.UTC(),
		Catalogs:    make([]CatalogProbeStatus, 0, 3),
		Apps:        make([]ComponentRelease, 0),
	}
	var wsURLs []string
	for _, list := range workspaceRepoURLs {
		wsURLs = append(wsURLs, list...)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	// 1. npm dist-tags
	wg.Add(1)
	go func() {
		defer wg.Done()
		npm := c.fetchNpmDistTags(ctx)
		mu.Lock()
		m.Npm = npm
		mu.Unlock()
	}()

	// 2. Three catalogs (/v1/showcase)
	type catalogResult struct {
		contour string
		probe   CatalogProbeStatus
		items   map[string]ShowcaseItem
	}
	catSpecs := []struct{ contour, url string }{
		{"dev", cfg.CatalogDevURL},
		{"testnet", cfg.CatalogTestURL},
		{"prod", cfg.CatalogProdURL},
	}
	catResults := make([]catalogResult, len(catSpecs))
	for i, spec := range catSpecs {
		wg.Add(1)
		go func(idx int, contour, baseURL string) {
			defer wg.Done()
			probe, items := c.fetchCatalogShowcase(ctx, contour, baseURL)
			catResults[idx] = catalogResult{contour: contour, probe: probe, items: items}
		}(i, spec.contour, spec.url)
	}

	// 3. Live mono /version nodes
	var liveTestnetVer, liveTestnetErr string
	var liveProdVer, liveProdErr string
	wg.Add(2)
	go func() {
		defer wg.Done()
		liveTestnetVer, liveTestnetErr = c.fetchNodeVersion(ctx, cfg.CoreTestnetURL)
	}()
	go func() {
		defer wg.Done()
		liveProdVer, liveProdErr = c.fetchNodeVersion(ctx, cfg.CoreProdURL)
	}()

	// 4. Gitea org repos (mono + app-*)
	type giteaRepo struct {
		Name    string `json:"name"`
		HTMLURL string `json:"html_url"`
	}
	var repos []giteaRepo
	var giteaErr string
	wg.Add(1)
	go func() {
		defer wg.Done()
		list, err := c.fetchGiteaOrgRepos(ctx, cfg)
		if err != nil {
			giteaErr = err.Error()
			return
		}
		for _, r := range list {
			repos = append(repos, giteaRepo{Name: r.Name, HTMLURL: r.HTMLURL})
		}
	}()

	// 5. GitHub Actions for mono (blackbox + release)
	var ghBlackbox *CIRunInfo
	var ghReleaseByBranch map[string]*CIRunInfo
	wg.Add(1)
	go func() {
		defer wg.Done()
		ghBlackbox, ghReleaseByBranch = c.fetchGitHubMonoRuns(ctx, cfg)
	}()

	// 6. Optional Blagorost auto-discovery of versioned repositories (returns nil if endpoint not deployed yet)
	var blagoTrackedURLs []string
	wg.Add(1)
	go func() {
		defer wg.Done()
		blagoTrackedURLs = c.fetchBlagorostTrackedRepos(ctx, cfg.CoreProdURL)
	}()

	wg.Wait()

	// Collect catalog maps by contour
	catByContour := map[string]map[string]ShowcaseItem{
		"dev":     {},
		"testnet": {},
		"prod":    {},
	}
	for _, r := range catResults {
		m.Catalogs = append(m.Catalogs, r.probe)
		if r.items != nil {
			catByContour[r.contour] = r.items
		}
	}
	if giteaErr != "" {
		m.Warnings = append(m.Warnings, "Gitea API: "+giteaErr)
	}
	if !cfg.HasGiteaToken {
		m.Warnings = append(m.Warnings, "Не задан read-only токен Gitea (приватные репозитории C9S/app-* и статусы CI недоступны)")
	}

	// Identify mono + app-* repos to inspect in Gitea.
	appRepos := make([]giteaRepo, 0)
	monoRepoURL := strings.TrimRight(cfg.GiteaBaseURL, "/") + "/" + cfg.GiteaOrg + "/mono"
	for _, r := range repos {
		if r.Name == "mono" && r.HTMLURL != "" {
			monoRepoURL = r.HTMLURL
		}
		if strings.HasPrefix(r.Name, "app-") {
			appRepos = append(appRepos, r)
		}
	}
	sort.Slice(appRepos, func(i, j int) bool { return appRepos[i].Name < appRepos[j].Name })

	// Discover autonomous service / plugin repositories (parser2, provider, apps-catalog, kandev plugins, etc.):
	// 1) Blagorost tracked repos (when supported), 2) explicit extra_repos config, 3) Kandev workspace repos linked in Blagorost.
	serviceRepos := c.discoverServiceRepos(ctx, cfg, blagoTrackedURLs, wsURLs)

	// Parallel inspect mono + all app-* repos + discovered service repos with bounded concurrency.
	sem := make(chan struct{}, 6)
	var inspectWg sync.WaitGroup

	// Inspect core mono
	inspectWg.Add(1)
	go func() {
		defer inspectWg.Done()
		sem <- struct{}{}
		defer func() { <-sem }()
		core := c.inspectCoreRepo(ctx, cfg, monoRepoURL, liveTestnetVer, liveTestnetErr, liveProdVer, liveProdErr, ghBlackbox, ghReleaseByBranch)
		mu.Lock()
		m.Core = core
		mu.Unlock()
	}()

	// Inspect each app-* repo
	inspectedApps := make([]ComponentRelease, len(appRepos))
	for i, r := range appRepos {
		inspectWg.Add(1)
		go func(idx int, repo giteaRepo) {
			defer inspectWg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			inspectedApps[idx] = c.inspectAppRepo(ctx, cfg, repo.Name, repo.HTMLURL, catByContour)
		}(i, r)
	}

	// Inspect each discovered service/plugin repo
	inspectedServices := make([]ComponentRelease, len(serviceRepos))
	for i, ref := range serviceRepos {
		inspectWg.Add(1)
		go func(idx int, r serviceRepoRef) {
			defer inspectWg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			inspectedServices[idx] = c.inspectServiceRepo(ctx, cfg, r)
		}(i, ref)
	}

	inspectWg.Wait()

	// Merge apps discovered only via catalogs (e.g. if Gitea token not set yet).
	seenPkg := make(map[string]bool)
	for _, app := range inspectedApps {
		if app.ID != "" {
			seenPkg[app.ID] = true
			m.Apps = append(m.Apps, app)
		}
	}
	for _, svc := range inspectedServices {
		if svc.ID != "" && !seenPkg[svc.ID] {
			seenPkg[svc.ID] = true
			m.Apps = append(m.Apps, svc)
		}
	}
	extraIDs := make(map[string]bool)
	for _, cmap := range catByContour {
		for pkgID := range cmap {
			if !seenPkg[pkgID] {
				extraIDs[pkgID] = true
			}
		}
	}
	var sortedExtras []string
	for id := range extraIDs {
		sortedExtras = append(sortedExtras, id)
	}
	sort.Strings(sortedExtras)
	for _, pkgID := range sortedExtras {
		m.Apps = append(m.Apps, buildCatalogOnlyApp(pkgID, catByContour))
	}

	m.PollDurationMs = time.Since(started).Milliseconds()
	return m
}

func (c *Collector) fetchNpmDistTags(ctx context.Context) NpmDistTags {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://registry.npmjs.org/@coopenomics/extension-sdk", nil)
	if err != nil {
		return NpmDistTags{Error: err.Error()}
	}
	req.Header.Set("Accept", "application/vnd.npm.install-v1+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return NpmDistTags{Error: err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return NpmDistTags{Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	var payload struct {
		DistTags map[string]string `json:"dist-tags"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return NpmDistTags{Error: err.Error()}
	}
	return NpmDistTags{
		Latest: payload.DistTags["latest"],
		Dev:    payload.DistTags["dev"],
	}
}

func (c *Collector) fetchCatalogShowcase(ctx context.Context, contour, baseURL string) (CatalogProbeStatus, map[string]ShowcaseItem) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	probe := CatalogProbeStatus{Contour: contour, URL: base}
	if base == "" {
		probe.Status = "unreachable"
		probe.Error = "URL не задан"
		return probe, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/showcase", nil)
	if err != nil {
		probe.Status = "unreachable"
		probe.Error = err.Error()
		return probe, nil
	}
	resp, err := c.http.Do(req)
	if err != nil {
		probe.Status = "unreachable"
		probe.Error = err.Error()
		return probe, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		probe.Status = "endpoint_missing"
		probe.Error = "GET /v1/showcase ещё не выкачен на этот контур"
		return probe, nil
	}
	if resp.StatusCode != 200 {
		probe.Status = "unreachable"
		probe.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return probe, nil
	}
	var payload struct {
		Items []ShowcaseItem `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		probe.Status = "unreachable"
		probe.Error = err.Error()
		return probe, nil
	}
	items := make(map[string]ShowcaseItem, len(payload.Items))
	for _, it := range payload.Items {
		items[it.PackageID] = it
	}
	probe.Status = "ok"
	probe.ItemCount = len(items)
	return probe, items
}

func (c *Collector) fetchNodeVersion(ctx context.Context, rawBase string) (string, string) {
	base := strings.TrimRight(strings.TrimSpace(rawBase), "/")
	if base == "" {
		return "", "URL не задан"
	}
	u, err := url.Parse(base + "/version")
	if err != nil {
		return "", err.Error()
	}
	asciiHost, err := idna.Lookup.ToASCII(u.Hostname())
	if err == nil && asciiHost != "" {
		if port := u.Port(); port != "" {
			u.Host = asciiHost + ":" + port
		} else {
			u.Host = asciiHost
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err.Error()
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&payload); err != nil {
		return "", err.Error()
	}
	return strings.TrimSpace(payload.Version), ""
}

type giteaRepoSummary struct {
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
}

func (c *Collector) giteaGetJSON(ctx context.Context, cfg PluginConfig, path string, out any) (int, error) {
	base := strings.TrimRight(cfg.GiteaBaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return 0, err
	}
	if cfg.GiteaToken != "" {
		req.Header.Set("Authorization", "token "+cfg.GiteaToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return resp.StatusCode, fmt.Errorf("HTTP %d on %s", resp.StatusCode, path)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
		return resp.StatusCode, err
	}
	return 200, nil
}

func (c *Collector) fetchGiteaOrgRepos(ctx context.Context, cfg PluginConfig) ([]giteaRepoSummary, error) {
	var all []giteaRepoSummary
	for page := 1; page <= 5; page++ {
		var batch []giteaRepoSummary
		path := fmt.Sprintf("/api/v1/orgs/%s/repos?limit=50&page=%d", url.PathEscape(cfg.GiteaOrg), page)
		_, err := c.giteaGetJSON(ctx, cfg, path, &batch)
		if err != nil {
			if len(all) > 0 {
				break
			}
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < 50 {
			break
		}
	}
	return all, nil
}

type giteaBranch struct {
	Name   string `json:"name"`
	Commit struct {
		ID        string `json:"id"`
		Message   string `json:"message"`
		Timestamp string `json:"timestamp"`
	} `json:"commit"`
}

func (c *Collector) fetchGiteaBranches(ctx context.Context, cfg PluginConfig, repo string) map[string]giteaBranch {
	var list []giteaBranch
	path := fmt.Sprintf("/api/v1/repos/%s/%s/branches?limit=50", url.PathEscape(cfg.GiteaOrg), url.PathEscape(repo))
	if _, err := c.giteaGetJSON(ctx, cfg, path, &list); err != nil {
		return nil
	}
	out := make(map[string]giteaBranch, len(list))
	for _, b := range list {
		out[b.Name] = b
	}
	return out
}

func (c *Collector) fetchGiteaFile(ctx context.Context, cfg PluginConfig, repo, filePath, ref string) ([]byte, error) {
	var payload struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	path := fmt.Sprintf("/api/v1/repos/%s/%s/contents/%s?ref=%s",
		url.PathEscape(cfg.GiteaOrg), url.PathEscape(repo), filePath, url.QueryEscape(ref))
	if _, err := c.giteaGetJSON(ctx, cfg, path, &payload); err != nil {
		return nil, err
	}
	if payload.Encoding == "base64" {
		cleaned := strings.ReplaceAll(payload.Content, "\n", "")
		return base64.StdEncoding.DecodeString(cleaned)
	}
	return []byte(payload.Content), nil
}

func (c *Collector) fetchGiteaLatestReleaseRuns(ctx context.Context, cfg PluginConfig, repo, workflowFilter string) map[string]*CIRunInfo {
	var payload struct {
		WorkflowRuns []struct {
			ID           int64  `json:"id"`
			Name         string `json:"name"`
			HeadBranch   string `json:"head_branch"`
			HeadSHA      string `json:"head_sha"`
			RunNumber    int64  `json:"run_number"`
			DisplayTitle string `json:"display_title"`
			Status       string `json:"status"`
			WorkflowID   string `json:"workflow_id"`
			URL          string `json:"url"`
			UpdatedAt    string `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	path := fmt.Sprintf("/api/v1/repos/%s/%s/actions/tasks?limit=40", url.PathEscape(cfg.GiteaOrg), url.PathEscape(repo))
	if _, err := c.giteaGetJSON(ctx, cfg, path, &payload); err != nil {
		return nil
	}
	// Aggregate jobs by highest run_number per branch so a skipped downstream job
	// never masks a failed upstream check job in the same workflow run.
	type branchAgg struct {
		runNumber int64
		info      *CIRunInfo
	}
	statusRank := func(st string) int {
		switch st {
		case "failure", "timed_out":
			return 5
		case "running", "waiting", "queued", "in_progress":
			return 4
		case "cancelled":
			return 3
		case "success":
			return 2
		case "skipped":
			return 1
		default:
			return 0
		}
	}
	agg := make(map[string]*branchAgg)
	for _, r := range payload.WorkflowRuns {
		wf := strings.ToLower(r.WorkflowID)
		if workflowFilter != "" && !strings.Contains(wf, workflowFilter) {
			continue
		}
		st := strings.ToLower(r.Status)
		cur, exists := agg[r.HeadBranch]
		if !exists || r.RunNumber > cur.runNumber {
			agg[r.HeadBranch] = &branchAgg{
				runNumber: r.RunNumber,
				info: &CIRunInfo{
					Workflow:  r.WorkflowID,
					Status:    st,
					RunNumber: r.RunNumber,
					HeadSHA:   shortSHA(r.HeadSHA),
					Title:     firstLine(r.DisplayTitle),
					URL:       r.URL,
					UpdatedAt: r.UpdatedAt,
				},
			}
			continue
		}
		if r.RunNumber == cur.runNumber && statusRank(st) > statusRank(cur.info.Status) {
			cur.info.Status = st
			if r.URL != "" {
				cur.info.URL = r.URL
			}
		}
	}
	out := make(map[string]*CIRunInfo, len(agg))
	for br, a := range agg {
		out[br] = a.info
	}
	return out
}

func (c *Collector) fetchGitHubMonoRuns(ctx context.Context, cfg PluginConfig) (*CIRunInfo, map[string]*CIRunInfo) {
	repo := strings.TrimSpace(cfg.GitHubRepo)
	if repo == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repo+"/actions/runs?per_page=25", nil)
	if err != nil {
		return nil, nil
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if cfg.GitHubToken != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.GitHubToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, nil
	}
	var payload struct {
		WorkflowRuns []struct {
			Name       string `json:"name"`
			Path       string `json:"path"`
			HeadBranch string `json:"head_branch"`
			HeadSHA    string `json:"head_sha"`
			RunNumber  int64  `json:"run_number"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
			UpdatedAt  string `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil, nil
	}
	var bb *CIRunInfo
	rel := make(map[string]*CIRunInfo)
	for _, r := range payload.WorkflowRuns {
		status := strings.ToLower(r.Status)
		if status == "completed" && r.Conclusion != "" {
			status = strings.ToLower(r.Conclusion)
		}
		info := &CIRunInfo{
			Workflow:  r.Name,
			Status:    status,
			RunNumber: r.RunNumber,
			HeadSHA:   shortSHA(r.HeadSHA),
			URL:       r.HTMLURL,
			UpdatedAt: r.UpdatedAt,
		}
		lowerPath := strings.ToLower(r.Path)
		if bb == nil && strings.Contains(lowerPath, "blackbox") {
			bb = info
		}
		if strings.Contains(lowerPath, "release") {
			if _, ok := rel[r.HeadBranch]; !ok {
				rel[r.HeadBranch] = info
			}
		}
	}
	return bb, rel
}

func (c *Collector) inspectCoreRepo(
	ctx context.Context,
	cfg PluginConfig,
	repoURL, liveTestVer, liveTestErr, liveProdVer, liveProdErr string,
	ghBlackbox *CIRunInfo,
	ghReleaseByBranch map[string]*CIRunInfo,
) ComponentRelease {
	core := ComponentRelease{
		ID:           "mono",
		Kind:         "core",
		Slug:         "mono",
		RepoName:     "mono",
		RepoURL:      repoURL,
		Title:        "Ядро Coopenomics (mono)",
		Description:  "Контракты, бэкенд, оркестратор, десктоп и публичные пакеты SDK",
		Icon:         "hub",
		Dev:          ContourState{Contour: "dev", Branch: "dev"},
		Testnet:      ContourState{Contour: "testnet", Branch: "testnet", LiveVersion: liveTestVer, LiveError: liveTestErr},
		Prod:         ContourState{Contour: "prod", Branch: "main", LiveVersion: liveProdVer, LiveError: liveProdErr},
		BlackboxGate: ghBlackbox,
	}
	branches := c.fetchGiteaBranches(ctx, cfg, "mono")
	giteaRuns := c.fetchGiteaLatestReleaseRuns(ctx, cfg, "mono", "release")

	fillCoreBranch := func(cs *ContourState) {
		if b, ok := branches[cs.Branch]; ok {
			cs.GitSHA = shortSHA(b.Commit.ID)
			cs.GitCommitMessage = firstLine(b.Commit.Message)
			cs.GitCommitAt = b.Commit.Timestamp
			if raw, err := c.fetchGiteaFile(ctx, cfg, "mono", "lerna.json", cs.Branch); err == nil {
				var lj struct {
					Version string `json:"version"`
				}
				if json.Unmarshal(raw, &lj) == nil {
					cs.GitVersion = strings.TrimSpace(lj.Version)
				}
			}
		}
		if giteaRuns != nil && giteaRuns[cs.Branch] != nil {
			cs.LatestCI = giteaRuns[cs.Branch]
		} else if ghReleaseByBranch != nil && ghReleaseByBranch[cs.Branch] != nil {
			cs.LatestCI = ghReleaseByBranch[cs.Branch]
		}
	}

	fillCoreBranch(&core.Dev)
	fillCoreBranch(&core.Testnet)
	fillCoreBranch(&core.Prod)
	if checkVer := pickLegalCheckVersion(core.Dev.GitVersion, core.Testnet.GitVersion, core.Prod.GitVersion); checkVer != "" {
		core.LegalVersion = c.fetchLegalVersionCheck(ctx, cfg.CoreProdURL, core.RepoURL, checkVer)
	}
	return core
}

func (c *Collector) inspectAppRepo(
	ctx context.Context,
	cfg PluginConfig,
	repoName, repoURL string,
	catByContour map[string]map[string]ShowcaseItem,
) ComponentRelease {
	slug := strings.TrimPrefix(repoName, "app-")
	app := ComponentRelease{
		ID:       "@voskhod/" + slug,
		Kind:     "app",
		Slug:     slug,
		RepoName: repoName,
		RepoURL:  repoURL,
		Title:    slug,
		Dev:      ContourState{Contour: "dev", Branch: "dev"},
		Testnet:  ContourState{Contour: "testnet", Branch: "testnet"},
		Prod:     ContourState{Contour: "prod", Branch: "main"},
	}

	branches := c.fetchGiteaBranches(ctx, cfg, repoName)
	runs := c.fetchGiteaLatestReleaseRuns(ctx, cfg, repoName, "release")

	for name := range branches {
		if strings.HasPrefix(name, "hotfix/") {
			app.HotfixBranch = name
			break
		}
	}

	fillBranch := func(cs *ContourState) {
		if b, ok := branches[cs.Branch]; ok {
			cs.GitSHA = shortSHA(b.Commit.ID)
			cs.GitCommitMessage = firstLine(b.Commit.Message)
			cs.GitCommitAt = b.Commit.Timestamp
			if raw, err := c.fetchGiteaFile(ctx, cfg, repoName, "package.json", cs.Branch); err == nil {
				var pkg struct {
					Name        string `json:"name"`
					Version     string `json:"version"`
					Description string `json:"description"`
					Coopenomics struct {
						Title    string `json:"title"`
						Frontend struct {
							Workspace struct {
								Icon string `json:"icon"`
							} `json:"workspace"`
						} `json:"frontend"`
					} `json:"coopenomics"`
				}
				if json.Unmarshal(raw, &pkg) == nil {
					if pkg.Name != "" {
						app.ID = pkg.Name
					}
					cs.GitVersion = strings.TrimSpace(pkg.Version)
					if pkg.Coopenomics.Title != "" && (cs.Contour == "dev" || app.Title == slug) {
						app.Title = pkg.Coopenomics.Title
					}
					if pkg.Description != "" && app.Description == "" {
						app.Description = pkg.Description
					}
					if pkg.Coopenomics.Frontend.Workspace.Icon != "" && app.Icon == "" {
						app.Icon = pkg.Coopenomics.Frontend.Workspace.Icon
					}
				}
			}
		}
		if runs != nil && runs[cs.Branch] != nil {
			cs.LatestCI = runs[cs.Branch]
		}
	}

	fillBranch(&app.Dev)
	fillBranch(&app.Testnet)
	fillBranch(&app.Prod)

	// Check -dev mono SDK dependencies in backend/package.json and frontend/package.json on dev and main.
	for _, br := range []string{"dev", "main"} {
		if _, ok := branches[br]; !ok {
			continue
		}
		for _, fpath := range []string{"backend/package.json", "frontend/package.json"} {
			raw, err := c.fetchGiteaFile(ctx, cfg, repoName, fpath, br)
			if err != nil {
				continue
			}
			app.DevSDKDeps = append(app.DevSDKDeps, extractDevMonoDeps(br, fpath, raw)...)
		}
	}

	// Overlay catalog showcase truth for all 3 contours.
	applyCatalogOverlay(&app, catByContour)
	if checkVer := pickLegalCheckVersion(app.Dev.GitVersion, app.Testnet.GitVersion, app.Prod.GitVersion); checkVer != "" {
		app.LegalVersion = c.fetchLegalVersionCheck(ctx, cfg.CoreProdURL, app.RepoURL, checkVer)
	}
	return app
}

func extractDevMonoDeps(branch, filePath string, raw []byte) []DevSDKDependency {
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return nil
	}
	var out []DevSDKDependency
	scan := func(deps map[string]string) {
		for name, ver := range deps {
			if (strings.HasPrefix(name, "@coopenomics/") || name == "cooptypes") && strings.Contains(ver, "-dev.") {
				out = append(out, DevSDKDependency{
					Branch:  branch,
					File:    filePath,
					Package: name,
					Version: ver,
				})
			}
		}
	}
	scan(pkg.Dependencies)
	scan(pkg.DevDependencies)
	sort.Slice(out, func(i, j int) bool { return out[i].Package < out[j].Package })
	return out
}

func applyCatalogOverlay(app *ComponentRelease, catByContour map[string]map[string]ShowcaseItem) {
	applyOne := func(contour string, cs *ContourState) {
		it, ok := catByContour[contour][app.ID]
		if !ok {
			return
		}
		cs.CatalogVersion = it.ActiveVersion
		cs.CatalogUpdatedAt = it.ActivatedAt
		cs.ModerationPending = it.ModerationPending
		if it.Title != "" {
			app.Title = it.Title
		}
		if it.Description != "" && app.Description == "" {
			app.Description = it.Description
		}
		if it.Icon != "" && app.Icon == "" {
			app.Icon = it.Icon
		}
		if it.Publisher != "" && app.Publisher == "" {
			app.Publisher = it.Publisher
		}
	}
	applyOne("dev", &app.Dev)
	applyOne("testnet", &app.Testnet)
	applyOne("prod", &app.Prod)
}

func buildCatalogOnlyApp(pkgID string, catByContour map[string]map[string]ShowcaseItem) ComponentRelease {
	slug := pkgID
	if idx := strings.Index(pkgID, "/"); idx != -1 {
		slug = pkgID[idx+1:]
	}
	app := ComponentRelease{
		ID:       pkgID,
		Kind:     "app",
		Slug:     slug,
		RepoName: "app-" + slug,
		Title:    slug,
		Dev:      ContourState{Contour: "dev", Branch: "dev"},
		Testnet:  ContourState{Contour: "testnet", Branch: "testnet"},
		Prod:     ContourState{Contour: "prod", Branch: "main"},
	}
	applyCatalogOverlay(&app, catByContour)
	return app
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func pickLegalCheckVersion(versions ...string) string {
	for _, v := range versions {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func (c *Collector) fetchLegalVersionCheck(ctx context.Context, coreProdURL, repoURL, releaseVersion string) *LegalVersionCheck {
	base := strings.TrimRight(strings.TrimSpace(coreProdURL), "/")
	repo := strings.TrimSpace(repoURL)
	baseVer := baseSemver(releaseVersion)
	if base == "" || repo == "" || baseVer == "" {
		return nil
	}

	u, err := url.Parse(base + "/backend/v1/graphql")
	if err != nil {
		return nil
	}
	if asciiHost, err := idna.Lookup.ToASCII(u.Hostname()); err == nil && asciiHost != "" {
		if port := u.Port(); port != "" {
			u.Host = asciiHost + ":" + port
		} else {
			u.Host = asciiHost
		}
	}

	const query = `query VerifyRelease($data: CapitalVerifyRepositoryReleaseVersionInput!) {
		capitalVerifyRepositoryReleaseVersion(data: $data) {
			ok
			code
			message
			legal_version
			release_version
			component_id
			component_title
			component_status
		}
	}`

	reqBody, err := json.Marshal(map[string]any{
		"query": query,
		"variables": map[string]any{
			"data": map[string]any{
				"repository_url":   repo,
				"release_version":  baseVer,
				"allow_prerelease": true,
			},
		},
	})
	if err != nil {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(reqBody))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var payload struct {
		Data struct {
			Verify *LegalVersionCheck `json:"capitalVerifyRepositoryReleaseVersion"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&payload); err != nil {
		return nil
	}
	if len(payload.Errors) > 0 || payload.Data.Verify == nil {
		return nil
	}
	return payload.Data.Verify
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexByte(s, '\n'); idx != -1 {
		s = s[:idx]
	}
	runes := []rune(s)
	if len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	return s
}

type serviceRepoRef struct {
	Provider      string // "gitea" | "github"
	Owner         string
	Name          string
	HTMLURL       string
	NormalizedKey string
}

func parseServiceRepoRef(raw, defaultGiteaBase, defaultGiteaOrg string) (serviceRepoRef, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return serviceRepoRef{}, false
	}
	giteaBase := strings.TrimRight(strings.TrimSpace(defaultGiteaBase), "/")
	giteaHost := ""
	if u, err := url.Parse(giteaBase); err == nil {
		giteaHost = strings.ToLower(u.Hostname())
	}

	// Normalize git@host:owner/repo.git -> ssh://git@host/owner/repo.git
	if strings.HasPrefix(s, "git@") && strings.Contains(s, ":") && !strings.Contains(s, "://") {
		idx := strings.IndexByte(s, ':')
		s = "ssh://" + s[:idx] + "/" + strings.TrimPrefix(s[idx+1:], "/")
	}

	// Shorthand "github:owner/repo"
	if strings.HasPrefix(strings.ToLower(s), "github:") {
		rest := strings.Trim(strings.TrimSpace(s[len("github:"):]), "/")
		rest = strings.TrimSuffix(rest, ".git")
		parts := strings.Split(rest, "/")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return serviceRepoRef{}, false
		}
		return serviceRepoRef{
			Provider:      "github",
			Owner:         parts[0],
			Name:          parts[1],
			HTMLURL:       fmt.Sprintf("https://github.com/%s/%s", parts[0], parts[1]),
			NormalizedKey: strings.ToLower("github.com/" + parts[0] + "/" + parts[1]),
		}, true
	}

	// Full URL (http/https/ssh)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return serviceRepoRef{}, false
		}
		host := strings.ToLower(u.Hostname())
		cleanPath := strings.Trim(strings.TrimSuffix(strings.TrimSpace(u.Path), ".git"), "/")
		parts := strings.Split(cleanPath, "/")
		if len(parts) < 2 {
			return serviceRepoRef{}, false
		}
		owner, name := parts[0], parts[1]
		if owner == "" || name == "" {
			return serviceRepoRef{}, false
		}
		if host == "github.com" {
			return serviceRepoRef{
				Provider:      "github",
				Owner:         owner,
				Name:          name,
				HTMLURL:       fmt.Sprintf("https://github.com/%s/%s", owner, name),
				NormalizedKey: strings.ToLower("github.com/" + owner + "/" + name),
			}, true
		}
		if giteaHost != "" && host == giteaHost {
			return serviceRepoRef{
				Provider:      "gitea",
				Owner:         owner,
				Name:          name,
				HTMLURL:       fmt.Sprintf("%s/%s/%s", giteaBase, owner, name),
				NormalizedKey: strings.ToLower(giteaHost + "/" + owner + "/" + name),
			}, true
		}
		return serviceRepoRef{}, false
	}

	// Shorthand "owner/repo" or "repo" (defaults to Gitea)
	clean := strings.Trim(strings.TrimSuffix(s, ".git"), "/")
	parts := strings.Split(clean, "/")
	owner := strings.TrimSpace(defaultGiteaOrg)
	name := ""
	if len(parts) == 2 {
		owner, name = parts[0], parts[1]
	} else if len(parts) == 1 {
		name = parts[0]
	}
	if owner == "" || name == "" || giteaBase == "" {
		return serviceRepoRef{}, false
	}
	return serviceRepoRef{
		Provider:      "gitea",
		Owner:         owner,
		Name:          name,
		HTMLURL:       fmt.Sprintf("%s/%s/%s", giteaBase, owner, name),
		NormalizedKey: strings.ToLower(giteaHost + "/" + owner + "/" + name),
	}, true
}

func isCoreOrCatalogApp(ref serviceRepoRef) bool {
	low := strings.ToLower(ref.Name)
	return low == "mono" || strings.HasPrefix(low, "app-")
}

func (c *Collector) discoverServiceRepos(
	ctx context.Context,
	cfg PluginConfig,
	blagoTrackedURLs []string,
	workspaceRepoURLs []string,
) []serviceRepoRef {
	seen := make(map[string]serviceRepoRef)
	addDirect := func(raw string) {
		ref, ok := parseServiceRepoRef(raw, cfg.GiteaBaseURL, cfg.GiteaOrg)
		if !ok || isCoreOrCatalogApp(ref) {
			return
		}
		if _, exists := seen[ref.NormalizedKey]; !exists {
			seen[ref.NormalizedKey] = ref
		}
	}

	// 1. Repositories returned directly by Blagorost (auto-discovery).
	for _, u := range blagoTrackedURLs {
		addDirect(u)
	}

	// 2. Explicit extra_repos config (comma or newline separated).
	for _, part := range strings.FieldsFunc(cfg.ExtraRepos, func(r rune) bool {
		return r == ',' || r == '\n' || r == ';'
	}) {
		addDirect(part)
	}

	// 3. Kandev workspace repos: auto-include any repo linked to an active component in Blagorost.
	var candidates []serviceRepoRef
	candSeen := make(map[string]bool)
	for _, u := range workspaceRepoURLs {
		ref, ok := parseServiceRepoRef(u, cfg.GiteaBaseURL, cfg.GiteaOrg)
		if !ok || isCoreOrCatalogApp(ref) {
			continue
		}
		if _, exists := seen[ref.NormalizedKey]; exists || candSeen[ref.NormalizedKey] {
			continue
		}
		candSeen[ref.NormalizedKey] = true
		candidates = append(candidates, ref)
	}
	if len(candidates) > 0 && strings.TrimSpace(cfg.CoreProdURL) != "" {
		var probeWg sync.WaitGroup
		var probeMu sync.Mutex
		sem := make(chan struct{}, 6)
		for _, cand := range candidates {
			probeWg.Add(1)
			go func(ref serviceRepoRef) {
				defer probeWg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				lv := c.fetchLegalVersionCheck(ctx, cfg.CoreProdURL, ref.HTMLURL, "0.0.0")
				if lv != nil && lv.Code != "" &&
					lv.Code != "COMPONENT_NOT_FOUND" &&
					lv.Code != "VERSIONING_DISABLED" &&
					lv.Code != "INVALID_REPOSITORY" {
					probeMu.Lock()
					seen[ref.NormalizedKey] = ref
					probeMu.Unlock()
				}
			}(cand)
		}
		probeWg.Wait()
	}

	out := make([]serviceRepoRef, 0, len(seen))
	for _, ref := range seen {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].NormalizedKey < out[j].NormalizedKey
	})
	return out
}

func (c *Collector) fetchBlagorostTrackedRepos(ctx context.Context, coreProdURL string) []string {
	base := strings.TrimRight(strings.TrimSpace(coreProdURL), "/")
	if base == "" {
		return nil
	}
	u, err := url.Parse(base + "/backend/v1/graphql")
	if err != nil {
		return nil
	}
	if asciiHost, err := idna.Lookup.ToASCII(u.Hostname()); err == nil && asciiHost != "" {
		if port := u.Port(); port != "" {
			u.Host = asciiHost + ":" + port
		} else {
			u.Host = asciiHost
		}
	}
	const query = `query VersionedRepos { capitalVersionedRepositories { repository_url } }`
	reqBody, err := json.Marshal(map[string]any{"query": query})
	if err != nil {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(reqBody))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var payload struct {
		Data struct {
			Items []struct {
				RepositoryURL string `json:"repository_url"`
			} `json:"capitalVersionedRepositories"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&payload); err != nil {
		return nil
	}
	if len(payload.Errors) > 0 {
		return nil
	}
	var out []string
	for _, it := range payload.Data.Items {
		if s := strings.TrimSpace(it.RepositoryURL); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (c *Collector) fetchGiteaBranchesFor(ctx context.Context, cfg PluginConfig, owner, repo string) map[string]giteaBranch {
	var list []giteaBranch
	path := fmt.Sprintf("/api/v1/repos/%s/%s/branches?limit=50", url.PathEscape(owner), url.PathEscape(repo))
	if _, err := c.giteaGetJSON(ctx, cfg, path, &list); err != nil {
		return nil
	}
	out := make(map[string]giteaBranch, len(list))
	for _, b := range list {
		out[b.Name] = b
	}
	return out
}

func (c *Collector) fetchGiteaFileFor(ctx context.Context, cfg PluginConfig, owner, repo, filePath, ref string) ([]byte, error) {
	var payload struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	path := fmt.Sprintf("/api/v1/repos/%s/%s/contents/%s?ref=%s",
		url.PathEscape(owner), url.PathEscape(repo), filePath, url.QueryEscape(ref))
	if _, err := c.giteaGetJSON(ctx, cfg, path, &payload); err != nil {
		return nil, err
	}
	if payload.Encoding == "base64" {
		cleaned := strings.ReplaceAll(payload.Content, "\n", "")
		return base64.StdEncoding.DecodeString(cleaned)
	}
	return []byte(payload.Content), nil
}

func (c *Collector) fetchGiteaLatestTag(ctx context.Context, cfg PluginConfig, owner, repo string) string {
	var tags []struct {
		Name string `json:"name"`
	}
	path := fmt.Sprintf("/api/v1/repos/%s/%s/tags?limit=5", url.PathEscape(owner), url.PathEscape(repo))
	if _, err := c.giteaGetJSON(ctx, cfg, path, &tags); err != nil || len(tags) == 0 {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(tags[0].Name), "v")
}

func (c *Collector) fetchGiteaServiceRuns(ctx context.Context, cfg PluginConfig, owner, repo string) map[string]*CIRunInfo {
	var payload struct {
		WorkflowRuns []struct {
			ID           int64  `json:"id"`
			Name         string `json:"name"`
			HeadBranch   string `json:"head_branch"`
			HeadSHA      string `json:"head_sha"`
			RunNumber    int64  `json:"run_number"`
			DisplayTitle string `json:"display_title"`
			Status       string `json:"status"`
			WorkflowID   string `json:"workflow_id"`
			URL          string `json:"url"`
			UpdatedAt    string `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	path := fmt.Sprintf("/api/v1/repos/%s/%s/actions/tasks?limit=40", url.PathEscape(owner), url.PathEscape(repo))
	if _, err := c.giteaGetJSON(ctx, cfg, path, &payload); err != nil {
		return nil
	}
	type branchAgg struct {
		isRelease bool
		runNumber int64
		info      *CIRunInfo
	}
	statusRank := func(st string) int {
		switch st {
		case "failure", "timed_out":
			return 5
		case "running", "waiting", "queued", "in_progress":
			return 4
		case "cancelled":
			return 3
		case "success":
			return 2
		case "skipped":
			return 1
		default:
			return 0
		}
	}
	agg := make(map[string]*branchAgg)
	for _, r := range payload.WorkflowRuns {
		st := strings.ToLower(r.Status)
		if st == "skipped" {
			continue
		}
		isRel := strings.Contains(strings.ToLower(r.WorkflowID), "release")
		cur, exists := agg[r.HeadBranch]
		if !exists || (isRel && !cur.isRelease) || (isRel == cur.isRelease && r.RunNumber > cur.runNumber) {
			agg[r.HeadBranch] = &branchAgg{
				isRelease: isRel,
				runNumber: r.RunNumber,
				info: &CIRunInfo{
					Workflow:  r.WorkflowID,
					Status:    st,
					RunNumber: r.RunNumber,
					HeadSHA:   shortSHA(r.HeadSHA),
					Title:     firstLine(r.DisplayTitle),
					URL:       r.URL,
					UpdatedAt: r.UpdatedAt,
				},
			}
			continue
		}
		if isRel == cur.isRelease && r.RunNumber == cur.runNumber && statusRank(st) > statusRank(cur.info.Status) {
			cur.info.Status = st
			if r.URL != "" {
				cur.info.URL = r.URL
			}
		}
	}
	out := make(map[string]*CIRunInfo, len(agg))
	for br, a := range agg {
		out[br] = a.info
	}
	return out
}

func (c *Collector) githubGetJSON(ctx context.Context, cfg PluginConfig, apiURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if cfg.GitHubToken != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.GitHubToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}

func (c *Collector) fetchGitHubBranches(ctx context.Context, cfg PluginConfig, owner, repo string) map[string]giteaBranch {
	var list []struct {
		Name   string `json:"name"`
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/branches?per_page=30", url.PathEscape(owner), url.PathEscape(repo))
	if err := c.githubGetJSON(ctx, cfg, apiURL, &list); err != nil {
		return nil
	}
	out := make(map[string]giteaBranch, len(list))
	for _, b := range list {
		var gb giteaBranch
		gb.Name = b.Name
		gb.Commit.ID = b.Commit.SHA
		out[b.Name] = gb
	}
	return out
}

func (c *Collector) fetchGitHubFile(ctx context.Context, cfg PluginConfig, owner, repo, filePath, ref string) ([]byte, error) {
	var payload struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/contents/%s?ref=%s",
		url.PathEscape(owner), url.PathEscape(repo), filePath, url.QueryEscape(ref))
	if err := c.githubGetJSON(ctx, cfg, apiURL, &payload); err != nil {
		return nil, err
	}
	if payload.Encoding == "base64" {
		cleaned := strings.ReplaceAll(payload.Content, "\n", "")
		return base64.StdEncoding.DecodeString(cleaned)
	}
	return []byte(payload.Content), nil
}

func (c *Collector) fetchGitHubRepoRuns(ctx context.Context, cfg PluginConfig, owner, repo string) map[string]*CIRunInfo {
	var payload struct {
		WorkflowRuns []struct {
			Name       string `json:"name"`
			HeadBranch string `json:"head_branch"`
			HeadSHA    string `json:"head_sha"`
			RunNumber  int64  `json:"run_number"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
			UpdatedAt  string `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/actions/runs?per_page=15", url.PathEscape(owner), url.PathEscape(repo))
	if err := c.githubGetJSON(ctx, cfg, apiURL, &payload); err != nil {
		return nil
	}
	out := make(map[string]*CIRunInfo)
	for _, r := range payload.WorkflowRuns {
		if _, exists := out[r.HeadBranch]; exists {
			continue
		}
		st := strings.ToLower(r.Status)
		if st == "completed" && r.Conclusion != "" {
			st = strings.ToLower(r.Conclusion)
		}
		out[r.HeadBranch] = &CIRunInfo{
			Workflow:  r.Name,
			Status:    st,
			RunNumber: r.RunNumber,
			HeadSHA:   shortSHA(r.HeadSHA),
			URL:       r.HTMLURL,
			UpdatedAt: r.UpdatedAt,
		}
	}
	return out
}

func parseManifestYAMLFields(raw []byte) (version, displayName, description string) {
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "version:") && version == "" {
			version = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "version:")), `"'`)
		} else if strings.HasPrefix(trimmed, "display_name:") && displayName == "" {
			displayName = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "display_name:")), `"'`)
		} else if strings.HasPrefix(trimmed, "description:") && description == "" {
			description = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "description:")), `"'`)
		}
	}
	return version, displayName, description
}

func parsePackageJSONVersion(raw []byte) (version, description string) {
	var pkg struct {
		Version     string `json:"version"`
		Description string `json:"description"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return "", ""
	}
	return strings.TrimSpace(pkg.Version), strings.TrimSpace(pkg.Description)
}

func parseLernaJSONVersion(raw []byte) string {
	var lj struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &lj) != nil {
		return ""
	}
	v := strings.TrimSpace(lj.Version)
	if strings.EqualFold(v, "independent") {
		return ""
	}
	return v
}

func stripTrailingVersion(title string) string {
	t := strings.TrimSpace(title)
	if idx := strings.LastIndex(t, " v"); idx > 0 {
		suffix := t[idx+2:]
		if len(suffix) > 0 && suffix[0] >= '0' && suffix[0] <= '9' {
			return strings.TrimSpace(t[:idx])
		}
	}
	return t
}

func pickBestLegalCheckVersion(versions ...string) string {
	best := ""
	for _, raw := range versions {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if best == "" || compareBaseSemver(v, best) > 0 {
			best = v
		}
	}
	return best
}

func (c *Collector) inspectServiceRepo(ctx context.Context, cfg PluginConfig, ref serviceRepoRef) ComponentRelease {
	svc := ComponentRelease{
		ID:       ref.Owner + "/" + ref.Name,
		Kind:     "service",
		Slug:     ref.Name,
		RepoName: ref.Name,
		RepoURL:  ref.HTMLURL,
		Title:    ref.Name,
		Dev:      ContourState{Contour: "dev", Branch: "dev"},
		Testnet:  ContourState{Contour: "testnet", Branch: "testnet"},
		Prod:     ContourState{Contour: "prod", Branch: "main"},
	}

	var branches map[string]giteaBranch
	var runs map[string]*CIRunInfo
	var latestTag string
	var readFile func(filePath, branch string) ([]byte, error)

	if ref.Provider == "github" {
		branches = c.fetchGitHubBranches(ctx, cfg, ref.Owner, ref.Name)
		runs = c.fetchGitHubRepoRuns(ctx, cfg, ref.Owner, ref.Name)
		readFile = func(filePath, branch string) ([]byte, error) {
			return c.fetchGitHubFile(ctx, cfg, ref.Owner, ref.Name, filePath, branch)
		}
	} else {
		branches = c.fetchGiteaBranchesFor(ctx, cfg, ref.Owner, ref.Name)
		runs = c.fetchGiteaServiceRuns(ctx, cfg, ref.Owner, ref.Name)
		latestTag = c.fetchGiteaLatestTag(ctx, cfg, ref.Owner, ref.Name)
		readFile = func(filePath, branch string) ([]byte, error) {
			return c.fetchGiteaFileFor(ctx, cfg, ref.Owner, ref.Name, filePath, branch)
		}
	}

	if _, hasMain := branches["main"]; !hasMain {
		if _, hasMaster := branches["master"]; hasMaster {
			svc.Prod.Branch = "master"
		}
	}

	manifestTitle := ""
	readBranchVersion := func(branch string) string {
		if raw, err := readFile("manifest.yaml", branch); err == nil {
			ver, disp, desc := parseManifestYAMLFields(raw)
			if disp != "" && manifestTitle == "" {
				manifestTitle = disp
			}
			if desc != "" && svc.Description == "" {
				svc.Description = desc
			}
			if ver != "" {
				return ver
			}
		}
		if raw, err := readFile("package.json", branch); err == nil {
			ver, desc := parsePackageJSONVersion(raw)
			if desc != "" && svc.Description == "" {
				svc.Description = desc
			}
			if ver != "" {
				return ver
			}
		}
		if raw, err := readFile("lerna.json", branch); err == nil {
			if ver := parseLernaJSONVersion(raw); ver != "" {
				return ver
			}
		}
		if raw, err := readFile("packages/"+ref.Name+"/package.json", branch); err == nil {
			if ver, _ := parsePackageJSONVersion(raw); ver != "" {
				return ver
			}
		}
		return ""
	}

	fillBranch := func(cs *ContourState) {
		if b, ok := branches[cs.Branch]; ok {
			cs.GitSHA = shortSHA(b.Commit.ID)
			cs.GitCommitMessage = firstLine(b.Commit.Message)
			cs.GitCommitAt = b.Commit.Timestamp
			cs.GitVersion = readBranchVersion(cs.Branch)
			if cs.GitVersion == "" && cs.Contour == "prod" && latestTag != "" {
				cs.GitVersion = latestTag
			}
		}
		if runs != nil && runs[cs.Branch] != nil {
			cs.LatestCI = runs[cs.Branch]
		}
	}

	fillBranch(&svc.Dev)
	fillBranch(&svc.Testnet)
	fillBranch(&svc.Prod)

	if checkVer := pickBestLegalCheckVersion(svc.Dev.GitVersion, svc.Testnet.GitVersion, svc.Prod.GitVersion, latestTag); checkVer != "" {
		svc.LegalVersion = c.fetchLegalVersionCheck(ctx, cfg.CoreProdURL, svc.RepoURL, checkVer)
	}

	if manifestTitle != "" {
		svc.Title = fmt.Sprintf("Плагин %s (%s)", manifestTitle, ref.Name)
	} else if svc.LegalVersion != nil && strings.TrimSpace(svc.LegalVersion.ComponentTitle) != "" {
		svc.Title = stripTrailingVersion(svc.LegalVersion.ComponentTitle)
	}

	return svc
}
