use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::components::{TopoEdgeData, TopoNodeData, TopologyCanvas};
use crate::services::api::{api_get, api_patch, api_post};
use crate::state::{event_target_value, AppState};

#[component]
pub fn DatabaseScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let connections = RwSignal::new(Vec::<Value>::new());
    let active_conn_id = RwSignal::new("db-axiom-local".to_string());
    let tables = RwSignal::new(Vec::<Value>::new());
    let sql_text = RwSignal::new(
        "SELECT id, name, description, created_at FROM workspaces LIMIT 20;".to_string(),
    );
    let query_result = RwSignal::new(Option::<Value>::None);
    let query_error = RwSignal::new(Option::<String>::None);
    let authorize_write = RwSignal::new(false);
    let running = RwSignal::new(false);

    let new_conn_name = RwSignal::new(String::new());
    let new_conn_driver = RwSignal::new("sqlite".to_string());
    let new_conn_dsn = RwSignal::new(String::new());

    let load_conns = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/database/connections").await {
                let list = v
                    .get("connections")
                    .and_then(|x| x.as_array())
                    .cloned()
                    .unwrap_or_default();
                connections.set(list);
            }
        });
    };

    let load_schema = move |cid: String| {
        spawn_local(async move {
            if let Ok(v) =
                api_get::<Value>(&format!("/api/v1/database/connections/{cid}/schema")).await
            {
                tables.set(
                    v.get("tables")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    load_conns();
    Effect::new(move |_| {
        let cid = active_conn_id.get();
        if !cid.is_empty() {
            load_schema(cid);
        }
    });

    let run_query = move |_| {
        running.set(true);
        query_error.set(None);
        let csrf = app.csrf_token.get_untracked();
        let cid = active_conn_id.get_untracked();
        let payload = serde_json::json!({
            "sql": sql_text.get_untracked(),
            "authorize_write": authorize_write.get_untracked(),
            "limit": 200
        });
        spawn_local(async move {
            match api_post::<Value, Value>(
                &format!("/api/v1/database/connections/{cid}/query"),
                &csrf,
                &payload,
            )
            .await
            {
                Ok(v) => {
                    query_result.set(Some(v));
                    running.set(false);
                }
                Err(e) => {
                    query_error.set(Some(e));
                    running.set(false);
                }
            }
        });
    };

    let add_conn = move |ev: web_sys::SubmitEvent| {
        ev.prevent_default();
        let csrf = app.csrf_token.get_untracked();
        let payload = serde_json::json!({
            "name": new_conn_name.get_untracked(),
            "driver": new_conn_driver.get_untracked(),
            "dsn": new_conn_dsn.get_untracked(),
            "allow_write": false
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/database/connections", &csrf, &payload).await {
                Ok(c) => {
                    if let Some(id) = c.get("id").and_then(|v| v.as_str()) {
                        active_conn_id.set(id.to_string());
                    }
                    new_conn_name.set(String::new());
                    new_conn_dsn.set(String::new());
                    app.notify("ok", "Database connection added in read-only mode.");
                    load_conns();
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    let erd_nodes = Signal::derive(move || {
        tables
            .get()
            .into_iter()
            .take(12)
            .enumerate()
            .map(|(i, t)| {
                let name = t
                    .get("name")
                    .and_then(|v| v.as_str())
                    .unwrap_or("")
                    .to_string();
                let cols = t
                    .get("columns")
                    .and_then(|v| v.as_array())
                    .map(|a| a.len())
                    .unwrap_or(0);
                let rows = t.get("row_estimate").and_then(|v| v.as_i64()).unwrap_or(0);
                TopoNodeData {
                    id: name.clone(),
                    label: name,
                    kind: "table".into(),
                    status: "healthy".into(),
                    layer: i % 3,
                    meta: format!("{cols} columns · {rows} rows"),
                }
            })
            .collect::<Vec<_>>()
    });

    let erd_edges = Signal::derive(move || {
        let mut edges = Vec::new();
        for t in tables.get().into_iter().take(12) {
            let from = t
                .get("name")
                .and_then(|v| v.as_str())
                .unwrap_or("")
                .to_string();
            if let Some(fks) = t.get("foreign_keys").and_then(|v| v.as_array()) {
                for fk in fks {
                    let to = fk
                        .get("ref_table")
                        .and_then(|v| v.as_str())
                        .unwrap_or("")
                        .to_string();
                    let col = fk
                        .get("column")
                        .and_then(|v| v.as_str())
                        .unwrap_or("")
                        .to_string();
                    if !to.is_empty() {
                        edges.push(TopoEdgeData {
                            from: from.clone(),
                            to,
                            label: col,
                        });
                    }
                }
            }
        }
        edges
    });

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Database Studio"</h1>
                    <p class="screen-subtitle">"Explore SQLite and PostgreSQL schemas, run statement-timeout SQL queries, inspect foreign-key ERDs, and guard write mutations."</p>
                </div>
                <span class="tag tag-ok">"Read-only by default"</span>
            </header>

            <div class="split-pane">
                <div class="stack">
                    <section class="panel stack">
                        <h2 class="section-title" style="margin:0">"Connections"</h2>
                        {move || connections.get().into_iter().map(|c| {
                            let id = c.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let id_click = id.clone();
                            let id_toggle = id.clone();
                            let id_sel = id.clone();
                            let nm = c.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let drv = c.get("driver").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let ro = c.get("read_only").and_then(|v| v.as_bool()).unwrap_or(true);
                            view! {
                                <div class="stack" style="gap:6px;padding:8px;border:1px solid var(--border-subtle);border-radius:10px">
                                    <button
                                        type="button"
                                        class=move || if active_conn_id.get() == id_sel { "nav-item glass-selection" } else { "nav-item" }
                                        style="justify-content:space-between"
                                        on:click=move |_| active_conn_id.set(id_click.clone())
                                    >
                                        <strong>{nm}</strong>
                                        <span class="tag tag-neutral mono">{drv}</span>
                                    </button>
                                    <div class="row-between" style="padding:0 4px;font-size:0.76rem">
                                        <span class=if ro { "tag tag-ok" } else { "tag tag-warn" }>
                                            {if ro { "Read-only" } else { "Write enabled" }}
                                        </span>
                                        <button type="button" class="btn btn-sm" on:click=move |_| {
                                            let csrf = app.csrf_token.get_untracked();
                                            let cid = id_toggle.clone();
                                            let next_ro = !ro;
                                            spawn_local(async move {
                                                if api_patch::<Value, Value>(&format!("/api/v1/database/connections/{cid}/readonly"), &csrf, &serde_json::json!({"read_only": next_ro})).await.is_ok() {
                                                    app.notify("info", if next_ro { "Connection locked to read-only." } else { "Write mode unlocked for this connection." });
                                                    load_conns();
                                                }
                                            });
                                        }>{if ro { "Unlock writes" } else { "Lock read-only" }}</button>
                                    </div>
                                </div>
                            }
                        }).collect_view()}
                    </section>

                    <form class="panel stack" on:submit=add_conn>
                        <h3 class="section-title" style="margin:0">"Add SQLite or PostgreSQL"</h3>
                        <input class="input" type="text" required=true placeholder="Connection label" prop:value=move || new_conn_name.get() on:input=move |ev| new_conn_name.set(event_target_value(&ev)) />
                        <select class="select" aria-label="Database Driver" prop:value=move || new_conn_driver.get() on:change=move |ev| new_conn_driver.set(event_target_value(&ev))>
                            <option value="sqlite">"SQLite (local file path)"</option>
                            <option value="postgres">"PostgreSQL (stored encrypted in Vault)"</option>
                        </select>
                        <input class="input mono" type="text" required=true placeholder="/path/to/app.db or postgres://user:pass@host/db" prop:value=move || new_conn_dsn.get() on:input=move |ev| new_conn_dsn.set(event_target_value(&ev)) />
                        <button type="submit" class="btn">"Add Connection"</button>
                    </form>

                    <section class="panel stack">
                        <h3 class="section-title" style="margin:0">"Schema Browser"</h3>
                        <div class="stack" style="gap:4px;max-height:280px;overflow-y:auto">
                            {move || tables.get().into_iter().map(|t| {
                                let name = t.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let n_click = name.clone();
                                let rows = t.get("row_estimate").and_then(|v| v.as_i64()).unwrap_or(0);
                                view! {
                                    <button type="button" class="nav-item" style="justify-content:space-between;min-height:32px" on:click=move |_| {
                                        sql_text.set(format!("SELECT * FROM \"{}\" LIMIT 50;", n_click));
                                    }>
                                        <span class="mono" style="font-size:0.8rem">{name}</span>
                                        <span class="tag tag-neutral tabular">{rows}</span>
                                    </button>
                                }
                            }).collect_view()}
                        </div>
                    </section>
                </div>

                <div class="stack">
                    <section class="panel stack">
                        <div class="row-between">
                            <h2 class="section-title" style="margin:0">"SQL Editor (10s timeout · 200 row cap)"</h2>
                            <div class="row">
                                <label style="display:inline-flex;align-items:center;gap:6px;font-size:0.82rem;color:var(--ink-secondary)">
                                    <input type="checkbox" prop:checked=move || authorize_write.get() on:change=move |ev| {
                                        use wasm_bindgen::JsCast;
                                        if let Some(el) = ev.target().and_then(|t| t.dyn_into::<web_sys::HtmlInputElement>().ok()) {
                                            authorize_write.set(el.checked());
                                        }
                                    } />
                                    "Authorize write SQL"
                                </label>
                                <button type="button" class="btn btn-primary" disabled=move || running.get() on:click=run_query>
                                    {move || if running.get() { "Running..." } else { "Run SQL" }}
                                </button>
                            </div>
                        </div>
                        <textarea class="textarea mono" rows="5" aria-label="SQL Query Editor" prop:value=move || sql_text.get() on:input=move |ev| sql_text.set(event_target_value(&ev))></textarea>

                        {move || query_error.get().map(|e| view! {
                            <div class="state-box error" role="alert"><strong>"SQL execution error"</strong><span>{e}</span></div>
                        })}

                        {move || {
                            let Some(res) = query_result.get() else {
                                return view! { <p style="font-size:0.84rem;color:var(--ink-muted);margin:0">"Select any table in the Schema Browser or write a SQL query and click Run SQL."</p> }.into_any();
                            };
                            let cols = res.get("columns").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                            let rows = res.get("rows").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                            let dur = res.get("duration_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                            let rc = res.get("row_count").and_then(|v| v.as_i64()).unwrap_or(0);
                            view! {
                                <div class="stack">
                                    <div class="row">
                                        <span class="tag tag-ok tabular">{format!("{rc} rows")}</span>
                                        <span class="tag tag-neutral tabular">{format!("{dur} ms")}</span>
                                    </div>
                                    <div class="table-wrap" style="max-height:320px;overflow:auto">
                                        <table class="data-table">
                                            <thead>
                                                <tr>
                                                    {cols.into_iter().map(|c| view! { <th class="mono">{c.as_str().unwrap_or("").to_string()}</th> }).collect_view()}
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {rows.into_iter().map(|r| {
                                                    let cells = r.as_array().cloned().unwrap_or_default();
                                                    view! {
                                                        <tr>
                                                            {cells.into_iter().map(|cell| {
                                                                let s = match cell {
                                                                    Value::Null => "NULL".to_string(),
                                                                    Value::String(x) => x,
                                                                    other => other.to_string(),
                                                                };
                                                                let short: String = s.chars().take(90).collect();
                                                                view! { <td class="mono" style="font-size:0.78rem">{short}</td> }
                                                            }).collect_view()}
                                                        </tr>
                                                    }
                                                }).collect_view()}
                                            </tbody>
                                        </table>
                                    </div>
                                </div>
                            }.into_any()
                        }}
                    </section>

                    <TopologyCanvas nodes=erd_nodes edges=erd_edges title="Entity-Relationship Diagram (Auto-derived from Foreign Keys)" />
                </div>
            </div>
        </div>
    }
}
