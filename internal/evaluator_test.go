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
