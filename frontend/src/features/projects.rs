use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::components::{TopoEdgeData, TopoNodeData, TopologyCanvas};
use crate::services::api::{api_delete, api_get, api_post};
use crate::state::{event_target_value, AppState};

#[component]
pub fn ProjectsScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let projects = RwSignal::new(Vec::<Value>::new());
    let selected = RwSignal::new(Option::<Value>::None);
    let files = RwSignal::new(Vec::<Value>::new());
    let file_content = RwSignal::new(String::new());
    let selected_file_path = RwSignal::new(String::new());
    let search_hits = RwSignal::new(Vec::<Value>::new());

    let new_name = RwSignal::new(String::new());
    let new_path = RwSignal::new("/Users/dandisetiawan/Documents/web/axiom".to_string());
    let new_desc = RwSignal::new(String::new());
    let file_filter = RwSignal::new(String::new());
    let content_query = RwSignal::new(String::new());
    let busy = RwSignal::new(false);
    let err_msg = RwSignal::new(Option::<String>::None);

    let load_projects = move || {
        spawn_local(async move {
            match api_get::<Value>("/api/v1/projects").await {
                Ok(v) => {
                    let list = v
                        .get("projects")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default();
                    if selected.get_untracked().is_none() {
                        if let Some(first) = list.first().cloned() {
                            selected.set(Some(first));
                        }
                    }
                    projects.set(list);
                }
                Err(e) => err_msg.set(Some(e)),
            }
        });
    };

    let load_files = move |pid: String, q: String| {
        spawn_local(async move {
            let url = format!(
                "/api/v1/projects/{pid}/files?q={}",
                axiom_core::encoding::url_encode(&q)
            );
            if let Ok(v) = api_get::<Value>(&url).await {
                files.set(
                    v.get("files")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    load_projects();

    Effect::new(move |_| {
        if let Some(p) = selected.get() {
            if let Some(pid) = p.get("id").and_then(|v| v.as_str()) {
                load_files(pid.to_string(), file_filter.get());
            }
        }
    });

    let register_project = move |ev: web_sys::SubmitEvent| {
        ev.prevent_default();
        busy.set(true);
        err_msg.set(None);
        let csrf = app.csrf_token.get_untracked();
        let body = serde_json::json!({
            "name": new_name.get_untracked(),
            "root_path": new_path.get_untracked(),
            "description": new_desc.get_untracked(),
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/projects", &csrf, &body).await {
                Ok(created) => {
                    selected.set(Some(created));
                    new_name.set(String::new());
                    new_desc.set(String::new());
                    app.notify("ok", "Authorized project registered and indexed.");
                    busy.set(false);
                    load_projects();
                }
                Err(e) => {
                    err_msg.set(Some(e));
                    busy.set(false);
                }
            }
        });
    };

    let dep_nodes = Signal::derive(move || {
        let Some(p) = selected.get() else {
            return vec![];
        };
        let pname = p
            .get("name")
            .and_then(|v| v.as_str())
            .unwrap_or("Project")
            .to_string();
        let mut nodes = vec![TopoNodeData {
            id: "root".into(),
            label: pname,
            kind: "project".into(),
            status: "healthy".into(),
            layer: 0,
            meta: p
                .get("root_path")
                .and_then(|v| v.as_str())
                .unwrap_or("")
                .into(),
        }];
        if let Some(fws) = p.get("frameworks").and_then(|v| v.as_array()) {
            for (i, fw) in fws.iter().take(6).enumerate() {
                if let Some(s) = fw.as_str() {
                    nodes.push(TopoNodeData {
                        id: format!("fw-{i}"),
                        label: s.into(),
                        kind: "framework".into(),
                        status: "ready".into(),
                        layer: 1,
                        meta: "Detected stack component".into(),
                    });
                }
            }
        }
        if let Some(deps) = p
            .pointer("/summary/dependencies")
            .and_then(|v| v.as_array())
        {
            for (i, d) in deps.iter().take(6).enumerate() {
                let dname = d
                    .get("name")
                    .and_then(|v| v.as_str())
                    .unwrap_or("dep")
                    .to_string();
                let dver = d
                    .get("version")
                    .and_then(|v| v.as_str())
                    .unwrap_or("")
                    .to_string();
                nodes.push(TopoNodeData {
                    id: format!("dep-{i}"),
                    label: dname,
                    kind: d
                        .get("ecosystem")
                        .and_then(|v| v.as_str())
                        .unwrap_or("dep")
                        .into(),
                    status: "healthy".into(),
                    layer: 2,
                    meta: dver,
                });
            }
        }
        nodes
    });

    let dep_edges = Signal::derive(move || {
        let ns = dep_nodes.get();
        let mut edges = vec![];
        for n in &ns {
            if n.layer == 1 {
                edges.push(TopoEdgeData {
                    from: "root".into(),
                    to: n.id.clone(),
                    label: "stack".into(),
                });
            } else if n.layer == 2 {
                let parent = ns
                    .iter()
                    .find(|x| x.layer == 1)
                    .map(|x| x.id.clone())
                    .unwrap_or_else(|| "root".into());
                edges.push(TopoEdgeData {
                    from: parent,
                    to: n.id.clone(),
                    label: "dep".into(),
                });
            }
        }
        edges
    });

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Project Intelligence Engine"</h1>
                    <p class="screen-subtitle">"Register explicitly authorized local repositories to analyze languages, dependencies, build systems, schemas, technical debt, and exposed secrets."</p>
                </div>
            </header>

            {move || err_msg.get().map(|e| view! {
                <div class="state-box error" role="alert"><strong>"Project error"</strong><span>{e}</span></div>
            })}

            <div class="split-pane">
                <div class="stack">
                    <form class="panel stack" on:submit=register_project>
                        <h2 class="section-title" style="margin:0">"Register Authorized Folder"</h2>
                        <div class="field-group">
                            <label class="field-label" for="proj-path">"Local Directory Path"</label>
                            <input
                                id="proj-path"
                                class="input mono"
                                type="text"
                                required=true
                                placeholder="/Users/you/projects/service"
                                prop:value=move || new_path.get()
                                on:input=move |ev| new_path.set(event_target_value(&ev))
                            />
                        </div>
                        <div class="field-group">
                            <label class="field-label" for="proj-name">"Display Name (optional)"</label>
                            <input
                                id="proj-name"
                                class="input"
                                type="text"
                                placeholder="AXIOM Monorepo"
                                prop:value=move || new_name.get()
                                on:input=move |ev| new_name.set(event_target_value(&ev))
                            />
                        </div>
                        <button type="submit" class="btn btn-primary" disabled=move || busy.get()>
                            {move || if busy.get() { "Indexing..." } else { "Authorize & Index Folder" }}
                        </button>
                    </form>

                    <section class="panel stack">
                        <h2 class="section-title" style="margin:0">"Registered Projects"</h2>
                        {move || {
                            let list = projects.get();
                            if list.is_empty() {
                                view! {
                                    <div class="state-box">
                                        <strong>"No folders registered yet"</strong>
                                        <span style="font-size:0.83rem;color:var(--ink-secondary)">"Authorize your local AXIOM workspace or another repository above to begin indexing."</span>
                                    </div>
                                }.into_any()
                            } else {
                                list.into_iter().map(|p| {
                                    let pid = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let name = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let lang = p.get("primary_language").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let fc = p.get("file_count").and_then(|v| v.as_i64()).unwrap_or(0);
                                    let p_clone = p.clone();
                                    let pid_sel = pid.clone();
                                    let is_sel = move || selected.get().and_then(|x| x.get("id").and_then(|v| v.as_str()).map(|s| s == pid_sel)).unwrap_or(false);
                                    view! {
                                        <button
                                            type="button"
                                            class=move || if is_sel() { "nav-item glass-selection" } else { "nav-item" }
                                            style="justify-content:space-between;border:1px solid var(--border-subtle)"
                                            on:click=move |_| selected.set(Some(p_clone.clone()))
                                        >
                                            <span><strong>{name}</strong></span>
                                            <span class="tag tag-neutral mono">{format!("{lang} · {fc}")}</span>
                                        </button>
                                    }
                                }).collect_view().into_any()
                            }
                        }}
                    </section>
                </div>

                <div class="stack">
                    {move || {
                        let Some(p) = selected.get() else {
                            return view! {
                                <div class="panel state-box">
                                    <strong>"Select or register a project"</strong>
                                    <span style="color:var(--ink-secondary)">"Architecture graph, dependency list, file tree, and recommendations appear here once indexed."</span>
                                </div>
                            }.into_any();
                        };
                        let pid = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                        let pid_idx = pid.clone();
                        let pid_del = pid.clone();
                        let pid_search = pid.clone();
                        let pname = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                        let proot = p.get("root_path").and_then(|v| v.as_str()).unwrap_or("").to_string();
                        let health = p.get("health_score").and_then(|v| v.as_i64()).unwrap_or(0);
                        let fc = p.get("file_count").and_then(|v| v.as_i64()).unwrap_or(0);
                        let todos = p.pointer("/summary/todo_count").and_then(|v| v.as_i64()).unwrap_or(0);
                        let tests = p.pointer("/summary/test_files").and_then(|v| v.as_i64()).unwrap_or(0);
                        let secrets = p.pointer("/summary/secret_findings").and_then(|v| v.as_i64()).unwrap_or(0);
                        let recs = p.pointer("/summary/recommendations").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                        let deps = p.pointer("/summary/dependencies").and_then(|v| v.as_array()).cloned().unwrap_or_default();

                        view! {
                            <div class="stack">
                                <section class="panel stack">
                                    <div class="row-between">
                                        <div>
                                            <h2 class="section-title" style="margin:0">{pname}</h2>
                                            <div class="mono" style="font-size:0.78rem;color:var(--ink-muted)">{proot}</div>
                                        </div>
                                        <div class="row">
                                            <button type="button" class="btn btn-sm" on:click=move |_| {
                                                let csrf = app.csrf_token.get_untracked();
                                                let id = pid_idx.clone();
                                                spawn_local(async move {
                                                    if let Ok(upd) = api_post::<Value, Value>(&format!("/api/v1/projects/{id}/index"), &csrf, &serde_json::json!({})).await {
                                                        selected.set(Some(upd));
                                                        app.notify("ok", "Incremental project re-index complete.");
                                                        load_projects();
                                                    }
                                                });
                                            }>"Re-index Now"</button>
                                            <button type="button" class="btn btn-danger btn-sm" on:click=move |_| {
                                                let csrf = app.csrf_token.get_untracked();
                                                let id = pid_del.clone();
                                                spawn_local(async move {
                                                    if api_delete::<Value>(&format!("/api/v1/projects/{id}"), &csrf).await.is_ok() {
                                                        selected.set(None);
                                                        app.notify("info", "Project unregistered (source files on disk untouched).");
                                                        load_projects();
                                                    }
                                                });
                                            }>"Unregister"</button>
                                        </div>
                                    </div>

                                    <div class="telemetry-strip">
                                        <div class="telemetry-cell"><span class="telemetry-label">"Health Score"</span><span class="telemetry-value">{format!("{health}/100")}</span></div>
                                        <div class="telemetry-cell"><span class="telemetry-label">"Indexed Files"</span><span class="telemetry-value">{fc}</span></div>
                                        <div class="telemetry-cell"><span class="telemetry-label">"Test Files"</span><span class="telemetry-value">{tests}</span></div>
                                        <div class="telemetry-cell"><span class="telemetry-label">"TODO / FIXME"</span><span class="telemetry-value">{todos}</span></div>
                                        <div class="telemetry-cell"><span class="telemetry-label">"Secret Alerts"</span><span class="telemetry-value">{secrets}</span></div>
                                    </div>

                                    <div>
                                        <h3 class="section-title">"Engineering Recommendations"</h3>
                                        <ul style="margin:0;padding-left:18px;font-size:0.86rem;color:var(--ink-secondary)">
                                            {recs.into_iter().map(|r| view! { <li>{r.as_str().unwrap_or("").to_string()}</li> }).collect_view()}
                                        </ul>
                                    </div>
                                </section>

                                <TopologyCanvas nodes=dep_nodes edges=dep_edges title="Project Stack & Dependency Graph" />

                                <section class="panel stack">
                                    <div class="row-between">
                                        <h3 class="section-title" style="margin:0">"Searchable Source Explorer"</h3>
                                        <div class="row">
                                            <input
                                                class="input"
                                                style="width:200px"
                                                type="search"
                                                placeholder="Search inside files..."
                                                prop:value=move || content_query.get()
                                                on:input=move |ev| content_query.set(event_target_value(&ev))
                                            />
                                            <button type="button" class="btn btn-sm" on:click=move |_| {
                                                let id = pid_search.clone();
                                                let q = content_query.get_untracked();
                                                spawn_local(async move {
                                                    let url = format!("/api/v1/projects/search?project_id={id}&q={}", axiom_core::encoding::url_encode(&q));
                                                    if let Ok(v) = api_get::<Value>(&url).await {
                                                        search_hits.set(v.get("hits").and_then(|x| x.as_array()).cloned().unwrap_or_default());
                                                    }
                                                });
                                            }>"Search Code"</button>
                                        </div>
                                    </div>

                                    {move || {
                                        let hits = search_hits.get();
                                        if hits.is_empty() {
                                            None
                                        } else {
                                            Some(view! {
                                                <div class="table-wrap">
                                                    <table class="data-table">
                                                        <thead><tr><th>"File"</th><th>"Line"</th><th>"Match"</th></tr></thead>
                                                        <tbody>
                                                            {hits.into_iter().take(15).map(|h| {
                                                                let rp = h.get("rel_path").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                                let ln = h.get("line").and_then(|v| v.as_i64()).unwrap_or(0);
                                                                let sn = h.get("snippet").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                                view! {
                                                                    <tr><td class="mono">{rp}</td><td class="tabular">{ln}</td><td class="mono">{sn}</td></tr>
                                                                }
                                                            }).collect_view()}
                                                        </tbody>
                                                    </table>
                                                </div>
                                            })
                                        }
                                    }}

                                    <div class="split-even">
                                        <div class="stack">
                                            <input
                                                class="input"
                                                type="search"
                                                placeholder="Filter file tree..."
                                                prop:value=move || file_filter.get()
                                                on:input=move |ev| file_filter.set(event_target_value(&ev))
                                            />
                                            <div class="table-wrap" style="max-height:320px;overflow-y:auto">
                                                <table class="data-table">
                                                    <thead><tr><th>"Path"</th><th>"Lang"</th><th>"Lines"</th></tr></thead>
                                                    <tbody>
                                                        {move || {
                                                            let cur_pid = pid.clone();
                                                            files.get().into_iter().take(80).map(move |f| {
                                                                let rp = f.get("rel_path").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                                let rp_click = rp.clone();
                                                                let p_for_read = cur_pid.clone();
                                                                let lang = f.get("language").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                                let lines = f.get("line_count").and_then(|v| v.as_i64()).unwrap_or(0);
                                                                view! {
                                                                    <tr>
                                                                        <td>
                                                                            <button type="button" class="btn btn-sm" style="border:none;padding:2px 4px;min-height:24px" on:click=move |_| {
                                                                                let path_q = rp_click.clone();
                                                                                let id_q = p_for_read.clone();
                                                                                selected_file_path.set(path_q.clone());
                                                                                spawn_local(async move {
                                                                                    let url = format!("/api/v1/projects/{id_q}/file?path={}", axiom_core::encoding::url_encode(&path_q));
                                                                                    match api_get::<Value>(&url).await {
                                                                                        Ok(v) => file_content.set(v.get("content").and_then(|c| c.as_str()).unwrap_or("").to_string()),
                                                                                        Err(e) => file_content.set(format!("Unable to read file: {e}")),
                                                                                    }
                                                                                });
                                                                            }>{rp}</button>
                                                                        </td>
                                                                        <td class="mono">{lang}</td>
                                                                        <td class="tabular">{lines}</td>
                                                                    </tr>
                                                                }
                                                            }).collect_view()
                                                        }}
                                                    </tbody>
                                                </table>
                                            </div>
                                        </div>

                                        <div class="stack">
                                            <div class="row-between">
                                                <strong class="mono" style="font-size:0.8rem">
                                                    {move || {
                                                        let s = selected_file_path.get();
                                                        if s.is_empty() { "Select a file to inspect source".to_string() } else { s }
                                                    }}
                                                </strong>
                                                <span class="tag tag-neutral">"Read-only viewer"</span>
                                            </div>
                                            <pre class="code-viewer" style="min-height:260px">
                                                {move || {
                                                    let c = file_content.get();
                                                    if c.is_empty() { "Click any indexed file on the left to inspect its contents securely inside the approved workspace root.".to_string() } else { c }
                                                }}
                                            </pre>
                                        </div>
                                    </div>
                                </section>

                                {if !deps.is_empty() {
                                    Some(view! {
                                        <section class="panel stack">
                                            <h3 class="section-title" style="margin:0">{format!("Detected Dependencies ({})", deps.len())}</h3>
                                            <div class="table-wrap" style="max-height:240px;overflow-y:auto">
                                                <table class="data-table">
                                                    <thead><tr><th>"Ecosystem"</th><th>"Package"</th><th>"Version"</th></tr></thead>
                                                    <tbody>
                                                        {deps.into_iter().take(40).map(|d| {
                                                            let eco = d.get("ecosystem").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                            let nm = d.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                            let ver = d.get("version").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                            view! {
                                                                <tr><td><span class="tag tag-info">{eco}</span></td><td class="mono">{nm}</td><td class="mono">{ver}</td></tr>
                                                            }
                                                        }).collect_view()}
                                                    </tbody>
                                                </table>
                                            </div>
                                        </section>
                                    })
                                } else {
                                    None
                                }}
                            </div>
                        }.into_any()
                    }}
                </div>
            </div>
        </div>
    }
}
