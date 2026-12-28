// kandev-plugin-releases UI bundle (no-build ES module).
(function () {
  const PLUGIN_ID = "kandev-plugin-releases";
  const STYLE_ID = "kandev-plugin-releases-styles";

  const STYLES = `
.kpr-root {
  display: flex;
  flex-direction: column;
  height: 100%;
  width: 100%;
  min-height: 0;
  background: var(--background);
  color: var(--foreground);
  font-size: 0.875rem;
  overflow: hidden;
}
.kpr-header {
  padding: 0.9rem 1.25rem;
  border-bottom: 1px solid var(--border);
  background: var(--card);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
}
.kpr-title-group {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
}
.kpr-title {
  font-size: 1.1rem;
  font-weight: 600;
  margin: 0;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.kpr-sub {
  font-size: 0.75rem;
  color: var(--muted-foreground);
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem;
  align-items: center;
}
.kpr-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}
.kpr-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 1rem 1.25rem 2rem;
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
}
.kpr-summary-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  align-items: center;
  justify-content: space-between;
}
.kpr-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  align-items: center;
}
.kpr-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.25rem 0.6rem;
  border-radius: 9999px;
  font-size: 0.75rem;
  font-weight: 500;
  border: 1px solid var(--border);
  background: var(--card);
}
.kpr-pill-red { background: rgba(239, 68, 68, 0.14); color: #ef4444; border-color: rgba(239, 68, 68, 0.35); }
.kpr-pill-yellow { background: rgba(245, 158, 11, 0.14); color: #d97706; border-color: rgba(245, 158, 11, 0.35); }
.kpr-pill-green { background: rgba(16, 185, 129, 0.14); color: #10b981; border-color: rgba(16, 185, 129, 0.35); }
.kpr-pill-blue { background: rgba(59, 130, 246, 0.14); color: #3b82f6; border-color: rgba(59, 130, 246, 0.35); }
.kpr-pill-gray { background: var(--muted); color: var(--muted-foreground); }
.kpr-banner {
  padding: 0.65rem 0.85rem;
  border-radius: 0.45rem;
  border: 1px solid rgba(245, 158, 11, 0.4);
  background: rgba(245, 158, 11, 0.1);
  color: var(--foreground);
  font-size: 0.8rem;
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}
.kpr-table-wrap {
  width: 100%;
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: 0.5rem;
  background: var(--card);
}
.kpr-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.8125rem;
  min-width: 780px;
}
.kpr-table th, .kpr-table td {
  text-align: left;
  padding: 0.6rem 0.7rem;
  border-bottom: 1px solid var(--border);
  vertical-align: top;
}
.kpr-table th {
  color: var(--muted-foreground);
  font-weight: 600;
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.03em;
  background: var(--muted);
}
.kpr-row-core {
  background: rgba(59, 130, 246, 0.05);
}
.kpr-comp-cell {
  min-width: 190px;
}
.kpr-comp-title {
  font-weight: 600;
  display: flex;
  align-items: center;
  gap: 0.4rem;
}
.kpr-comp-id {
  font-size: 0.72rem;
  color: var(--muted-foreground);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
.kpr-cell {
  border-radius: 0.4rem;
  padding: 0.45rem 0.55rem;
  border: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  cursor: pointer;
  min-width: 145px;
  transition: opacity 0.12s ease;
}
.kpr-cell:hover { opacity: 0.88; }
.kpr-cell-green { background: rgba(16, 185, 129, 0.1); border-color: rgba(16, 185, 129, 0.35); }
.kpr-cell-yellow { background: rgba(245, 158, 11, 0.11); border-color: rgba(245, 158, 11, 0.4); }
.kpr-cell-red { background: rgba(239, 68, 68, 0.13); border-color: rgba(239, 68, 68, 0.5); }
.kpr-cell-blue { background: rgba(59, 130, 246, 0.12); border-color: rgba(59, 130, 246, 0.45); }
.kpr-cell-gray { background: var(--muted); border-color: var(--border); }
.kpr-cell-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.35rem;
}
.kpr-ver {
  font-weight: 600;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.78rem;
}
.kpr-dot {
  width: 8px;
  height: 8px;
  border-radius: 9999px;
  flex-shrink: 0;
}
.kpr-dot-green { background: #10b981; }
.kpr-dot-yellow { background: #f59e0b; }
.kpr-dot-red { background: #ef4444; }
.kpr-dot-blue { background: #3b82f6; }
.kpr-dot-gray { background: #9ca3af; }
.kpr-meta {
  font-size: 0.7rem;
  color: var(--muted-foreground);
  line-height: 1.3;
}
.kpr-ci-link {
  font-size: 0.68rem;
  color: var(--primary);
  text-decoration: underline;
  align-self: flex-start;
}
.kpr-blockers {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  min-width: 170px;
}
.kpr-blocker-badge {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.18rem 0.45rem;
  border-radius: 0.3rem;
  font-size: 0.7rem;
  font-weight: 500;
  width: fit-content;
}
.kpr-bl-critical { background: rgba(239, 68, 68, 0.16); color: #ef4444; }
.kpr-bl-warning { background: rgba(245, 158, 11, 0.16); color: #d97706; }
.kpr-bl-info { background: rgba(139, 92, 246, 0.16); color: #8b5cf6; }
.kpr-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.35rem;
  padding: 0.36rem 0.7rem;
  border-radius: 0.375rem;
  border: 1px solid var(--border);
  background: var(--background);
  color: var(--foreground);
  font-size: 0.78rem;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
}
.kpr-btn:hover:not(:disabled) { background: var(--muted); }
.kpr-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.kpr-btn-primary {
  background: var(--primary);
  color: var(--primary-foreground);
  border-color: var(--primary);
}
.kpr-btn-primary:hover:not(:disabled) { opacity: 0.9; background: var(--primary); }
.kpr-btn-danger {
  background: #ef4444;
  color: #ffffff;
  border-color: #ef4444;
}
.kpr-btn-sm { padding: 0.24rem 0.5rem; font-size: 0.72rem; }
.kpr-details-row td {
  background: var(--background);
  padding: 0.8rem 1rem;
}
.kpr-details-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 0.75rem;
}
.kpr-detail-card {
  border: 1px solid var(--border);
  border-radius: 0.4rem;
  padding: 0.65rem;
  background: var(--card);
  font-size: 0.76rem;
  display: flex;
  flex-direction: column;
  gap: 0.28rem;
}
.kpr-modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  z-index: 60;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1rem;
}
.kpr-modal {
  width: 100%;
  max-width: 560px;
  max-height: 90vh;
  overflow-y: auto;
  border-radius: 0.6rem;
  border: 1px solid var(--border);
  background: var(--card);
  padding: 1.1rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
.kpr-field {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}
.kpr-field label {
  font-size: 0.74rem;
  font-weight: 500;
  color: var(--muted-foreground);
}
.kpr-input, .kpr-select, .kpr-textarea {
  width: 100%;
  padding: 0.42rem 0.6rem;
  border-radius: 0.375rem;
  border: 1px solid var(--border);
  background: var(--background);
  color: var(--foreground);
  font-size: 0.8rem;
  box-sizing: border-box;
}
.kpr-pre {
  margin: 0;
  padding: 0.65rem;
  border-radius: 0.4rem;
  background: var(--muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.72rem;
  overflow: auto;
  max-height: 45vh;
  white-space: pre-wrap;
  word-break: break-word;
}
.kpr-topbar-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.2rem 0.55rem;
  border-radius: 9999px;
  font-size: 0.73rem;
  font-weight: 600;
  border: 1px solid var(--border);
  cursor: pointer;
  background: var(--card);
  color: var(--foreground);
}
.kpr-topbar-red { background: rgba(239, 68, 68, 0.16); color: #ef4444; border-color: rgba(239, 68, 68, 0.45); }
.kpr-topbar-yellow { background: rgba(245, 158, 11, 0.16); color: #d97706; border-color: rgba(245, 158, 11, 0.45); }
.kpr-topbar-green { background: rgba(16, 185, 129, 0.14); color: #10b981; border-color: rgba(16, 185, 129, 0.35); }
`;

  let cleanupStore = null;

  function fmtTime(iso) {
    if (!iso) return "—";
    try {
      return new Date(iso).toLocaleString("ru-RU", {
        day: "2-digit",
        month: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
      });
    } catch (_) {
      return iso;
    }
  }

  function primaryVer(cs, isCore) {
    if (!cs) return "—";
    if (isCore) {
      if (cs.contour === "dev") return cs.git_version || "—";
      return cs.live_version || cs.git_version || "—";
    }
    return cs.catalog_version || cs.git_version || "—";
  }

  function defaultPresetFor(comp, contour) {
    const cs = contour === "dev" ? comp.dev : contour === "testnet" ? comp.testnet : comp.prod;
    if (cs && cs.color === "red") return "investigate";
    if (comp.blockers && comp.blockers.some((b) => b.kind === "dev_sdk_blocked_main")) {
      return "sync_core";
    }
    if (contour === "prod" && cs && cs.color === "yellow") return "promote_prod";
    if (contour === "dev" && cs && cs.color === "yellow") return "promote_testnet";
    if (comp.overall_color === "red") return "investigate";
    return "promote_prod";
  }

  window.registerKandevPlugin(PLUGIN_ID, {
    initialize(registry, host) {
      if (cleanupStore) {
        cleanupStore();
        cleanupStore = null;
      }
      if (!document.getElementById(STYLE_ID)) {
        const el = document.createElement("style");
        el.id = STYLE_ID;
        el.textContent = STYLES;
        document.head.appendChild(el);
      }

      const React = host.React;
      const h = React.createElement;
      const { useState, useEffect, useMemo, useCallback } = React;

      function getWsId() {
        return host.context.getActiveWorkspaceId() || host.context.getWorkspaceIds()[0] || "";
      }

      async function callAction(key, body) {
        return host.api.invokeAction(key, {
          workspaceId: getWsId(),
          body: body || {},
        });
      }

      // Shared matrix store for top-bar pill and /releases page
      const store = (() => {
        let state = { matrix: null, config: null, loading: false, error: "" };
        let timerId = null;
        const listeners = new Set();

        const emit = () => {
          listeners.forEach((fn) => {
            try { fn(state); } catch (_) {}
          });
        };

        const load = async (forceRefresh) => {
          state = Object.assign({}, state, { loading: true, error: "" });
          emit();
          try {
            const res = await callAction(forceRefresh ? "releases.refresh" : "releases.snapshot");
            state = {
              matrix: res && res.matrix ? res.matrix : null,
              config: res && res.config ? res.config : null,
              loading: false,
              error: "",
            };
          } catch (err) {
            state = Object.assign({}, state, {
              loading: false,
              error: (err && err.message) || String(err),
            });
          }
          emit();
        };

        const subscribe = (fn) => {
          listeners.add(fn);
          if (!timerId) {
            load(false);
            timerId = setInterval(() => load(false), 60000);
          }
          return () => {
            listeners.delete(fn);
            if (listeners.size === 0 && timerId) {
              clearInterval(timerId);
              timerId = null;
            }
          };
        };

        const destroy = () => {
          listeners.clear();
          if (timerId) {
            clearInterval(timerId);
            timerId = null;
          }
        };

        return { getState: () => state, subscribe, load, destroy };
      })();
      cleanupStore = store.destroy;

      function useMatrixState() {
        const [snap, setSnap] = useState(() => store.getState());
        useEffect(() => {
          setSnap(store.getState());
          return store.subscribe(setSnap);
        }, []);
        return snap;
      }

      function TopBarStatus() {
        const { matrix } = useMatrixState();
        if (!matrix || !matrix.summary) return null;
        const s = matrix.summary;
        let cls = "kpr-topbar-pill kpr-topbar-green";
        let label = "Релизы: OK";
        if (s.red_count > 0) {
          cls = "kpr-topbar-pill kpr-topbar-red";
          label = `Релизы: ${s.red_count} сбой`;
        } else if (s.yellow_count > 0) {
          cls = "kpr-topbar-pill kpr-topbar-yellow";
          label = `Релизы: ${s.yellow_count} ждут`;
        }
        return h(
          "button",
          {
            className: cls,
            title: `Красные: ${s.red_count}, Жёлтые: ${s.yellow_count}, Зелёные: ${s.green_count}`,
            onClick: () => host.navigate("/releases"),
          },
          h("span", {
            className:
              "kpr-dot " +
              (s.red_count > 0
                ? "kpr-dot-red"
                : s.yellow_count > 0
                  ? "kpr-dot-yellow"
                  : "kpr-dot-green"),
          }),
          label
        );
      }

      function ReleasesPage() {
        const { matrix, config, loading, error } = useMatrixState();
        const [filterMode, setFilterMode] = useState("prod_apps"); // prod_apps | problems | all
        const [expandedId, setExpandedId] = useState("");
        const [launchTarget, setLaunchTarget] = useState(null); // { comp, contour }
        const [preset, setPreset] = useState("investigate");
        const [userNote, setUserNote] = useState("");
        const [catalogData, setCatalogData] = useState(null);
        const [wfId, setWfId] = useState("");
        const [repoId, setRepoId] = useState("");
        const [profileId, setProfileId] = useState("");
        const [launching, setLaunching] = useState(false);
        const [launchErr, setLaunchErr] = useState("");
        const [metricsModal, setMetricsModal] = useState("");
        const [copiedId, setCopiedId] = useState("");

        const buildAllBrief = (m) => {
          if (!m) return "Нет снимка матрицы релизов";
          const s = m.summary || {};
          const lines = [
            `Сводка: всего=${s.total || 0}, сбои=${s.red_count || 0}, отстают=${s.yellow_count || 0}, синхронно=${s.green_count || 0} | npm mono: latest=${(m.npm && m.npm.latest) || "—"}, dev=${(m.npm && m.npm.dev) || "—"}`,
          ];
          const comps = [m.core, ...(m.apps || [])].filter(
            (c) =>
              c &&
              (c.kind === "core" ||
                c.kind === "service" ||
                (c.dev && c.dev.git_sha) ||
                (c.testnet && c.testnet.catalog_version) ||
                (c.prod && c.prod.catalog_version))
          );
          for (const c of comps) {
            lines.push(`• ${c.title || c.slug} (${c.id}): [${c.overall_color}] dev=${(c.dev && (c.dev.git_version || c.dev.catalog_version)) || "—"} | test=${(c.testnet && (c.testnet.catalog_version || c.testnet.live_version || c.testnet.git_version)) || "—"} | prod=${(c.prod && (c.prod.catalog_version || c.prod.live_version || c.prod.git_version)) || "—"}`);
          }
          return lines.join("\n");
        };

        const openLaunchAll = useCallback(async () => {
          if (!matrix) return;
          setLaunchTarget({
            comp: {
              id: "all",
              title: "Все релизы (ядро + приложения)",
              summary_brief: buildAllBrief(matrix),
            },
            contour: "all",
          });
          setPreset("audit_all");
          setUserNote("");
          setLaunchErr("");
          setRepoId("");
          if (!catalogData) {
            try {
              const c = await callAction("releases.catalog");
              setCatalogData(c);
            } catch (_) {}
          }
        }, [matrix, catalogData]);

        const openLaunch = useCallback(
          async (comp, contour) => {
            const p = defaultPresetFor(comp, contour);
            setLaunchTarget({ comp, contour });
            setPreset(p);
            setUserNote("");
            setLaunchErr("");
            setRepoId("");
            if (!catalogData) {
              try {
                const c = await callAction("releases.catalog");
                setCatalogData(c);
                if (c && c.repositories) {
                  const want = (comp.repo_name || "").toLowerCase();
                  const found = c.repositories.find(
                    (r) =>
                      (r.name || "").toLowerCase() === want ||
                      (r.remote_url || "").toLowerCase().includes("/" + want)
                  );
                  if (found) setRepoId(found.id);
                }
              } catch (_) {}
            } else if (catalogData.repositories) {
              const want = (comp.repo_name || "").toLowerCase();
              const found = catalogData.repositories.find(
                (r) =>
                  (r.name || "").toLowerCase() === want ||
                  (r.remote_url || "").toLowerCase().includes("/" + want)
              );
              if (found) setRepoId(found.id);
            }
          },
          [catalogData]
        );

        const submitLaunch = async (e) => {
          e.preventDefault();
          if (!launchTarget) return;
          setLaunching(true);
          setLaunchErr("");
          try {
            const res = await callAction("releases.launch_agent", {
              target_id: launchTarget.comp.id,
              contour: launchTarget.contour,
              preset,
              user_note: userNote,
              workflow_id: wfId,
              repository_id: repoId,
              agent_profile_id: profileId,
            });
            setLaunchTarget(null);
            if (res && res.task_id) {
              host.navigate(`/tasks/${res.task_id}`);
            }
          } catch (err) {
            setLaunchErr((err && err.message) || String(err));
          } finally {
            setLaunching(false);
          }
        };

        const copyBrief = (comp) => {
          const text = comp.summary_brief || comp.id;
          if (navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(text).catch(() => {});
          }
          setCopiedId(comp.id);
          setTimeout(() => setCopiedId(""), 1800);
        };

        const openMetrics = async () => {
          try {
            const res = await callAction("releases.metrics");
            setMetricsModal((res && res.metrics) || "Метрики пусты");
          } catch (err) {
            setMetricsModal("Ошибка: " + ((err && err.message) || String(err)));
          }
        };

        const rows = useMemo(() => {
          if (!matrix) return [];
          const list = [matrix.core, ...(matrix.apps || [])];
          if (filterMode === "problems") {
            return list.filter((c) => c.needs_action || c.overall_color === "red" || c.overall_color === "yellow");
          }
          if (filterMode === "prod_apps") {
            return list.filter(
              (c) =>
                c.kind === "core" ||
                (c.kind === "service" && ((c.dev && c.dev.git_sha) || (c.testnet && c.testnet.git_sha) || (c.prod && c.prod.git_sha))) ||
                (c.dev && c.dev.git_sha) ||
                (c.testnet && c.testnet.catalog_version) ||
                (c.prod && c.prod.catalog_version)
            );
          }
          return list;
        }, [matrix, filterMode]);

        const renderContourCell = (comp, cs) => {
          const isCore = comp.kind === "core";
          const isService = comp.kind === "service";
          const color = (cs && cs.color) || "gray";
          const mainV = primaryVer(cs, isCore || isService);
          const subLines = [];
          if (isCore) {
            if (cs.contour !== "dev" && cs.git_version) {
              subLines.push(`git: ${cs.git_version}`);
            }
            if (cs.live_version) {
              subLines.push(`узел: ${cs.live_version}`);
            } else if (cs.live_error) {
              subLines.push(`узел: недоступен`);
            }
          } else if (isService) {
            if (cs.git_sha) {
              subLines.push(`${cs.branch}: ${cs.git_sha}`);
            }
          } else {
            if (cs.git_version && cs.catalog_version && cs.git_version !== cs.catalog_version) {
              subLines.push(`git: ${cs.git_version} / кат: ${cs.catalog_version}`);
            } else if (cs.git_version && !cs.catalog_version) {
              subLines.push(`git: ${cs.git_version} (нет в кат.)`);
            }
          }
          if (cs.moderation_pending) {
            subLines.push(`модерация: ${cs.moderation_pending}`);
          }
          if (cs.reason) {
            subLines.push(cs.reason);
          }

          return h(
            "div",
            {
              className: `kpr-cell kpr-cell-${color}`,
              onClick: () => openLaunch(comp, cs.contour),
              title: "Нажмите, чтобы запустить агента по этому контуру",
            },
            h(
              "div",
              { className: "kpr-cell-top" },
              h("span", { className: "kpr-ver" }, mainV),
              h("span", { className: `kpr-dot kpr-dot-${color}` })
            ),
            subLines.map((line, i) => h("div", { key: i, className: "kpr-meta" }, line)),
            cs.latest_ci && cs.latest_ci.url
              ? h(
                  "a",
                  {
                    className: "kpr-ci-link",
                    href: cs.latest_ci.url,
                    target: "_blank",
                    rel: "noreferrer",
                    onClick: (e) => e.stopPropagation(),
                  },
                  `CI: ${cs.latest_ci.status} #${cs.latest_ci.run_number || ""}`
                )
              : null
          );
        };

        const renderRow = (comp) => {
          const isExpanded = expandedId === comp.id;
          const isCore = comp.kind === "core";
          const isService = comp.kind === "service";
          const blockers = comp.blockers || [];
          const hasRed = comp.overall_color === "red";

          return h(
            React.Fragment,
            { key: comp.id },
            h(
              "tr",
              { className: isCore ? "kpr-row-core" : "" },
              h(
                "td",
                { className: "kpr-comp-cell" },
                h(
                  "div",
                  {
                    className: "kpr-comp-title",
                    style: { cursor: "pointer" },
                    onClick: () => setExpandedId(isExpanded ? "" : comp.id),
                  },
                  h("span", { className: `kpr-dot kpr-dot-${comp.overall_color || "gray"}` }),
                  h("span", null, comp.title || comp.slug),
                  isCore ? h("span", { className: "kpr-pill kpr-pill-blue", style: { padding: "0.05rem 0.4rem", fontSize: "0.65rem" } }, "ЯДРО") : null,
                  isService ? h("span", { className: "kpr-pill kpr-pill-gray", style: { padding: "0.05rem 0.4rem", fontSize: "0.65rem" } }, "СЕРВИС") : null
                ),
                h("div", { className: "kpr-comp-id" }, comp.id),
                comp.legal_version &&
                comp.legal_version.code &&
                comp.legal_version.code !== "VERSIONING_DISABLED" &&
                comp.legal_version.code !== "COMPONENT_NOT_FOUND"
                  ? h(
                      "div",
                      {
                        className: "kpr-meta",
                        style: {
                          color: comp.legal_version.ok
                            ? "#10b981"
                            : comp.legal_version.code === "COMPONENT_CLOSED"
                              ? "#ef4444"
                              : "#d97706",
                        },
                        title: comp.legal_version.message || "",
                      },
                      `Юр. версия: ${comp.legal_version.legal_version ? "v" + comp.legal_version.legal_version : "не задана"}${comp.legal_version.component_id ? " (#" + comp.legal_version.component_id + ")" : ""}`
                    )
                  : null,
                comp.hotfix_branch
                  ? h("div", { className: "kpr-meta", style: { color: "#d97706" } }, `hotfix: ${comp.hotfix_branch}`)
                  : null
              ),
              h("td", null, renderContourCell(comp, comp.dev)),
              h("td", null, renderContourCell(comp, comp.testnet)),
              h("td", null, renderContourCell(comp, comp.prod)),
              h(
                "td",
                null,
                h(
                  "div",
                  { className: "kpr-blockers" },
                  blockers.length === 0
                    ? h("span", { className: "kpr-meta" }, "—")
                    : blockers.map((bl, idx) =>
                        h(
                          "span",
                          {
                            key: idx,
                            className: `kpr-blocker-badge kpr-bl-${bl.severity || "info"}`,
                            title: bl.details,
                          },
                          bl.label
                        )
                      )
                )
              ),
              h(
                "td",
                null,
                h(
                  "div",
                  { style: { display: "flex", flexDirection: "column", gap: "0.35rem" } },
                  h(
                    "button",
                    {
                      className: `kpr-btn kpr-btn-sm ${hasRed ? "kpr-btn-danger" : "kpr-btn-primary"}`,
                      onClick: () =>
                        openLaunch(
                          comp,
                          comp.prod && comp.prod.color === "red"
                            ? "prod"
                            : comp.testnet && comp.testnet.color === "red"
                              ? "testnet"
                              : comp.prod && comp.prod.color === "yellow"
                                ? "prod"
                                : "dev"
                        ),
                    },
                    hasRed ? "Разобрать агентом" : "Толкнуть агента"
                  ),
                  h(
                    "div",
                    { style: { display: "flex", gap: "0.3rem" } },
                    h(
                      "button",
                      {
                        className: "kpr-btn kpr-btn-sm",
                        onClick: () => setExpandedId(isExpanded ? "" : comp.id),
                      },
                      isExpanded ? "Скрыть" : "Детали"
                    ),
                    h(
                      "button",
                      {
                        className: "kpr-btn kpr-btn-sm",
                        onClick: () => copyBrief(comp),
                        title: "Скопировать краткий контекст для любого чата агента",
                      },
                      copiedId === comp.id ? "Скопировано" : "Контекст"
                    )
                  )
                )
              )
            ),
            isExpanded
              ? h(
                  "tr",
                  { className: "kpr-details-row" },
                  h(
                    "td",
                    { colSpan: 6 },
                    h(
                      "div",
                      { className: "kpr-details-grid" },
                      [comp.dev, comp.testnet, comp.prod].map((cs) =>
                        h(
                          "div",
                          { key: cs.contour, className: "kpr-detail-card" },
                          h("strong", null, `${cs.contour.toUpperCase()} (${cs.branch})`),
                          h("div", null, `Git: ${cs.git_version || "—"} (${cs.git_sha || "—"})`),
                          cs.git_commit_message ? h("div", { className: "kpr-meta" }, cs.git_commit_message) : null,
                          comp.kind === "app"
                            ? h("div", null, `Каталог: ${cs.catalog_version || "—"} (${fmtTime(cs.catalog_updated_at)})`)
                            : comp.kind === "core"
                              ? h("div", null, `Узел /version: ${cs.live_version || cs.live_error || "—"}`)
                              : null,
                          cs.drift_detected
                            ? h("div", { style: { color: "#ef4444" } }, `Дрейф: ${cs.drift_minutes || 0} мин (с ${fmtTime(cs.drift_since)})`)
                            : null,
                          cs.latest_ci
                            ? h(
                                "div",
                                null,
                                "CI: ",
                                cs.latest_ci.url
                                  ? h("a", { href: cs.latest_ci.url, target: "_blank", rel: "noreferrer", className: "kpr-ci-link" }, `${cs.latest_ci.workflow} #${cs.latest_ci.run_number} (${cs.latest_ci.status})`)
                                  : `${cs.latest_ci.workflow} (${cs.latest_ci.status})`
                              )
                            : null
                        )
                      ),
                      h(
                        "div",
                        { className: "kpr-detail-card" },
                        h("strong", null, "Зависимости и блокеры"),
                        comp.repo_url
                          ? h("a", { href: comp.repo_url, target: "_blank", rel: "noreferrer", className: "kpr-ci-link" }, comp.repo_url)
                          : null,
                        comp.dev_sdk_deps && comp.dev_sdk_deps.length > 0
                          ? comp.dev_sdk_deps.map((d, i) =>
                              h("div", { key: i, className: "kpr-meta" }, `[${d.branch}] ${d.package}: ${d.version}`)
                            )
                          : h("div", { className: "kpr-meta" }, "Зависимостей mono -dev нет"),
                        comp.blackbox_gate
                          ? h(
                              "div",
                              { className: "kpr-meta" },
                              `Blackbox: ${comp.blackbox_gate.status} (${comp.blackbox_gate.head_sha})`
                            )
                          : null,
                        comp.legal_version &&
                        comp.legal_version.code &&
                        comp.legal_version.code !== "VERSIONING_DISABLED" &&
                        comp.legal_version.code !== "COMPONENT_NOT_FOUND"
                          ? h(
                              "div",
                              { className: "kpr-meta" },
                              `Благорост: ${comp.legal_version.component_id ? "#" + comp.legal_version.component_id + " " : ""}${comp.legal_version.legal_version ? "v" + comp.legal_version.legal_version : "версия не задана"} · ${comp.legal_version.code}${comp.legal_version.message ? " — " + comp.legal_version.message : ""}`
                            )
                          : null,
                        h("div", { className: "kpr-meta" }, `MCP: releases_get_item("${comp.slug}")`)
                      )
                    )
                  )
                )
              : null
          );
        };

        return h(
          "div",
          { className: "kpr-root" },
          h(
            "div",
            { className: "kpr-header" },
            h(
              "div",
              { className: "kpr-title-group" },
              h("h1", { className: "kpr-title" }, "Контроль релизов"),
              h(
                "div",
                { className: "kpr-sub" },
                matrix
                  ? [
                      h("span", { key: "t" }, `Снимок: ${fmtTime(matrix.generated_at)} (${matrix.poll_duration_ms} мс)`),
                      h("span", { key: "npm" }, `npm mono: latest ${matrix.npm.latest || "—"} | dev ${matrix.npm.dev || "—"}`),
                      ...(matrix.catalogs || []).map((c) =>
                        h(
                          "span",
                          {
                            key: "cat-" + c.contour,
                            style: { color: c.status === "ok" ? "#10b981" : "#d97706" },
                            title: c.error || c.url,
                          },
                          `кат.${c.contour}: ${c.status === "ok" ? c.item_count + " шт" : c.status}`
                        )
                      ),
                    ]
                  : h("span", null, loading ? "Сбор данных..." : "Нет снимка")
              )
            ),
            h(
              "div",
              { className: "kpr-actions" },
              h(
                "button",
                {
                  className: "kpr-btn kpr-btn-primary",
                  disabled: !matrix,
                  onClick: openLaunchAll,
                  title: "Передать полный контекст матрицы одному агенту для вывода, что обновлять и как, а что нет",
                },
                "Анализ всех релизов агентом"
              ),
              h(
                "button",
                { className: "kpr-btn", onClick: openMetrics },
                "Метрики Prometheus"
              ),
              h(
                "button",
                {
                  className: "kpr-btn",
                  disabled: loading,
                  onClick: () => store.load(true),
                },
                loading ? "Обновление..." : "Обновить сейчас"
              )
            )
          ),
          h(
            "div",
            { className: "kpr-body" },
            error
              ? h("div", { className: "kpr-banner", style: { borderColor: "#ef4444" } }, "Ошибка загрузки: " + error)
              : null,
            matrix && matrix.warnings && matrix.warnings.length > 0
              ? h(
                  "div",
                  { className: "kpr-banner" },
                  matrix.warnings.map((w, i) => h("div", { key: i }, "⚠ " + w))
                )
              : null,
            matrix && matrix.summary
              ? h(
                  "div",
                  { className: "kpr-summary-bar" },
                  h(
                    "div",
                    { className: "kpr-pills" },
                    h("span", { className: "kpr-pill" }, `Всего: ${matrix.summary.total}`),
                    h("span", { className: "kpr-pill kpr-pill-red" }, `Сбои: ${matrix.summary.red_count}`),
                    h("span", { className: "kpr-pill kpr-pill-yellow" }, `Отстают: ${matrix.summary.yellow_count}`),
                    h("span", { className: "kpr-pill kpr-pill-green" }, `Синхронно: ${matrix.summary.green_count}`),
                    matrix.summary.blue_count > 0
                      ? h("span", { className: "kpr-pill kpr-pill-blue" }, `В сборке: ${matrix.summary.blue_count}`)
                      : null
                  ),
                    h(
                      "div",
                      { className: "kpr-pills" },
                      h(
                        "button",
                        {
                          className: `kpr-btn kpr-btn-sm ${filterMode === "prod_apps" ? "kpr-btn-primary" : ""}`,
                          onClick: () => setFilterMode("prod_apps"),
                        },
                        "Рабочие"
                      ),
                      h(
                        "button",
                        {
                          className: `kpr-btn kpr-btn-sm ${filterMode === "problems" ? "kpr-btn-primary" : ""}`,
                          onClick: () => setFilterMode("problems"),
                        },
                        "Только проблемы и отставания"
                      ),
                      h(
                        "button",
                        {
                          className: `kpr-btn kpr-btn-sm ${filterMode === "all" ? "kpr-btn-primary" : ""}`,
                          onClick: () => setFilterMode("all"),
                        },
                        "Все (с dev-песочницей)"
                      )
                    )
                )
              : null,
            h(
              "div",
              { className: "kpr-table-wrap" },
              h(
                "table",
                { className: "kpr-table" },
                h(
                  "thead",
                  null,
                  h(
                    "tr",
                    null,
                    h("th", null, "Компонент"),
                    h("th", null, "DEV (ветка / каталог)"),
                    h("th", null, "TESTNET (каталог / узел)"),
                    h("th", null, "PROD (main / каталог / узел)"),
                    h("th", null, "Ожидания / Блокеры"),
                    h("th", null, "Действия")
                  )
                ),
                h(
                  "tbody",
                  null,
                  rows.length === 0
                    ? h(
                        "tr",
                        null,
                        h("td", { colSpan: 6, style: { textAlign: "center", padding: "2rem", color: "var(--muted-foreground)" } }, loading ? "Загрузка релизов..." : "Нет записей по фильтру")
                      )
                    : rows.map(renderRow)
                )
              )
            ),
            config
              ? h(
                  "div",
                  { className: "kpr-meta" },
                  `Эталоны mono: testnet=${config.core_testnet_url}, prod=${config.core_prod_url} | Prometheus textfile: ${config.prometheus_textfile_path} | MCP-инструменты: releases_get_matrix, releases_get_item`
                )
              : null
          ),
          // Launch Agent modal
          launchTarget
            ? h(
                "div",
                { className: "kpr-modal-backdrop", onClick: () => setLaunchTarget(null) },
                h(
                  "form",
                  { className: "kpr-modal", onClick: (e) => e.stopPropagation(), onSubmit: submitLaunch },
                  h(
                    "h3",
                    { style: { margin: 0, fontSize: "1rem" } },
                    `Запустить агента: ${launchTarget.comp.title} (${launchTarget.contour})`
                  ),
                  h("pre", { className: "kpr-pre" }, launchTarget.comp.summary_brief || launchTarget.comp.id),
                  h(
                    "div",
                    { className: "kpr-field" },
                    h("label", null, "Сценарий"),
                    h(
                      "select",
                      { className: "kpr-select", value: preset, onChange: (e) => setPreset(e.target.value) },
                      launchTarget.comp.id === "all"
                        ? h("option", { value: "audit_all" }, "Общий разбор: что обновлять и как, а что нет")
                        : null,
                      h("option", { value: "investigate" }, "Разобраться, почему не выкатилось (CI / дрейф)"),
                      h("option", { value: "promote_testnet" }, "Выкатить в testnet"),
                      h("option", { value: "promote_prod" }, "Выкатить в prod"),
                      h("option", { value: "sync_core" }, "Подтянуть стабильное ядро (убрать -dev) и выкатить"),
                      h("option", { value: "custom" }, "Своё указание (с контекстом экрана)")
                    )
                  ),
                  catalogData && catalogData.repositories
                    ? h(
                        "div",
                        { className: "kpr-field" },
                        h("label", null, "Репозиторий BLAGODEV"),
                        h(
                          "select",
                          { className: "kpr-select", value: repoId, onChange: (e) => setRepoId(e.target.value) },
                          h("option", { value: "" }, "Автоопределение"),
                          catalogData.repositories.map((r) =>
                            h("option", { key: r.id, value: r.id }, r.name || r.remote_url || r.id)
                          )
                        )
                      )
                    : null,
                  catalogData && catalogData.workflows
                    ? h(
                        "div",
                        { className: "kpr-field" },
                        h("label", null, "Рабочий процесс"),
                        h(
                          "select",
                          { className: "kpr-select", value: wfId, onChange: (e) => setWfId(e.target.value) },
                          h("option", { value: "" }, "По умолчанию"),
                          catalogData.workflows.map((w) => h("option", { key: w.id, value: w.id }, w.name))
                        )
                      )
                    : null,
                  catalogData && catalogData.agent_profiles
                    ? h(
                        "div",
                        { className: "kpr-field" },
                        h("label", null, "Профиль агента"),
                        h(
                          "select",
                          { className: "kpr-select", value: profileId, onChange: (e) => setProfileId(e.target.value) },
                          h("option", { value: "" }, "По умолчанию"),
                          catalogData.agent_profiles.map((p) => h("option", { key: p.id, value: p.id }, p.name))
                        )
                      )
                    : null,
                  h(
                    "div",
                    { className: "kpr-field" },
                    h("label", null, "Дополнительное указание агенту"),
                    h("textarea", {
                      className: "kpr-textarea",
                      rows: 3,
                      value: userNote,
                      onChange: (e) => setUserNote(e.target.value),
                      placeholder: "Например: проверь почему упал release.yml на main и доведи до каталога",
                    })
                  ),
                  launchErr ? h("div", { style: { color: "#ef4444", fontSize: "0.78rem" } }, launchErr) : null,
                  h(
                    "div",
                    { style: { display: "flex", justifyContent: "flex-end", gap: "0.5rem" } },
                    h("button", { type: "button", className: "kpr-btn", onClick: () => setLaunchTarget(null) }, "Отмена"),
                    h("button", { type: "submit", className: "kpr-btn kpr-btn-primary", disabled: launching }, launching ? "Запуск..." : "Запустить агента")
                  )
                )
              )
            : null,
          // Prometheus metrics modal
          metricsModal
            ? h(
                "div",
                { className: "kpr-modal-backdrop", onClick: () => setMetricsModal("") },
                h(
                  "div",
                  { className: "kpr-modal", style: { maxWidth: "720px" }, onClick: (e) => e.stopPropagation() },
                  h("h3", { style: { margin: 0, fontSize: "1rem" } }, "Метрики Prometheus (blago_release_*)"),
                  h("pre", { className: "kpr-pre" }, metricsModal),
                  h(
                    "div",
                    { style: { display: "flex", justifyContent: "flex-end" } },
                    h("button", { className: "kpr-btn", onClick: () => setMetricsModal("") }, "Закрыть")
                  )
                )
              )
            : null
        );
      }

      registry.registerNavItem({
        id: "releases-main",
        label: "Релизы",
        path: "/releases",
        section: "main",
      });
      registry.registerRoute("/releases", ReleasesPage);
      registry.registerComponent("main-top-bar", TopBarStatus);
    },

    destroy() {
      if (cleanupStore) {
        cleanupStore();
        cleanupStore = null;
      }
      const el = document.getElementById(STYLE_ID);
      if (el) el.remove();
    },
  });
})();
