package internal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/pluginsdk"
)

// LaunchAgentResult returns the created BLAGODEV task ID and title.
type LaunchAgentResult struct {
	TaskID string `json:"task_id"`
	Title  string `json:"title"`
}

// LaunchAgent creates a BLAGODEV task preloaded with full release context and starts the agent.
func (p *ReleasesPlugin) LaunchAgent(ctx context.Context, workspaceID string, req LaunchAgentRequest) (*LaunchAgentResult, error) {
	host := p.Host()
	if host == nil {
		return nil, errors.New("plugin host is not connected")
	}

	matrix := p.GetCachedMatrix(ctx)
	if matrix == nil {
		return nil, errors.New("снимок релизов ещё не собран — обновите экран и повторите")
	}
	target := findComponent(matrix, req.TargetID)
	if target == nil {
		return nil, fmt.Errorf("компонент %q не найден в матрице релизов", req.TargetID)
	}

	workflowID := strings.TrimSpace(req.WorkflowID)
	if workflowID == "" {
		wfs, _, err := host.Workflows().List(ctx, workspaceID, pluginsdk.Page{Limit: 100})
		if err != nil || len(wfs) == 0 {
			return nil, errors.New("не найден рабочий процесс в пространстве")
		}
		workflowID = wfs[0].ID
		for _, wf := range wfs {
			low := strings.ToLower(wf.Name)
			if strings.Contains(low, "быстр") || strings.Contains(low, "fast") || strings.Contains(low, "dev") {
				workflowID = wf.ID
				break
			}
		}
	}

	repoID := strings.TrimSpace(req.RepositoryID)
	if repoID == "" {
		repos, _, _ := host.Repositories().List(ctx, workspaceID, pluginsdk.Page{Limit: 200})
		repoID = matchWorkspaceRepo(repos, target)
	}
	var taskRepos []pluginsdk.PluginTaskRepository
	if repoID != "" {
		taskRepos = append(taskRepos, pluginsdk.PluginTaskRepository{RepositoryID: repoID})
	}

	title := buildLaunchTitle(target, req)
	desc := buildLaunchPrompt(matrix, target, req)

	input := pluginsdk.CreateTaskInput{
		WorkspaceID:  workspaceID,
		WorkflowID:   workflowID,
		Title:        title,
		Description:  desc,
		StartAgent:   true,
		Repositories: taskRepos,
		Metadata: map[string]any{
			"source":          "kandev-plugin-releases",
			"release_target":  target.ID,
			"release_contour": req.Contour,
			"release_preset":  req.Preset,
		},
	}
	if ap := strings.TrimSpace(req.AgentProfileID); ap != "" {
		input.Launch = &pluginsdk.PluginTaskLaunchOptions{AgentProfileID: &ap}
	}

	created, err := host.Tasks().Create(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("не удалось создать задачу агента: %w", err)
	}
	return &LaunchAgentResult{
		TaskID: created.ID,
		Title:  created.Title,
	}, nil
}

func matchWorkspaceRepo(repos []pluginsdk.Repository, target *ComponentRelease) string {
	wantName := strings.ToLower(strings.TrimSpace(target.RepoName))
	wantSlug := strings.ToLower(strings.TrimSpace(target.Slug))
	for _, r := range repos {
		name := strings.ToLower(strings.TrimSpace(r.Name))
		provName := strings.ToLower(strings.TrimSpace(r.ProviderName))
		url := strings.ToLower(strings.TrimSpace(r.RemoteURL))
		if wantName != "" && (name == wantName || provName == wantName || strings.HasSuffix(name, "/"+wantName) || strings.HasSuffix(url, "/"+wantName+".git") || strings.HasSuffix(url, "/"+wantName)) {
			return r.ID
		}
	}
	for _, r := range repos {
		name := strings.ToLower(strings.TrimSpace(r.Name))
		if wantSlug != "" && strings.Contains(name, wantSlug) {
			return r.ID
		}
	}
	return ""
}

func buildLaunchTitle(target *ComponentRelease, req LaunchAgentRequest) string {
	contour := strings.TrimSpace(req.Contour)
	action := "Релиз"
	switch req.Preset {
	case "investigate":
		action = "Разбор обрыва релиза"
	case "promote_testnet":
		action = "Выкатка в testnet"
	case "promote_prod":
		action = "Выкатка в prod"
	case "sync_core":
		action = "Синхронизация с ядром"
	}
	title := fmt.Sprintf("[Релиз] %s %s", action, target.Slug)
	if contour != "" && req.Preset == "investigate" {
		title = fmt.Sprintf("[Релиз] %s %s (%s)", action, target.Slug, contour)
	}
	runes := []rune(title)
	if len(runes) > 60 {
		return string(runes[:57]) + "..."
	}
	return title
}

func buildLaunchPrompt(m *ReleaseMatrix, target *ComponentRelease, req LaunchAgentRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Контекст с экрана «Релизы» (%s)\n\n", m.GeneratedAt.Format("2006-01-02 15:04 UTC"))
	fmt.Fprintf(&b, "- **Компонент:** %s (`%s`, репозиторий `%s`)\n", target.Title, target.ID, target.RepoName)
	if target.RepoURL != "" {
		fmt.Fprintf(&b, "- **Репозиторий:** %s\n", target.RepoURL)
	}
	fmt.Fprintf(&b, "- **npm ядра mono:** latest=`%s`, dev=`%s`\n", dash(m.Npm.Latest), dash(m.Npm.Dev))
	fmt.Fprintf(&b, "- **Целевой контур:** `%s` | **Сценарий:** `%s`\n\n", dash(req.Contour), dash(req.Preset))

	b.WriteString("### Снимок версий\n")
	writeContour := func(cs ContourState) {
		fmt.Fprintf(&b, "- **%s** (`%s`, цвет `%s`): git=`%s` (`%s`), каталог=`%s`, узел=`%s` — %s\n",
			cs.Contour, cs.Branch, cs.Color, dash(cs.GitVersion), dash(cs.GitSHA), dash(cs.CatalogVersion), dash(cs.LiveVersion), cs.Reason)
		if cs.LatestCI != nil {
			fmt.Fprintf(&b, "  - CI `%s` #%d: `%s` (%s)\n", cs.LatestCI.Workflow, cs.LatestCI.RunNumber, cs.LatestCI.Status, cs.LatestCI.URL)
		}
		if cs.ModerationPending != "" {
			fmt.Fprintf(&b, "  - Очередь модерации: `SUBMITTED` версия `%s`\n", cs.ModerationPending)
		}
	}
	writeContour(target.Dev)
	writeContour(target.Testnet)
	writeContour(target.Prod)

	if len(target.DevSDKDeps) > 0 {
		b.WriteString("\n### Зависимости mono `-dev`\n")
		for _, d := range target.DevSDKDeps {
			fmt.Fprintf(&b, "- `%s` (%s): `%s` = `%s`\n", d.Branch, d.File, d.Package, d.Version)
		}
	}

	if len(target.Blockers) > 0 {
		b.WriteString("\n### Обнаруженные блокеры\n")
		for _, bl := range target.Blockers {
			fmt.Fprintf(&b, "- **[%s] %s:** %s", bl.Severity, bl.Label, bl.Details)
			if bl.URL != "" {
				fmt.Fprintf(&b, " (%s)", bl.URL)
			}
			b.WriteByte('\n')
		}
	}

	b.WriteString("\n### Задача агенту\n")
	switch req.Preset {
	case "investigate":
		b.WriteString("1. Проверь журнал последнего запуска CI и фактическое состояние ветки и каталога (или живого `/version`).\n")
		b.WriteString("2. Выясни первопричину обрыва/рассинхрона и устрани её в отдельной ветке (или через PR).\n")
		b.WriteString("3. После исправления перепроверь состояние через MCP-инструмент `releases_get_item`.\n")
	case "promote_testnet":
		b.WriteString("1. Проверь состояние ветки `dev` и готовность к выпуску в `testnet`.\n")
		b.WriteString("2. Выполни штатный выпуск в `testnet` (`app-kit cut && app-kit testnet` для приложения или `pnpm run cut && pnpm run testnet` для `mono`).\n")
		b.WriteString("3. Дождись зелёного CI и подтверди новую версию через `releases_get_item`.\n")
	case "promote_prod":
		b.WriteString("1. Убедись, что в зависимостях нет `-dev` пакетов `mono` и контур `testnet` зелёный.\n")
		b.WriteString("2. Выполни промоушн в `main` (`app-kit production` для приложения или `pnpm run production` для `mono`).\n")
		b.WriteString("3. Дождись обновления боевого каталога (или `/version` на `лк.цифровой-кооператив.рф`) и подтверди через `releases_get_item`.\n")
	case "sync_core":
		b.WriteString("1. Переведи зависимости `@coopenomics/*` и `cooptypes` на стабильный выпуск `mono` (`latest` из npm).\n")
		b.WriteString("2. Проверь сборку/тесты, открой PR и доведи релиз до каталога.\n")
	default:
		b.WriteString("Изучи контекст выше и выполни указание владельца. Для актуальных данных используй MCP-инструменты `releases_get_matrix` и `releases_get_item`.\n")
	}

	if note := strings.TrimSpace(req.UserNote); note != "" {
		fmt.Fprintf(&b, "\n### Указание владельца\n%s\n", note)
	}
	return b.String()
}
