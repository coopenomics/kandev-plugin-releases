package internal

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// EvaluateMatrix computes traffic-light colors, blockers, drift durations, and summary counts.
func EvaluateMatrix(ctx context.Context, store *Store, m *ReleaseMatrix, now time.Time) {
	activeDrifts := make(map[string]bool)

	// Pass 1: identify drift keys so SQLite can persist first_seen_at across polls.
	collectAppDrifts := func(app *ComponentRelease) {
		for _, cs := range []*ContourState{&app.Dev, &app.Testnet, &app.Prod} {
			if hasAppDrift(cs) {
				activeDrifts[driftKey(app.ID, cs.Contour, "drift")] = true
			}
			if cs.ModerationPending != "" {
				activeDrifts[driftKey(app.ID, cs.Contour, "moderation")] = true
			}
		}
	}
	if hasCoreDrift(&m.Core.Testnet) {
		activeDrifts[driftKey("mono", "testnet", "drift")] = true
	}
	if hasCoreDrift(&m.Core.Prod) {
		activeDrifts[driftKey("mono", "prod", "drift")] = true
	}
	for i := range m.Apps {
		collectAppDrifts(&m.Apps[i])
	}

	firstSeen, _ := store.SyncDriftStates(ctx, activeDrifts, now)

	// Pass 2: evaluate each app first so core can count apps waiting on mono -dev SDK.
	appsWaitingCore := 0
	for i := range m.Apps {
		evaluateApp(&m.Apps[i], m.Npm, firstSeen, now)
		for _, bl := range m.Apps[i].Blockers {
			if bl.Kind == "dev_sdk_waiting_core" || bl.Kind == "dev_sdk_blocked_main" {
				appsWaitingCore++
				break
			}
		}
	}

	// Evaluate core mono.
	evaluateCore(&m.Core, m.Npm, appsWaitingCore, firstSeen, now)

	// Summary counts across core + all apps.
	all := make([]ComponentRelease, 0, 1+len(m.Apps))
	all = append(all, m.Core)
	all = append(all, m.Apps...)

	var sum MatrixSummary
	sum.Total = len(all)
	for _, c := range all {
		switch c.OverallColor {
		case ColorRed:
			sum.RedCount++
		case ColorYellow:
			sum.YellowCount++
		case ColorBlue:
			sum.BlueCount++
		default:
			sum.GreenCount++
		}
		if len(c.Blockers) > 0 {
			sum.BlockedCount++
		}
	}
	m.Summary = sum
}

func driftKey(id, contour, kind string) string {
	return id + "|" + contour + "|" + kind
}

func isCIRunning(ci *CIRunInfo) bool {
	if ci == nil {
		return false
	}
	return ci.Status == "running" || ci.Status == "waiting" || ci.Status == "queued" || ci.Status == "in_progress"
}

func isCIFailed(ci *CIRunInfo) bool {
	if ci == nil {
		return false
	}
	return ci.Status == "failure" || ci.Status == "timed_out"
}

func hasAppDrift(cs *ContourState) bool {
	if isCIRunning(cs.LatestCI) {
		return false
	}
	if cs.ModerationPending != "" {
		return false
	}
	if cs.GitVersion == "" || cs.CatalogVersion == "" {
		return false
	}
	if cs.Contour == "dev" {
		// dev catalog uses "<next-patch>-dev.<run>"; drift is checked via CI failure instead.
		return false
	}
	return normalizeVer(cs.GitVersion) != normalizeVer(cs.CatalogVersion)
}

func hasCoreDrift(cs *ContourState) bool {
	if isCIRunning(cs.LatestCI) {
		return false
	}
	if cs.GitVersion == "" || cs.LiveVersion == "" {
		return false
	}
	return normalizeVer(cs.GitVersion) != normalizeVer(cs.LiveVersion)
}

func normalizeVer(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func evaluateApp(app *ComponentRelease, npm NpmDistTags, firstSeen map[string]time.Time, now time.Time) {
	app.Blockers = nil

	// Check -dev mono SDK dependencies on dev and main branches.
	hasDevSDKOnDev := false
	hasDevSDKOnMain := false
	devSDKVer := ""
	for _, dep := range app.DevSDKDeps {
		if dep.Branch == "main" {
			hasDevSDKOnMain = true
			if devSDKVer == "" {
				devSDKVer = dep.Version
			}
		} else {
			hasDevSDKOnDev = true
			if devSDKVer == "" {
				devSDKVer = dep.Version
			}
		}
	}

	// Determine effective version on each contour (prefer catalog version if present, fallback to git).
	devVer := effectiveAppVer(&app.Dev)
	testVer := effectiveAppVer(&app.Testnet)
	prodVer := effectiveAppVer(&app.Prod)

	// Evaluate each contour cell.
	evalContour := func(cs *ContourState) {
		if isCIRunning(cs.LatestCI) {
			cs.Color = ColorBlue
			cs.Reason = fmt.Sprintf("Сборка %s выполняется", cs.LatestCI.Workflow)
			return
		}
		if isCIFailed(cs.LatestCI) {
			cs.Color = ColorRed
			cs.Reason = fmt.Sprintf("Упал CI (%s #%d)", cs.LatestCI.Workflow, cs.LatestCI.RunNumber)
			app.Blockers = append(app.Blockers, Blocker{
				Kind:     "ci_failed",
				Severity: "critical",
				Contour:  cs.Contour,
				Label:    fmt.Sprintf("CI упал (%s)", cs.Contour),
				Details:  fmt.Sprintf("Workflow %s на ветке %s завершился с ошибкой.", cs.LatestCI.Workflow, cs.Branch),
				URL:      cs.LatestCI.URL,
			})
			return
		}
		if cs.ModerationPending != "" {
			cs.Color = ColorYellow
			cs.Reason = fmt.Sprintf("Ожидает модерации (%s)", cs.ModerationPending)
			if t, ok := firstSeen[driftKey(app.ID, cs.Contour, "moderation")]; ok {
				cs.DriftSince = t.UTC().Format(time.RFC3339)
				cs.DriftMinutes = int(now.Sub(t).Minutes())
			}
			app.Blockers = append(app.Blockers, Blocker{
				Kind:     "moderation_pending",
				Severity: "warning",
				Contour:  cs.Contour,
				Label:    fmt.Sprintf("Ждёт модерации (%s: %s)", cs.Contour, cs.ModerationPending),
				Details:  fmt.Sprintf("Заявка на выпуск %s находится в статусе SUBMITTED в каталоге %s.", cs.ModerationPending, cs.Contour),
			})
			return
		}
		if hasAppDrift(cs) {
			cs.DriftDetected = true
			if t, ok := firstSeen[driftKey(app.ID, cs.Contour, "drift")]; ok {
				cs.DriftSince = t.UTC().Format(time.RFC3339)
				cs.DriftMinutes = int(now.Sub(t).Minutes())
			}
			cs.Color = ColorRed
			cs.Reason = fmt.Sprintf("Рассинхрон: git %s ≠ каталог %s", cs.GitVersion, cs.CatalogVersion)
			app.Blockers = append(app.Blockers, Blocker{
				Kind:     "catalog_drift",
				Severity: "critical",
				Contour:  cs.Contour,
				Label:    fmt.Sprintf("Не дошло до каталога (%s)", cs.Contour),
				Details:  fmt.Sprintf("Ветка %s указывает на %s, но в каталоге %s активна версия %s.", cs.Branch, cs.GitVersion, cs.Contour, cs.CatalogVersion),
			})
			return
		}

		// No CI failure / drift; evaluate promotion lag (yellow) vs synced (green).
		switch cs.Contour {
		case "dev":
			if devVer == "" {
				cs.Color = ColorGray
				cs.Reason = "Нет данных dev"
			} else if isDevAhead(app) {
				cs.Color = ColorYellow
				cs.Reason = "Есть правки в dev, не выкачено в testnet"
			} else {
				cs.Color = ColorGreen
				cs.Reason = "Синхронизировано с testnet"
			}
		case "testnet":
			if testVer == "" {
				cs.Color = ColorGray
				cs.Reason = "Нет релиза в testnet"
			} else {
				cs.Color = ColorGreen
				cs.Reason = "Актуально в testnet"
			}
		case "prod":
			if prodVer == "" {
				if testVer != "" {
					cs.Color = ColorYellow
					cs.Reason = fmt.Sprintf("Есть в testnet (%s), нет в prod", testVer)
				} else {
					cs.Color = ColorGray
					cs.Reason = "Не опубликовано в prod"
				}
			} else if testVer != "" && normalizeVer(testVer) != normalizeVer(prodVer) {
				cs.Color = ColorYellow
				cs.Reason = fmt.Sprintf("Отстаёт от testnet (%s → %s)", prodVer, testVer)
			} else {
				cs.Color = ColorGreen
				cs.Reason = "Совпадает с testnet"
			}
		}
	}

	evalContour(&app.Dev)
	evalContour(&app.Testnet)
	evalContour(&app.Prod)

	// Blocker: mono -dev dependencies.
	if hasDevSDKOnMain {
		app.Prod.Color = ColorRed
		app.Prod.Reason = fmt.Sprintf("Заблокировано -dev пакетами mono (%s)", devSDKVer)
		app.Blockers = append(app.Blockers, Blocker{
			Kind:     "dev_sdk_blocked_main",
			Severity: "critical",
			Contour:  "prod",
			Label:    fmt.Sprintf("Блокер -dev SDK в main (%s)", devSDKVer),
			Details:  fmt.Sprintf("Ветка main содержит пакеты mono %s; боевой каталог отклоняет -dev зависимости (актуальный latest: %s).", devSDKVer, npm.Latest),
		})
	} else if hasDevSDKOnDev {
		app.Blockers = append(app.Blockers, Blocker{
			Kind:     "dev_sdk_waiting_core",
			Severity: "info",
			Contour:  "dev",
			Label:    fmt.Sprintf("Ждёт ядро (%s)", devSDKVer),
			Details:  fmt.Sprintf("Ветка dev использует промежуточные пакеты mono %s (npm latest: %s). Выход в prod возможен после выпуска стабильного ядра.", devSDKVer, npm.Latest),
		})
	}

	app.OverallColor = worstColor(app.Dev.Color, app.Testnet.Color, app.Prod.Color)
	app.NeedsAction = app.OverallColor == ColorRed || app.OverallColor == ColorYellow || len(app.Blockers) > 0
	app.SummaryBrief = buildSummaryBrief(app)
}

func isDevAhead(app *ComponentRelease) bool {
	if app.Dev.GitSHA != "" && app.Testnet.GitSHA != "" && app.Dev.GitSHA != app.Testnet.GitSHA {
		return true
	}
	if app.Dev.CatalogVersion != "" && strings.Contains(app.Dev.CatalogVersion, "-dev.") {
		// Compare base semver against testnet catalog/git version.
		baseDev := strings.SplitN(normalizeVer(app.Dev.CatalogVersion), "-", 2)[0]
		testBase := normalizeVer(effectiveAppVer(&app.Testnet))
		if testBase != "" && baseDev != testBase {
			return true
		}
	}
	return false
}

func effectiveAppVer(cs *ContourState) string {
	if cs.CatalogVersion != "" {
		return cs.CatalogVersion
	}
	return cs.GitVersion
}

func evaluateCore(core *ComponentRelease, npm NpmDistTags, appsWaitingCore int, firstSeen map[string]time.Time, now time.Time) {
	core.Blockers = nil

	// Dev contour for core.
	if core.Dev.GitSHA != "" && core.Testnet.GitSHA != "" && core.Dev.GitSHA != core.Testnet.GitSHA {
		core.Dev.Color = ColorYellow
		core.Dev.Reason = "Есть новые коммиты в dev (не в testnet)"
	} else if npm.Dev != "" && npm.Latest != "" && !strings.HasPrefix(npm.Dev, npm.Latest) {
		core.Dev.Color = ColorYellow
		core.Dev.Reason = fmt.Sprintf("В npm есть dev-пакеты %s (latest: %s)", npm.Dev, npm.Latest)
	} else {
		core.Dev.Color = ColorGreen
		core.Dev.Reason = "Синхронизировано с testnet"
	}

	evalCoreContour := func(cs *ContourState) {
		if isCIRunning(cs.LatestCI) {
			cs.Color = ColorBlue
			cs.Reason = fmt.Sprintf("Идёт %s", cs.LatestCI.Workflow)
			return
		}
		if isCIFailed(cs.LatestCI) {
			cs.Color = ColorRed
			cs.Reason = fmt.Sprintf("Упал CI (%s)", cs.LatestCI.Workflow)
			core.Blockers = append(core.Blockers, Blocker{
				Kind:     "ci_failed",
				Severity: "critical",
				Contour:  cs.Contour,
				Label:    fmt.Sprintf("CI ядра упал (%s)", cs.Contour),
				Details:  fmt.Sprintf("Workflow %s на ветке %s завершился ошибкой.", cs.LatestCI.Workflow, cs.Branch),
				URL:      cs.LatestCI.URL,
			})
			return
		}
		if hasCoreDrift(cs) {
			cs.DriftDetected = true
			if t, ok := firstSeen[driftKey("mono", cs.Contour, "drift")]; ok {
				cs.DriftSince = t.UTC().Format(time.RFC3339)
				cs.DriftMinutes = int(now.Sub(t).Minutes())
			}
			cs.Color = ColorRed
			cs.Reason = fmt.Sprintf("Рассинхрон деплоя: git %s ≠ узел %s", cs.GitVersion, cs.LiveVersion)
			core.Blockers = append(core.Blockers, Blocker{
				Kind:     "core_deploy_drift",
				Severity: "critical",
				Contour:  cs.Contour,
				Label:    fmt.Sprintf("Деплой ядра не дошёл (%s)", cs.Contour),
				Details:  fmt.Sprintf("Ветка %s указывает на %s, но живой /version узла отвечает %s.", cs.Branch, cs.GitVersion, cs.LiveVersion),
			})
			return
		}
		if cs.LiveError != "" {
			cs.Color = ColorYellow
			cs.Reason = fmt.Sprintf("Узел /version недоступен (%s)", cs.LiveError)
			return
		}
		if cs.Contour == "prod" && core.Testnet.GitVersion != "" && cs.GitVersion != "" && normalizeVer(core.Testnet.GitVersion) != normalizeVer(cs.GitVersion) {
			cs.Color = ColorYellow
			cs.Reason = fmt.Sprintf("Отстаёт от testnet (%s → %s)", cs.GitVersion, core.Testnet.GitVersion)
			return
		}
		cs.Color = ColorGreen
		if cs.LiveVersion != "" {
			cs.Reason = fmt.Sprintf("На узле %s (совпадает с веткой)", cs.LiveVersion)
		} else {
			cs.Reason = "Синхронизировано"
		}
	}

	evalCoreContour(&core.Testnet)
	evalCoreContour(&core.Prod)

	if core.BlackboxGate != nil && isCIFailed(core.BlackboxGate) {
		core.Blockers = append(core.Blockers, Blocker{
			Kind:     "blackbox_pending",
			Severity: "warning",
			Contour:  "testnet",
			Label:    "Ворота blackbox красные",
			Details:  fmt.Sprintf("Последний прогон blackbox (%s) завершился ошибкой.", core.BlackboxGate.HeadSHA),
			URL:      core.BlackboxGate.URL,
		})
	} else if core.BlackboxGate != nil && isCIRunning(core.BlackboxGate) {
		core.Blockers = append(core.Blockers, Blocker{
			Kind:     "blackbox_pending",
			Severity: "info",
			Contour:  "testnet",
			Label:    "Идут ворота blackbox",
			Details:  "Проверка blackbox выполняется на GitHub Actions.",
			URL:      core.BlackboxGate.URL,
		})
	}

	if appsWaitingCore > 0 {
		core.Blockers = append(core.Blockers, Blocker{
			Kind:     "core_waiting_apps",
			Severity: "info",
			Contour:  "dev",
			Label:    fmt.Sprintf("Приложений на -dev SDK: %d", appsWaitingCore),
			Details:  fmt.Sprintf("%d приложений в dev уже используют пакеты mono %s и ждут стабильного выпуска ядра.", appsWaitingCore, npm.Dev),
		})
	}

	core.OverallColor = worstColor(core.Dev.Color, core.Testnet.Color, core.Prod.Color)
	core.NeedsAction = core.OverallColor == ColorRed || core.OverallColor == ColorYellow || len(core.Blockers) > 0
	core.SummaryBrief = buildSummaryBrief(core)
}

func worstColor(colors ...CellColor) CellColor {
	rank := func(c CellColor) int {
		switch c {
		case ColorRed:
			return 4
		case ColorBlue:
			return 3
		case ColorYellow:
			return 2
		case ColorGreen:
			return 1
		default:
			return 0
		}
	}
	best := ColorGray
	for _, c := range colors {
		if rank(c) > rank(best) {
			best = c
		}
	}
	return best
}

func buildSummaryBrief(c *ComponentRelease) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("%s (%s)", c.Title, c.ID))
	parts = append(parts, fmt.Sprintf("dev: git=%s cat=%s [%s]", dash(c.Dev.GitVersion), dash(c.Dev.CatalogVersion), c.Dev.Color))
	parts = append(parts, fmt.Sprintf("testnet: git=%s cat=%s live=%s [%s]", dash(c.Testnet.GitVersion), dash(c.Testnet.CatalogVersion), dash(c.Testnet.LiveVersion), c.Testnet.Color))
	parts = append(parts, fmt.Sprintf("prod: git=%s cat=%s live=%s [%s]", dash(c.Prod.GitVersion), dash(c.Prod.CatalogVersion), dash(c.Prod.LiveVersion), c.Prod.Color))
	if len(c.Blockers) > 0 {
		labels := make([]string, 0, len(c.Blockers))
		for _, b := range c.Blockers {
			labels = append(labels, b.Label)
		}
		parts = append(parts, "блокеры: "+strings.Join(labels, "; "))
	}
	return strings.Join(parts, " | ")
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
