use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::components::{TopoEdgeData, TopoNodeData, TopologyCanvas};
use crate::services::api::{api_get, api_post};
use crate::state::{AppState, Lang, Route};

#[component]
pub fn HomeScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let loading = RwSignal::new(true);
    let error = RwSignal::new(Option::<String>::None);
    let overview = RwSignal::new(Option::<Value>::None);
    let demo_loading = RwSignal::new(false);

    let fetch_overview = move || {
        loading.set(true);
        error.set(None);
        spawn_local(async move {
            match api_get::<Value>("/api/v1/workspace/overview").await {
                Ok(v) => {
                    overview.set(Some(v));
                    loading.set(false);
                }
                Err(e) => {
                    error.set(Some(e));
                    loading.set(false);
                }
            }
        });
    };

    fetch_overview();

    let load_demo = move |_| {
        demo_loading.set(true);
        let csrf = app.csrf_token.get_untracked();
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/workspace/demo", &csrf, &serde_json::json!({}))
                .await
            {
                Ok(_) => {
                    app.notify(
                        "ok",
                        "Demonstration workspace items loaded (explicitly labeled [Demo]).",
                    );
                    demo_loading.set(false);
                    fetch_overview();
                }
                Err(e) => {
                    app.notify("err", format!("Failed loading demo items: {e}"));
                    demo_loading.set(false);
                }
            }
        });
    };

    let topo_nodes = Signal::derive(move || {
        overview
            .get()
            .and_then(|v| v.get("topology").and_then(|t| t.get("nodes")).cloned())
            .and_then(|n| serde_json::from_value::<Vec<TopoNodeData>>(n).ok())
            .unwrap_or_default()
    });

    let topo_edges = Signal::derive(move || {
        overview
            .get()
            .and_then(|v| v.get("topology").and_then(|t| t.get("edges")).cloned())
            .and_then(|e| serde_json::from_value::<Vec<TopoEdgeData>>(e).ok())
            .unwrap_or_default()
    });

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">
                        {move || match app.lang.get() {
                            Lang::En => "Engineering Command Center",
                            Lang::Id => "Pusat Kendali Rekayasa",
                        }}
                    </h1>
                    <p class="screen-subtitle">
                        {move || match app.lang.get() {
                            Lang::En => "Local-first cockpit showing live workspace topology, indexed repositories, API health, AI providers, and audit activity.",
                            Lang::Id => "Kokpit lokal yang menampilkan topologi ruang kerja, repositori terindeks, kesehatan API, penyedia AI, dan aktivitas audit.",
                        }}
                    </p>
                </div>
                <div class="row">
                    <button type="button" class="btn" on:click=move |_| fetch_overview()>"Refresh"</button>
                    <button
                        type="button"
                        class="btn"
                        disabled=move || demo_loading.get()
                        on:click=load_demo
                    >
                        {move || if demo_loading.get() { "Loading demo..." } else { "Load Demo Workspace" }}
                    </button>
                    <button type="button" class="btn btn-primary" on:click=move |_| app.navigate(Route::Projects)>
                        "Register Local Project"
                    </button>
                </div>
            </header>

            {move || {
                if let Some(err) = error.get() {
                    return view! {
                        <div class="state-box error" role="alert">
                            <strong>"Could not load workspace overview"</strong>
                            <span>{err}</span>
                            <button type="button" class="btn btn-sm" on:click=move |_| fetch_overview()>"Retry"</button>
                        </div>
                    }.into_any();
                }
                if loading.get() && overview.get().is_none() {
                    return view! {
                        <div class="state-box" aria-live="polite">
                            <strong>"Loading live workspace telemetry..."</strong>
                            <span style="color:var(--ink-muted)">"Querying local SQLite state and running services."</span>
                        </div>
                    }.into_any();
                }

                let data = overview.get().unwrap_or(Value::Null);
                let is_demo = data.pointer("/workspace/is_demo").and_then(|v| v.as_bool()).unwrap_or(false);
                let count = |k: &str| data.pointer(&format!("/counts/{k}")).and_then(|v| v.as_i64()).unwrap_or(0);
                let projects = data.get("projects").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let providers = data.get("ai_providers").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let audits = data.get("recent_audit").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let monitors = data.get("monitors").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let rattle_status = data.pointer("/rattle/status").and_then(|v| v.as_str()).unwrap_or("unavailable_on_host").to_string();

                view! {
                    <div class="stack">
                        {if is_demo {
                            Some(view! {
                                <div class="notice-banner">
                                    <span><strong>"DEMO WORKSPACE ACTIVE: "</strong>"Sample items marked [Demo] are loaded for interactive exploration alongside your local SQLite state."</span>
                                    <span class="tag tag-info">"Explicit Demo"</span>
                                </div>
                            })
                        } else {
                            None
                        }}

                        <div class="telemetry-strip" aria-label="Live Workspace Counts">
                            <div class="telemetry-cell">
                                <span class="telemetry-label">"Registered Projects"</span>
                                <span class="telemetry-value">{count("projects")}</span>
                            </div>
                            <div class="telemetry-cell">
                                <span class="telemetry-label">"API Monitors"</span>
                                <span class="telemetry-value">{count("monitors")}</span>
                            </div>
                            <div class="telemetry-cell">
                                <span class="telemetry-label">"DB Connections"</span>
                                <span class="telemetry-value">{count("db_connections")}</span>
                            </div>
                            <div class="telemetry-cell">
                                <span class="telemetry-label">"MCP Servers"</span>
                                <span class="telemetry-value">{count("mcp_servers")}</span>
                            </div>
                            <div class="telemetry-cell">
                                <span class="telemetry-label">"RAG Documents"</span>
                                <span class="telemetry-value">{count("rag_documents")}</span>
                            </div>
                            <div class="telemetry-cell">
                                <span class="telemetry-label">"Open Security Findings"</span>
                                <span class="telemetry-value">{count("security_findings")}</span>
                            </div>
                        </div>

                        <TopologyCanvas
                            nodes=topo_nodes
                            edges=topo_edges
                            title="Interactive Engineering Topology Canvas (Drag to pan, click any node to inspect)"
                        />

                        <div class="split-wide-left">
                            <div class="stack">
                                <section class="panel">
                                    <div class="row-between" style="margin-bottom:10px">
                                        <h2 class="section-title" style="margin:0">"Active Projects"</h2>
                                        <button type="button" class="btn btn-sm" on:click=move |_| app.navigate(Route::Projects)>"Open Project Intelligence"</button>
                                    </div>
                                    {if projects.is_empty() {
                                        view! {
                                            <div class="state-box">
                                                <strong>"No local project directories registered yet."</strong>
                                                <span style="color:var(--ink-secondary);font-size:0.85rem">"Register an authorized repository folder in Project Intelligence to index languages, dependencies, Git status, and secret scans."</span>
                                                <button type="button" class="btn btn-primary btn-sm" on:click=move |_| app.navigate(Route::Projects)>"Register Folder"</button>
                                            </div>
                                        }.into_any()
                                    } else {
                                        view! {
                                            <div class="table-wrap">
                                                <table class="data-table">
                                                    <thead>
                                                        <tr>
                                                            <th>"Project"</th>
                                                            <th>"Primary Stack"</th>
                                                            <th>"Files"</th>
                                                            <th>"Health"</th>
                                                        </tr>
                                                    </thead>
                                                    <tbody>
                                                        {projects.into_iter().map(|p| {
                                                            let name = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                            let lang = p.get("primary_language").and_then(|v| v.as_str()).unwrap_or("Unknown").to_string();
                                                            let files = p.get("file_count").and_then(|v| v.as_i64()).unwrap_or(0);
                                                            let health = p.get("health_score").and_then(|v| v.as_i64()).unwrap_or(0);
                                                            let cls = if health >= 80 { "tag tag-ok" } else if health >= 60 { "tag tag-warn" } else { "tag tag-err" };
                                                            view! {
                                                                <tr>
                                                                    <td><strong>{name}</strong></td>
                                                                    <td class="mono">{lang}</td>
                                                                    <td class="tabular">{files}</td>
                                                                    <td><span class=cls>{format!("{health}/100")}</span></td>
                                                                </tr>
                                                            }
                                                        }).collect_view()}
                                                    </tbody>
                                                </table>
                                            </div>
                                        }.into_any()
                                    }}
                                </section>

                                <section class="panel">
                                    <div class="row-between" style="margin-bottom:10px">
                                        <h2 class="section-title" style="margin:0">"Recent Engineering Audit Activity"</h2>
                                        <button type="button" class="btn btn-sm" on:click=move |_| app.navigate(Route::Security)>"Security Center"</button>
                                    </div>
                                    {if audits.is_empty() {
                                        view! { <p style="color:var(--ink-muted);font-size:0.85rem;margin:0">"No recorded workspace mutations yet. Every sensitive action is audited here."</p> }.into_any()
                                    } else {
                                        view! {
                                            <div class="table-wrap">
                                                <table class="data-table">
                                                    <thead><tr><th>"Action"</th><th>"Summary"</th><th>"Status"</th></tr></thead>
                                                    <tbody>
                                                        {audits.into_iter().take(6).map(|a| {
                                                            let act = a.get("action").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                            let sum = a.get("summary").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                            let st = a.get("status").and_then(|v| v.as_str()).unwrap_or("ok").to_string();
                                                            view! {
                                                                <tr>
                                                                    <td class="mono">{act}</td>
                                                                    <td>{sum}</td>
                                                                    <td><span class="tag tag-ok">{st}</span></td>
                                                                </tr>
                                                            }
                                                        }).collect_view()}
                                                    </tbody>
                                                </table>
                                            </div>
                                        }.into_any()
                                    }}
                                </section>
                            </div>

                            <div class="stack">
                                <section class="panel">
                                    <h2 class="section-title">"Quick Engineering Actions"</h2>
                                    <div class="stack" style="gap:8px">
                                        <button type="button" class="btn" style="justify-content:flex-start" on:click=move |_| app.navigate(Route::ApiStudio)>"Execute REST / GraphQL request in API Studio"</button>
                                        <button type="button" class="btn" style="justify-content:flex-start" on:click=move |_| app.navigate(Route::Database)>"Inspect SQLite / Postgres tables & ERD"</button>
                                        <button type="button" class="btn" style="justify-content:flex-start" on:click=move |_| app.navigate(Route::Git)>"Inspect local Git diffs & branches"</button>
                                        <button type="button" class="btn" style="justify-content:flex-start" on:click=move |_| app.navigate(Route::Toolbox)>"Open 16 local Rust/WASM developer tools"</button>
                                        <button type="button" class="btn" style="justify-content:flex-start" on:click=move |_| app.navigate(Route::Automation)>"Inspect Automation Engine & Rattle report"</button>
                                    </div>
                                </section>

                                <section class="panel">
                                    <div class="row-between" style="margin-bottom:8px">
                                        <h2 class="section-title" style="margin:0">"AI Providers & Experimental Status"</h2>
                                        <button type="button" class="btn btn-sm" on:click=move |_| app.navigate(Route::Settings)>"Configure"</button>
                                    </div>
                                    <div class="stack" style="gap:8px">
                                        {providers.into_iter().map(|pr| {
                                            let name = pr.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let hint = pr.get("status_hint").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let has_key = pr.get("has_key").and_then(|v| v.as_bool()).unwrap_or(false);
                                            view! {
                                                <div class="row-between" style="padding:6px 0;border-bottom:1px solid var(--border-subtle)">
                                                    <div>
                                                        <div style="font-size:0.85rem;font-weight:600">{name}</div>
                                                        <div style="font-size:0.76rem;color:var(--ink-muted)">{hint}</div>
                                                    </div>
                                                    <span class=if has_key { "tag tag-info" } else { "tag tag-neutral" }>
                                                        {if has_key { "Ready" } else { "Optional" }}
                                                    </span>
                                                </div>
                                            }
                                        }).collect_view()}
                                        <div class="row-between" style="padding-top:4px">
                                            <div>
                                                <div style="font-size:0.85rem;font-weight:600">"Rattle Experimental Adapter"</div>
                                                <div style="font-size:0.76rem;color:var(--ink-muted)">"x86-64 Linux only (16-32 GiB RAM)"</div>
                                            </div>
                                            <span class="tag tag-warn">{rattle_status}</span>
                                        </div>
                                    </div>
                                </section>

                                <section class="panel">
                                    <h2 class="section-title">"API Health Monitors"</h2>
                                    {if monitors.is_empty() {
                                        view! { <p style="font-size:0.83rem;color:var(--ink-muted);margin:0">"No monitors registered. Create one in API Studio or click Load Demo Workspace."</p> }.into_any()
                                    } else {
                                        view! {
                                            <div class="stack" style="gap:6px">
                                                {monitors.into_iter().map(|m| {
                                                    let name = m.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                    let st = m.get("last_status").and_then(|v| v.as_i64()).unwrap_or(0);
                                                    let ms = m.get("last_latency_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                                                    let label = if st == 0 { "Not run".to_string() } else { format!("HTTP {st} · {ms}ms") };
                                                    view! {
                                                        <div class="row-between" style="font-size:0.82rem">
                                                            <span>{name}</span>
                                                            <span class="tag tag-neutral mono">{label}</span>
                                                        </div>
                                                    }
                                                }).collect_view()}
                                            </div>
                                        }.into_any()
                                    }}
                                </section>
                            </div>
                        </div>
                    </div>
                }.into_any()
            }}
        </div>
    }
}
