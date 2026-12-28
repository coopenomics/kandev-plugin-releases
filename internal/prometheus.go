package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func promEscape(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

// RenderPrometheusMetrics formats the release matrix in Prometheus exposition format.
func RenderPrometheusMetrics(m *ReleaseMatrix) string {
	if m == nil {
		return ""
	}
	var b strings.Builder

	b.WriteString("# HELP blago_release_monitor_last_success_timestamp_seconds Unix timestamp of the last successful release matrix poll.\n")
	b.WriteString("# TYPE blago_release_monitor_last_success_timestamp_seconds gauge\n")
	fmt.Fprintf(&b, "blago_release_monitor_last_success_timestamp_seconds %d\n\n", m.GeneratedAt.Unix())

	b.WriteString("# HELP blago_release_summary_components Count of components by overall status color.\n")
	b.WriteString("# TYPE blago_release_summary_components gauge\n")
	fmt.Fprintf(&b, "blago_release_summary_components{status=\"red\"} %d\n", m.Summary.RedCount)
	fmt.Fprintf(&b, "blago_release_summary_components{status=\"yellow\"} %d\n", m.Summary.YellowCount)
	fmt.Fprintf(&b, "blago_release_summary_components{status=\"green\"} %d\n", m.Summary.GreenCount)
	fmt.Fprintf(&b, "blago_release_summary_components{status=\"blue\"} %d\n", m.Summary.BlueCount)
	fmt.Fprintf(&b, "blago_release_summary_components{status=\"blocked\"} %d\n\n", m.Summary.BlockedCount)

	b.WriteString("# HELP blago_release_ci_failed 1 if the latest release workflow failed on the contour branch.\n")
	b.WriteString("# TYPE blago_release_ci_failed gauge\n")
	b.WriteString("# HELP blago_release_catalog_drift_seconds Seconds that Git version has diverged from catalog active version without running CI.\n")
	b.WriteString("# TYPE blago_release_catalog_drift_seconds gauge\n")
	b.WriteString("# HELP blago_release_core_deploy_drift_seconds Seconds that mono branch version has diverged from live /version endpoint.\n")
	b.WriteString("# TYPE blago_release_core_deploy_drift_seconds gauge\n")
	b.WriteString("# HELP blago_release_moderation_pending_seconds Seconds a release has been waiting in catalog moderation queue (SUBMITTED).\n")
	b.WriteString("# TYPE blago_release_moderation_pending_seconds gauge\n")
	b.WriteString("# HELP blago_release_dev_sdk_blocked_main 1 if an app main release is blocked by mono -dev dependencies.\n")
	b.WriteString("# TYPE blago_release_dev_sdk_blocked_main gauge\n")
	b.WriteString("# HELP blago_release_catalog_up 1 if the catalog /v1/showcase endpoint responded cleanly.\n")
	b.WriteString("# TYPE blago_release_catalog_up gauge\n")

	for _, c := range m.Catalogs {
		up := 0
		if c.Status == "ok" {
			up = 1
		}
		fmt.Fprintf(&b, "blago_release_catalog_up{contour=\"%s\",url=\"%s\"} %d\n",
			promEscape(c.Contour), promEscape(c.URL), up)
	}

	emitComponent := func(comp ComponentRelease) {
		contours := []ContourState{comp.Dev, comp.Testnet, comp.Prod}
		for _, cs := range contours {
			ciFail := 0
			if cs.LatestCI != nil && cs.LatestCI.Status == "failure" {
				ciFail = 1
			}
			fmt.Fprintf(&b, "blago_release_ci_failed{component=\"%s\",kind=\"%s\",contour=\"%s\"} %d\n",
				promEscape(comp.ID), promEscape(comp.Kind), promEscape(cs.Contour), ciFail)

			if comp.Kind == "app" {
				driftSec := 0
				if cs.DriftDetected {
					driftSec = cs.DriftMinutes * 60
					if driftSec == 0 {
						driftSec = 60
					}
				}
				fmt.Fprintf(&b, "blago_release_catalog_drift_seconds{component=\"%s\",contour=\"%s\",git_version=\"%s\",catalog_version=\"%s\"} %d\n",
					promEscape(comp.ID), promEscape(cs.Contour), promEscape(cs.GitVersion), promEscape(cs.CatalogVersion), driftSec)

				modSec := 0
				if cs.ModerationPending != "" {
					modSec = 60
					for _, bl := range comp.Blockers {
						if bl.Kind == "moderation_pending" && bl.Contour == cs.Contour {
							modSec = cs.DriftMinutes * 60
							if modSec < 60 {
								modSec = 60
							}
						}
					}
				}
				fmt.Fprintf(&b, "blago_release_moderation_pending_seconds{component=\"%s\",contour=\"%s\"} %d\n",
					promEscape(comp.ID), promEscape(cs.Contour), modSec)
			} else if comp.Kind == "core" && (cs.Contour == "testnet" || cs.Contour == "prod") {
				driftSec := 0
				if cs.DriftDetected {
					driftSec = cs.DriftMinutes * 60
					if driftSec == 0 {
						driftSec = 60
					}
				}
				fmt.Fprintf(&b, "blago_release_core_deploy_drift_seconds{contour=\"%s\",git_version=\"%s\",live_version=\"%s\"} %d\n",
					promEscape(cs.Contour), promEscape(cs.GitVersion), promEscape(cs.LiveVersion), driftSec)
			}
		}

		if comp.Kind == "app" {
			blockedMain := 0
			for _, bl := range comp.Blockers {
				if bl.Kind == "dev_sdk_blocked_main" {
					blockedMain = 1
					break
				}
			}
			fmt.Fprintf(&b, "blago_release_dev_sdk_blocked_main{component=\"%s\"} %d\n",
				promEscape(comp.ID), blockedMain)
		}
	}

	emitComponent(m.Core)
	for _, app := range m.Apps {
		emitComponent(app)
	}

	return b.String()
}

// WritePrometheusFile writes metrics atomically (temp file + rename) to path.
func WritePrometheusFile(path, body string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
