package internal

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestEvaluateMatrix_FourSilentFailuresAndPrometheus(t *testing.T) {
	now := time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC)
	m := &ReleaseMatrix{
		GeneratedAt: now,
		Npm:         NpmDistTags{Latest: "3.2.23", Dev: "3.2.24-dev.114"},
		Catalogs: []CatalogProbeStatus{
			{Contour: "dev", URL: "https://catalog-dev.blago.coop", Status: "ok", ItemCount: 9},
			{Contour: "testnet", URL: "https://catalog-test.blago.coop", Status: "ok", ItemCount: 9},
			{Contour: "prod", URL: "https://catalog.blago.coop", Status: "ok", ItemCount: 9},
		},
		Core: ComponentRelease{
			ID: "mono", Kind: "core", Slug: "mono", RepoName: "mono", Title: "Ядро mono",
			Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "3.2.24", GitSHA: "aaaa1111"},
			Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "3.2.23", GitSHA: "bbbb2222", LiveVersion: "3.2.23"},
			Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "3.2.24", GitSHA: "cccc3333", LiveVersion: "3.2.23"},
		},
		Apps: []ComponentRelease{
			{
				ID: "@voskhod/chatcoop", Kind: "app", Slug: "chatcoop", RepoName: "app-chatcoop", Title: "Стол связи",
				Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.1.19", GitSHA: "1111"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.1.19", GitSHA: "1111", CatalogVersion: "0.1.19"},
				Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "0.1.19", GitSHA: "1111", CatalogVersion: "0.1.18"},
				DevSDKDeps: []DevSDKDependency{
					{Branch: "main", File: "backend/package.json", Package: "@coopenomics/extension-sdk", Version: "3.2.24-dev.114"},
				},
			},
			{
				ID: "@voskhod/marketplace", Kind: "app", Slug: "marketplace", RepoName: "app-marketplace", Title: "Стол заказов",
				Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.2.35", GitSHA: "2222"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.2.35", GitSHA: "2222", CatalogVersion: "0.2.35", LatestCI: &CIRunInfo{Workflow: "release.yml", Status: "failure", RunNumber: 42}},
				Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "0.2.34", GitSHA: "3333", CatalogVersion: "0.2.34", ModerationPending: "0.2.35"},
			},
			{
				ID: "@voskhod/greetings", Kind: "app", Slug: "greetings", RepoName: "app-greetings", Title: "Приветствие",
				Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.1.18", GitSHA: "4444"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.1.18", GitSHA: "4444", CatalogVersion: "0.1.18"},
				Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "0.1.18", GitSHA: "4444", CatalogVersion: "0.1.18"},
			},
		},
	}

	EvaluateMatrix(context.Background(), nil, m, now)

	// 1. Core deploy drift (git 3.2.24 != live 3.2.23) -> red
	if m.Core.Prod.Color != ColorRed || !m.Core.Prod.DriftDetected {
		t.Fatalf("expected core prod red drift, got color=%s drift=%v", m.Core.Prod.Color, m.Core.Prod.DriftDetected)
	}
	// 2. Chatcoop blocked by -dev SDK on main + catalog drift -> red
	if m.Apps[0].Prod.Color != ColorRed {
		t.Fatalf("expected chatcoop prod red, got %s", m.Apps[0].Prod.Color)
	}
	// 3. Marketplace CI failure on testnet (red) + moderation pending on prod (yellow)
	if m.Apps[1].Testnet.Color != ColorRed {
		t.Fatalf("expected marketplace testnet red CI failure, got %s", m.Apps[1].Testnet.Color)
	}
	if m.Apps[1].Prod.Color != ColorYellow {
		t.Fatalf("expected marketplace prod yellow moderation, got %s", m.Apps[1].Prod.Color)
	}
	// 4. Greetings fully synced -> green
	if m.Apps[2].OverallColor != ColorGreen {
		t.Fatalf("expected greetings overall green, got %s", m.Apps[2].OverallColor)
	}

	// Prometheus output contains all key alert metrics
	prom := RenderPrometheusMetrics(m)
	for _, metric := range []string{
		"blago_release_monitor_last_success_timestamp_seconds",
		`blago_release_core_deploy_drift_seconds{contour="prod",git_version="3.2.24",live_version="3.2.23"} 60`,
		`blago_release_dev_sdk_blocked_main{component="@voskhod/chatcoop"} 1`,
		`blago_release_ci_failed{component="@voskhod/marketplace",kind="app",contour="testnet"} 1`,
		`blago_release_moderation_pending_seconds{component="@voskhod/marketplace",contour="prod"} 60`,
	} {
		if !strings.Contains(prom, metric) {
			t.Fatalf("missing expected metric %q in:\n%s", metric, prom)
		}
	}
}

func TestEvaluateMatrix_LocalDevAndAuditAll(t *testing.T) {
	now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	m := &ReleaseMatrix{
		GeneratedAt: now,
		Npm:         NpmDistTags{Latest: "3.2.23", Dev: "3.2.24-dev.114"},
		Core: ComponentRelease{
			ID: "mono", Kind: "core", Slug: "mono", RepoName: "mono", Title: "Ядро mono",
			Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "3.2.23", GitSHA: "aaaa", GitCommitMessage: "feat: real work"},
			Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "3.2.23", GitSHA: "bbbb", LiveVersion: "3.2.23"},
			Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "3.2.23", GitSHA: "bbbb", LiveVersion: "3.2.23"},
		},
		Apps: []ComponentRelease{
			{
				// Released straight from local dev mode to testnet & prod (local dev catalog still has older -dev build, dev branch only has sdk bot bump).
				ID: "@voskhod/marketplace", Kind: "app", Slug: "marketplace", RepoName: "app-marketplace", Title: "Стол заказов",
				Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.2.35", GitSHA: "devsha1", GitCommitMessage: "chore(deps): пакеты mono 3.2.24-dev.114", CatalogVersion: "0.2.30-dev.313"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.2.35", GitSHA: "testsha1", CatalogVersion: "0.2.35"},
				Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "0.2.35", GitSHA: "testsha1", CatalogVersion: "0.2.35"},
				DevSDKDeps: []DevSDKDependency{
					{Branch: "dev", File: "backend/package.json", Package: "@coopenomics/extension-sdk", Version: "3.2.24-dev.114"},
				},
			},
			{
				// Local dev catalog has next-patch -dev.N while git is same base version and only sdk bot bumped dev.
				ID: "@voskhod/autoboard", Kind: "app", Slug: "autoboard", RepoName: "app-autoboard", Title: "Совет",
				Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.1.12", GitSHA: "devsha2", GitCommitMessage: "chore(deps): пакеты mono 3.2.24-dev.114", CatalogVersion: "0.1.13-dev.126"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.1.12", GitSHA: "testsha2", CatalogVersion: "0.1.12"},
				Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "0.1.12", GitSHA: "testsha2", CatalogVersion: "0.1.12"},
			},
			{
				// Real unreleased feature commit on dev -> yellow.
				ID: "@voskhod/chatcoop", Kind: "app", Slug: "chatcoop", RepoName: "app-chatcoop", Title: "Стол связи",
				Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.1.19", GitSHA: "devsha3", GitCommitMessage: "feat: новая кнопка в чате", CatalogVersion: "0.1.20-dev.10"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.1.19", GitSHA: "testsha3", CatalogVersion: "0.1.19"},
				Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "0.1.19", GitSHA: "testsha3", CatalogVersion: "0.1.19"},
			},
			{
				// Dev-only sandbox fixture -> gray, not counted as green.
				ID: "@voskhod/testapp1", Kind: "app", Slug: "testapp1", RepoName: "app-testapp1", Title: "testapp1",
				Dev:     ContourState{Contour: "dev", Branch: "dev", CatalogVersion: "0.1.0"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet"},
				Prod:    ContourState{Contour: "prod", Branch: "main"},
			},
		},
	}

	EvaluateMatrix(context.Background(), nil, m, now)

	if m.Apps[0].Dev.Color != ColorGreen || m.Apps[0].OverallColor != ColorGreen {
		t.Fatalf("marketplace with local -dev older build and bot bump should be green, got dev=%s overall=%s reason=%s", m.Apps[0].Dev.Color, m.Apps[0].OverallColor, m.Apps[0].Dev.Reason)
	}
	if m.Apps[0].NeedsAction {
		t.Fatalf("marketplace with only info dev_sdk_waiting_core should not set NeedsAction")
	}
	if m.Apps[1].Dev.Color != ColorGreen || m.Apps[1].OverallColor != ColorGreen {
		t.Fatalf("autoboard with local -dev prerelease and bot bump should be green, got dev=%s overall=%s", m.Apps[1].Dev.Color, m.Apps[1].OverallColor)
	}
	if m.Apps[2].Dev.Color != ColorYellow {
		t.Fatalf("chatcoop with real feature commit on dev should be yellow, got %s", m.Apps[2].Dev.Color)
	}
	if m.Apps[3].Dev.Color != ColorGray || m.Apps[3].OverallColor != ColorGray {
		t.Fatalf("dev-only sandbox fixture should be gray, got dev=%s overall=%s", m.Apps[3].Dev.Color, m.Apps[3].OverallColor)
	}
	if m.Summary.GreenCount != 2 {
		t.Fatalf("expected 2 green components (marketplace, autoboard), got %d", m.Summary.GreenCount)
	}

	prompt := buildAuditAllPrompt(m, LaunchAgentRequest{TargetID: "all", Preset: "audit_all", UserNote: "Дай план на вечер"})
	for _, want := range []string{"Полный снимок матрицы релизов", "@voskhod/marketplace", "@voskhod/chatcoop", "@voskhod/testapp1", "Дай план на вечер", "Что обновлять не требуется"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("audit_all prompt missing %q", want)
		}
	}

	// Ensure UTF-8 rune truncation in firstLine never produces invalid UTF-8.
	longRu := strings.Repeat("Кириллица ", 20)
	trimmed := firstLine(longRu)
	if !strings.HasSuffix(trimmed, "…") || len([]rune(trimmed)) != 121 {
		t.Fatalf("unexpected rune truncation: len=%d val=%q", len([]rune(trimmed)), trimmed)
	}
}

func TestEvaluateCore_SyncedBranchesStayGreenDespiteNpmDevTag(t *testing.T) {
	now := time.Date(2026, 12, 24, 7, 0, 0, 0, time.UTC)
	m := &ReleaseMatrix{
		GeneratedAt: now,
		Npm:         NpmDistTags{Latest: "3.2.23", Dev: "3.2.30-dev.128"},
		Core: ComponentRelease{
			ID: "mono", Kind: "core", Slug: "mono", RepoName: "mono", Title: "Ядро mono",
			Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "3.2.29", GitSHA: "939ff0a8", GitCommitMessage: "chore(release): publish"},
			Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "3.2.29", GitSHA: "939ff0a8", LiveVersion: "3.2.29"},
			Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "3.2.29", GitSHA: "939ff0a8", LiveVersion: "3.2.29"},
		},
		Apps: []ComponentRelease{
			{
				ID: "@voskhod/dadata", Kind: "app", Slug: "dadata", RepoName: "app-dadata", Title: "DaData",
				Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.2.10", GitSHA: "e3859f02", GitCommitMessage: "chore(deps): пакеты mono 3.2.30-dev.128"},
				Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.2.10", GitSHA: "f3d5ef83", CatalogVersion: "0.2.10"},
				Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "0.2.10", GitSHA: "f3d5ef83", CatalogVersion: "0.2.10"},
				DevSDKDeps: []DevSDKDependency{
					{Branch: "dev", File: "backend/package.json", Package: "@coopenomics/extension-sdk", Version: "3.2.30-dev.128"},
				},
			},
		},
	}

	EvaluateMatrix(context.Background(), nil, m, now)

	if m.Core.Dev.Color != ColorGreen || m.Core.OverallColor != ColorGreen {
		t.Fatalf("core with synced git SHAs must be green despite npm dev tag, got dev=%s overall=%s reason=%s", m.Core.Dev.Color, m.Core.OverallColor, m.Core.Dev.Reason)
	}
	if m.Core.NeedsAction {
		t.Fatalf("core with synced branches and only info blocker must not set NeedsAction")
	}
	if m.Summary.YellowCount != 0 {
		t.Fatalf("expected 0 yellow components, got %d", m.Summary.YellowCount)
	}
}

func TestEvaluateMatrix_LegalVersionGate(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m := &ReleaseMatrix{
		GeneratedAt: now,
		Core: ComponentRelease{
			ID: "mono", Kind: "core", Slug: "mono", RepoName: "mono", Title: "Ядро mono",
			Dev:          ContourState{Contour: "dev", Branch: "dev", GitVersion: "3.2.30", GitSHA: "aaaa"},
			Testnet:      ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "3.2.30", GitSHA: "aaaa", LiveVersion: "3.2.30"},
			Prod:         ContourState{Contour: "prod", Branch: "main", GitVersion: "3.2.30", GitSHA: "aaaa", LiveVersion: "3.2.30"},
			LegalVersion: &LegalVersionCheck{OK: true, Code: "OK", LegalVersion: "3.2", ReleaseVersion: "3.2.30", ComponentID: 12},
		},
		Apps: []ComponentRelease{
			{
				ID: "@voskhod/capital", Kind: "app", Slug: "capital", RepoName: "app-capital", Title: "Благорост",
				Dev:          ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.1.35", GitSHA: "1111"},
				Testnet:      ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.1.35", GitSHA: "1111", CatalogVersion: "0.1.35"},
				Prod:         ContourState{Contour: "prod", Branch: "main", GitVersion: "0.1.35", GitSHA: "1111", CatalogVersion: "0.1.35"},
				LegalVersion: &LegalVersionCheck{OK: false, Code: "VERSION_MISMATCH", LegalVersion: "1.0", ReleaseVersion: "0.1.35", ComponentID: 84, Message: "Расхождение"},
			},
			{
				ID: "@voskhod/chatcoop", Kind: "app", Slug: "chatcoop", RepoName: "app-chatcoop", Title: "Стол связи",
				Dev:          ContourState{Contour: "dev", Branch: "dev", GitVersion: "1.0.2", GitSHA: "2222"},
				Testnet:      ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "1.0.2", GitSHA: "2222", CatalogVersion: "1.0.2"},
				Prod:         ContourState{Contour: "prod", Branch: "main", GitVersion: "1.0.2", GitSHA: "2222", CatalogVersion: "1.0.2"},
				LegalVersion: &LegalVersionCheck{OK: false, Code: "COMPONENT_CLOSED", LegalVersion: "1.0", ReleaseVersion: "1.0.2", ComponentID: 79, ComponentStatus: "RESULT", Message: "Закрыт"},
			},
			{
				ID: "@voskhod/greetings", Kind: "app", Slug: "greetings", RepoName: "app-greetings", Title: "Приветствие",
				Dev:          ContourState{Contour: "dev", Branch: "dev", GitVersion: "0.1.18", GitSHA: "3333"},
				Testnet:      ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "0.1.18", GitSHA: "3333", CatalogVersion: "0.1.18"},
				Prod:         ContourState{Contour: "prod", Branch: "main", GitVersion: "0.1.18", GitSHA: "3333", CatalogVersion: "0.1.18"},
				LegalVersion: &LegalVersionCheck{OK: false, Code: "VERSIONING_DISABLED", Message: "Выключено"},
			},
		},
	}

	EvaluateMatrix(context.Background(), nil, m, now)

	if m.Core.OverallColor != ColorGreen || len(m.Core.Blockers) != 0 {
		t.Fatalf("core with OK legal version should stay green without blockers, got color=%s blockers=%d", m.Core.OverallColor, len(m.Core.Blockers))
	}
	if m.Apps[0].OverallColor != ColorYellow || !m.Apps[0].NeedsAction {
		t.Fatalf("app with VERSION_MISMATCH should be yellow + NeedsAction, got color=%s needs=%v", m.Apps[0].OverallColor, m.Apps[0].NeedsAction)
	}
	if len(m.Apps[0].Blockers) != 1 || m.Apps[0].Blockers[0].Kind != "legal_version_mismatch" {
		t.Fatalf("expected legal_version_mismatch blocker, got %+v", m.Apps[0].Blockers)
	}
	if m.Apps[1].OverallColor != ColorRed || !m.Apps[1].NeedsAction {
		t.Fatalf("app with COMPONENT_CLOSED should be red + NeedsAction, got color=%s needs=%v", m.Apps[1].OverallColor, m.Apps[1].NeedsAction)
	}
	if len(m.Apps[1].Blockers) != 1 || m.Apps[1].Blockers[0].Kind != "legal_component_closed" {
		t.Fatalf("expected legal_component_closed blocker, got %+v", m.Apps[1].Blockers)
	}
	if m.Apps[2].OverallColor != ColorGreen || len(m.Apps[2].Blockers) != 0 {
		t.Fatalf("app with VERSIONING_DISABLED must stay green without blockers, got color=%s blockers=%d", m.Apps[2].OverallColor, len(m.Apps[2].Blockers))
	}
}

func TestEvaluateServiceAndRepoRefParsing(t *testing.T) {
	ref1, ok := parseServiceRepoRef("C9S/parser2", "https://git.coopenomics.world", "C9S")
	if !ok || ref1.Provider != "gitea" || ref1.Owner != "C9S" || ref1.Name != "parser2" {
		t.Fatalf("unexpected gitea shorthand parse: %+v ok=%v", ref1, ok)
	}
	ref2, ok := parseServiceRepoRef("https://github.com/coopenomics/kandev-plugin-blago.git", "https://git.coopenomics.world", "C9S")
	if !ok || ref2.Provider != "github" || ref2.Owner != "coopenomics" || ref2.Name != "kandev-plugin-blago" {
		t.Fatalf("unexpected github url parse: %+v ok=%v", ref2, ok)
	}
	ref3, ok := parseServiceRepoRef("ssh://git@git.coopenomics.world:222/C9S/provider.git", "https://git.coopenomics.world", "C9S")
	if !ok || ref3.Provider != "gitea" || ref3.HTMLURL != "https://git.coopenomics.world/C9S/provider" {
		t.Fatalf("unexpected ssh url parse: %+v ok=%v", ref3, ok)
	}

	if got := pickBestLegalCheckVersion("1.8.4", "", "1.9.1"); got != "1.9.1" {
		t.Fatalf("expected 1.9.1 as highest semver, got %q", got)
	}
	if got := stripTrailingVersion("Облачный провайдер v1.1"); got != "Облачный провайдер" {
		t.Fatalf("unexpected stripped title: %q", got)
	}

	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	m := &ReleaseMatrix{
		GeneratedAt: now,
		Core: ComponentRelease{
			ID: "mono", Kind: "core", Slug: "mono", RepoName: "mono", Title: "Ядро mono",
			Dev:     ContourState{Contour: "dev", Branch: "dev", GitVersion: "3.2.39", GitSHA: "aaaa"},
			Testnet: ContourState{Contour: "testnet", Branch: "testnet", GitVersion: "3.2.39", GitSHA: "aaaa", LiveVersion: "3.2.39"},
			Prod:    ContourState{Contour: "prod", Branch: "main", GitVersion: "3.2.39", GitSHA: "aaaa", LiveVersion: "3.2.39"},
		},
		Apps: []ComponentRelease{
			{
				ID: "C9S/parser2", Kind: "service", Slug: "parser2", RepoName: "parser2", Title: "Индексер (parser2)",
				Dev:          ContourState{Contour: "dev", Branch: "dev", GitVersion: "1.8.4", GitSHA: "dev1"},
				Testnet:      ContourState{Contour: "testnet", Branch: "testnet"},
				Prod:         ContourState{Contour: "prod", Branch: "main", GitVersion: "1.9.1", GitSHA: "main1", LatestCI: &CIRunInfo{Workflow: "release.yml", Status: "failure", RunNumber: 54}},
				LegalVersion: &LegalVersionCheck{OK: true, Code: "OK", LegalVersion: "1.9", ReleaseVersion: "1.9.1", ComponentID: 41},
			},
			{
				ID: "coopenomics/kandev-plugin-blago", Kind: "service", Slug: "kandev-plugin-blago", RepoName: "kandev-plugin-blago", Title: "Плагин Благорост",
				Dev:          ContourState{Contour: "dev", Branch: "dev"},
				Testnet:      ContourState{Contour: "testnet", Branch: "testnet"},
				Prod:         ContourState{Contour: "prod", Branch: "main", GitVersion: "1.1.0", GitSHA: "p1", LatestCI: &CIRunInfo{Workflow: "Build", Status: "success", RunNumber: 79}},
				LegalVersion: &LegalVersionCheck{OK: true, Code: "OK", LegalVersion: "1.1", ReleaseVersion: "1.1.0", ComponentID: 84},
			},
		},
	}

	EvaluateMatrix(context.Background(), nil, m, now)

	if m.Apps[0].Prod.Color != ColorRed || m.Apps[0].Dev.Color != ColorYellow || m.Apps[0].Testnet.Color != ColorGray {
		t.Fatalf("unexpected parser2 colors: dev=%s test=%s prod=%s", m.Apps[0].Dev.Color, m.Apps[0].Testnet.Color, m.Apps[0].Prod.Color)
	}
	if m.Apps[1].OverallColor != ColorGreen || m.Apps[1].NeedsAction {
		t.Fatalf("kandev-plugin-blago with green main CI and OK legal version should be green, got %s needs=%v", m.Apps[1].OverallColor, m.Apps[1].NeedsAction)
	}

	prom := RenderPrometheusMetrics(m)
	if !strings.Contains(prom, `blago_release_ci_failed{component="C9S/parser2",kind="service",contour="prod"} 1`) {
		t.Fatalf("expected service ci_failed metric in:\n%s", prom)
	}
	if strings.Contains(prom, `blago_release_core_deploy_drift_seconds{contour="prod",git_version="1.9.1"`) {
		t.Fatalf("service must not emit core_deploy_drift_seconds metric")
	}

	prompt := buildAuditAllPrompt(m, LaunchAgentRequest{TargetID: "all", Preset: "audit_all"})
	if !strings.Contains(prompt, "### Сервисы и плагины") || !strings.Contains(prompt, "C9S/parser2") {
		t.Fatalf("audit prompt missing services section")
	}
}
