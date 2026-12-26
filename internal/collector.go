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
func (c *Collector) Collect(ctx context.Context, cfg PluginConfig) *ReleaseMatrix {
	started := time.Now()
	m := &ReleaseMatrix{
		GeneratedAt: started.UTC(),
		Catalogs:    make([]CatalogProbeStatus, 0, 3),
		Apps:        make([]ComponentRelease, 0),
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

	// Parallel inspect mono + all app-* repos with bounded concurrency.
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

	inspectWg.Wait()

	// Merge apps discovered only via catalogs (e.g. if Gitea token not set yet).
	seenPkg := make(map[string]bool)
	for _, app := range inspectedApps {
		if app.ID != "" {
			seenPkg[app.ID] = true
			m.Apps = append(m.Apps, app)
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
