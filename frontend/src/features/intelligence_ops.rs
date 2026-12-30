use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::components::{TopoEdgeData, TopoNodeData, TopologyCanvas};
use crate::services::api::{api_delete, api_get, api_post};
use crate::state::{event_target_value, AppState};

// --- 1. MCP Command Center ---
#[component]
pub fn McpScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let servers = RwSignal::new(Vec::<Value>::new());
    let name = RwSignal::new(String::new());
    let transport = RwSignal::new("http".to_string());
    let command = RwSignal::new("figcraft-mcp".to_string());
    let endpoint = RwSignal::new("http://127.0.0.1:7979/mcp".to_string());
    let err_msg = RwSignal::new(Option::<String>::None);

    let load_mcp = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/mcp/servers").await {
                servers.set(
                    v.get("servers")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };
    load_mcp();

    let register = move |ev: web_sys::SubmitEvent| {
        ev.prevent_default();
        err_msg.set(None);
        let csrf = app.csrf_token.get_untracked();
        let payload = serde_json::json!({
            "name": name.get_untracked(),
            "transport": transport.get_untracked(),
            "command": command.get_untracked(),
            "args": [],
            "endpoint_url": endpoint.get_untracked(),
            "allow_mutations": false
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/mcp/servers", &csrf, &payload).await {
                Ok(_) => {
                    name.set(String::new());
                    app.notify("ok", "MCP server registered.");
                    load_mcp();
                }
                Err(e) => err_msg.set(Some(e)),
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"MCP Command Center"</h1>
                    <p class="screen-subtitle">"Standards-compliant JSON-RPC 2.0 MCP management for verified Stdio and Streamable HTTP servers. External outputs are treated strictly as untrusted data."</p>
                </div>
                <span class="tag tag-warn">"Approval required for tool calls"</span>
            </header>

            {move || err_msg.get().map(|e| view! { <div class="state-box error" role="alert">{e}</div> })}

            <div class="split-pane">
                <form class="panel stack" on:submit=register>
                    <h2 class="section-title" style="margin:0">"Register MCP Server"</h2>
                    <div class="field-group"><label class="field-label" for="mcp-name">"Server Name"</label><input id="mcp-name" class="input" required=true placeholder="Local FigCraft MCP" prop:value=move || name.get() on:input=move |ev| name.set(event_target_value(&ev)) /></div>
                    <div class="field-group">
                        <label class="field-label" for="mcp-tr">"Transport"</label>
                        <select id="mcp-tr" class="select" prop:value=move || transport.get() on:change=move |ev| transport.set(event_target_value(&ev))>
                            <option value="http">"Streamable HTTP (/mcp)"</option>
                            <option value="stdio">"Local Stdio (allowlisted binaries only)"</option>
                        </select>
                    </div>
                    <Show when=move || transport.get() == "http">
                        <div class="field-group"><label class="field-label" for="mcp-ep">"Endpoint URL"</label><input id="mcp-ep" class="input mono" prop:value=move || endpoint.get() on:input=move |ev| endpoint.set(event_target_value(&ev)) /></div>
                    </Show>
                    <Show when=move || transport.get() == "stdio">
                        <div class="field-group"><label class="field-label" for="mcp-cmd">"Allowlisted Executable"</label><input id="mcp-cmd" class="input mono" prop:value=move || command.get() on:input=move |ev| command.set(event_target_value(&ev)) /></div>
                    </Show>
                    <button type="submit" class="btn btn-primary">"Register Server"</button>
                </form>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Registered MCP Servers & Live Discovery"</h2>
                    {move || {
                        let list = servers.get();
                        if list.is_empty() {
                            view! { <div class="state-box"><strong>"No MCP servers registered"</strong><span>"Register an actual local Stdio or Streamable HTTP MCP server on the left. AXIOM never fakes MCP servers or responses."</span></div> }.into_any()
                        } else {
                            list.into_iter().map(|s| {
                                let id = s.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let id_disc = id.clone();
                                let id_del = id.clone();
                                let nm = s.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let tr = s.get("transport").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let st = s.get("status").and_then(|v| v.as_str()).unwrap_or("disconnected").to_string();
                                let err = s.get("last_error").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let tools = s.get("tools").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                                let st_cls = if st == "connected" { "tag tag-ok" } else if st == "error" { "tag tag-err" } else { "tag tag-neutral" };
                                view! {
                                    <article class="reading-surface stack" style="padding:12px">
                                        <div class="row-between">
                                            <div><strong>{nm}</strong>" "<span class="tag tag-info mono">{tr}</span>" "<span class=st_cls>{st}</span></div>
                                            <div class="row">
                                                <button type="button" class="btn btn-sm" on:click=move |_| {
                                                    let csrf = app.csrf_token.get_untracked();
                                                    let sid = id_disc.clone();
                                                    spawn_local(async move {
                                                        match api_post::<Value, Value>(&format!("/api/v1/mcp/servers/{sid}/discover"), &csrf, &serde_json::json!({})).await {
                                                            Ok(_) => { app.notify("info", "MCP discovery handshake completed."); load_mcp(); }
                                                            Err(e) => app.notify("err", e),
                                                        }
                                                    });
                                                }>"Discover"</button>
                                                <button type="button" class="btn btn-danger btn-sm" on:click=move |_| {
                                                    let csrf = app.csrf_token.get_untracked();
                                                    let sid = id_del.clone();
                                                    spawn_local(async move {
                                                        if api_delete::<Value>(&format!("/api/v1/mcp/servers/{sid}"), &csrf).await.is_ok() {
                                                            load_mcp();
                                                        }
                                                    });
                                                }>"Remove"</button>
                                            </div>
                                        </div>
                                        {if !err.is_empty() { Some(view! { <div class="state-box error">{err}</div> }) } else { None }}
                                        <div style="font-size:0.82rem;color:var(--ink-secondary)">{format!("Discovered tools: {}", tools.len())}</div>
                                    </article>
                                }
                            }).collect_view().into_any()
                        }
                    }}
                </section>
            </div>
        </div>
    }
}

// --- 2. AI Agent Studio ---
#[component]
pub fn AgentsScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let agents = RwSignal::new(Vec::<Value>::new());
    let selected = RwSignal::new(Option::<Value>::None);
    let runs = RwSignal::new(Vec::<Value>::new());
    let name = RwSignal::new(String::new());
    let sys_prompt =
        RwSignal::new("Review architecture constraints and cite local RAG context.".to_string());
    let run_input =
        RwSignal::new("Summarize AXIOM security boundaries and Rattle compatibility.".to_string());

    let load_agents = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/agents").await {
                let list = v
                    .get("agents")
                    .and_then(|x| x.as_array())
                    .cloned()
                    .unwrap_or_default();
                if selected.get_untracked().is_none() {
                    if let Some(first) = list.first().cloned() {
                        selected.set(Some(first));
                    }
                }
                agents.set(list);
            }
        });
    };

    let load_runs = move |aid: String| {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>(&format!("/api/v1/agents/{aid}/runs")).await {
                runs.set(
                    v.get("runs")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    load_agents();
    Effect::new(move |_| {
        if let Some(a) = selected.get() {
            if let Some(id) = a.get("id").and_then(|v| v.as_str()) {
                load_runs(id.to_string());
            }
        }
    });

    let agent_graph_nodes = Signal::derive(move || {
        let nm = selected
            .get()
            .and_then(|a| a.get("name").and_then(|v| v.as_str()).map(String::from))
            .unwrap_or_else(|| "Agent".into());
        vec![
            TopoNodeData {
                id: "in".into(),
                label: "User Task Input".into(),
                kind: "trigger".into(),
                status: "ready".into(),
                layer: 0,
                meta: "Validated input".into(),
            },
            TopoNodeData {
                id: "rag".into(),
                label: "Local RAG Context".into(),
                kind: "context".into(),
                status: "healthy".into(),
                layer: 1,
                meta: "Hybrid BM25+Vector".into(),
            },
            TopoNodeData {
                id: "gate".into(),
                label: "Human Approval Gate".into(),
                kind: "policy".into(),
                status: "ready".into(),
                layer: 2,
                meta: "Explicit checkpoint".into(),
            },
            TopoNodeData {
                id: "ag".into(),
                label: nm,
                kind: "agent".into(),
                status: "healthy".into(),
                layer: 3,
                meta: "Bounded steps & timeout".into(),
            },
        ]
    });
    let agent_graph_edges = Signal::derive(move || {
        vec![
            TopoEdgeData {
                from: "in".into(),
                to: "rag".into(),
                label: "retrieve".into(),
            },
            TopoEdgeData {
                from: "rag".into(),
                to: "gate".into(),
                label: "policy check".into(),
            },
            TopoEdgeData {
                from: "gate".into(),
                to: "ag".into(),
                label: "approved".into(),
            },
        ]
    });

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"AI Agent Studio"</h1>
                    <p class="screen-subtitle">"Bounded Go agent execution with max steps, context timeouts, RAG grounding, and mandatory human approval checkpoints (no unrestricted shell agents)."</p>
                </div>
            </header>

            <TopologyCanvas nodes=agent_graph_nodes edges=agent_graph_edges title="Visual Agent Execution Graph & Approval Pipeline" />

            <div class="split-pane">
                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Create Bounded Agent"</h2>
                    <input class="input" placeholder="Agent name" prop:value=move || name.get() on:input=move |ev| name.set(event_target_value(&ev)) />
                    <textarea class="textarea" rows="3" prop:value=move || sys_prompt.get() on:input=move |ev| sys_prompt.set(event_target_value(&ev))></textarea>
                    <button type="button" class="btn btn-primary" on:click=move |_| {
                        let csrf = app.csrf_token.get_untracked();
                        let payload = serde_json::json!({
                            "name": name.get_untracked(),
                            "system_prompt": sys_prompt.get_untracked(),
                            "approved_tools": ["rag.search"],
                            "context_sources": ["local-rag"],
                            "max_steps": 5,
                            "timeout_seconds": 30,
                            "require_approval": true
                        });
                        spawn_local(async move {
                            match api_post::<Value, Value>("/api/v1/agents", &csrf, &payload).await {
                                Ok(saved) => { selected.set(Some(saved)); name.set(String::new()); app.notify("ok", "Agent definition saved."); load_agents(); }
                                Err(e) => app.notify("err", e),
                            }
                        });
                    }>"Save Agent"</button>

                    <div class="stack" style="gap:6px">
                        {move || agents.get().into_iter().map(|a| {
                            let nm = a.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let ac = a.clone();
                            view! { <button type="button" class="nav-item" style="border:1px solid var(--border-subtle)" on:click=move |_| selected.set(Some(ac.clone()))>{nm}</button> }
                        }).collect_view()}
                    </div>
                </section>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Run Agent & Approval Checkpoints"</h2>
                    <div class="row">
                        <input class="input" style="flex:1 1 240px" prop:value=move || run_input.get() on:input=move |ev| run_input.set(event_target_value(&ev)) />
                        <button type="button" class="btn btn-primary" on:click=move |_| {
                            let Some(aid) = selected.get_untracked().and_then(|a| a.get("id").and_then(|v| v.as_str()).map(String::from)) else {
                                app.notify("err", "Create or select an agent first.");
                                return;
                            };
                            let csrf = app.csrf_token.get_untracked();
                            let inp = run_input.get_untracked();
                            spawn_local(async move {
                                match api_post::<Value, Value>(&format!("/api/v1/agents/{aid}/run"), &csrf, &serde_json::json!({"input": inp})).await {
                                    Ok(_) => { app.notify("info", "Agent run started (paused at approval gate if enabled)."); load_runs(aid); }
                                    Err(e) => app.notify("err", e),
                                }
                            });
                        }>"Execute Agent"</button>
                    </div>
                    <div class="stack" style="gap:10px">
                        {move || {
                            let list = runs.get();
                            if list.is_empty() {
                                view! { <div class="state-box"><strong>"No runs yet"</strong><span>"Select an agent and click Execute Agent to observe the approval checkpoint and structured step log."</span></div> }.into_any()
                            } else {
                                list.into_iter().map(|r| {
                                    let rid = r.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let aid = r.get("agent_id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let st = r.get("status").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let out = r.get("output_text").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let steps = r.get("steps").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                                    let rid_ap = rid.clone();
                                    let aid_ap = aid.clone();
                                    let rid_rj = rid.clone();
                                    let aid_rj = aid.clone();
                                    view! {
                                        <article class="reading-surface stack" style="padding:12px">
                                            <div class="row-between">
                                                <span class="tag tag-info">{st.clone()}</span>
                                                {if st == "awaiting_approval" {
                                                    Some(view! {
                                                        <div class="row">
                                                            <button type="button" class="btn btn-primary btn-sm" on:click=move |_| {
                                                                let csrf = app.csrf_token.get_untracked();
                                                                let r_id = rid_ap.clone();
                                                                let a_id = aid_ap.clone();
                                                                spawn_local(async move {
                                                                    if api_post::<Value, Value>(&format!("/api/v1/agents/runs/{r_id}/decide"), &csrf, &serde_json::json!({"approve": true})).await.is_ok() {
                                                                        app.notify("ok", "Checkpoint approved.");
                                                                        load_runs(a_id);
                                                                    }
                                                                });
                                                            }>"Approve & Continue"</button>
                                                            <button type="button" class="btn btn-danger btn-sm" on:click=move |_| {
                                                                let csrf = app.csrf_token.get_untracked();
                                                                let r_id = rid_rj.clone();
                                                                let a_id = aid_rj.clone();
                                                                spawn_local(async move {
                                                                    if api_post::<Value, Value>(&format!("/api/v1/agents/runs/{r_id}/decide"), &csrf, &serde_json::json!({"approve": false})).await.is_ok() {
                                                                        app.notify("info", "Checkpoint rejected.");
                                                                        load_runs(a_id);
                                                                    }
                                                                });
                                                            }>"Reject"</button>
                                                        </div>
                                                    })
                                                } else {
                                                    None
                                                }}
                                            </div>
                                            <ul style="margin:0;padding-left:18px;font-size:0.82rem;color:var(--ink-secondary)">
                                                {steps.into_iter().map(|s| view! {
                                                    <li><strong class="mono">{s.get("kind").and_then(|v| v.as_str()).unwrap_or("").to_string()}</strong>": "{s.get("detail").and_then(|v| v.as_str()).unwrap_or("").to_string()}</li>
                                                }).collect_view()}
                                            </ul>
                                            {if !out.is_empty() { Some(view! { <pre class="code-viewer">{out}</pre> }) } else { None }}
                                        </article>
                                    }
                                }).collect_view().into_any()
                            }
                        }}
                    </div>
                </section>
            </div>
        </div>
    }
}

// --- 3. RAG Engineering Studio ---
#[component]
pub fn RagScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let docs = RwSignal::new(Vec::<Value>::new());
    let hits = RwSignal::new(Vec::<Value>::new());
    let title = RwSignal::new(String::new());
    let content = RwSignal::new(String::new());
    let chunk_chars = RwSignal::new("600".to_string());
    let query = RwSignal::new("AES-256-GCM loopback security".to_string());
    let allow_ext = RwSignal::new(false);

    let load_docs = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/rag/documents").await {
                docs.set(
                    v.get("documents")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };
    load_docs();

    let ingest = move |ev: web_sys::SubmitEvent| {
        ev.prevent_default();
        let csrf = app.csrf_token.get_untracked();
        let cc: i64 = chunk_chars.get_untracked().parse().unwrap_or(600);
        let payload = serde_json::json!({
            "title": title.get_untracked(),
            "content": content.get_untracked(),
            "chunk_chars": cc,
            "overlap_chars": cc / 8,
            "allow_external_ai": allow_ext.get_untracked()
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/rag/ingest", &csrf, &payload).await {
                Ok(_) => {
                    title.set(String::new());
                    content.set(String::new());
                    app.notify(
                        "ok",
                        "Document chunked and indexed into SQLite FTS5 + Local Vector store.",
                    );
                    load_docs();
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    let search = move |_| {
        let csrf = app.csrf_token.get_untracked();
        let q = query.get_untracked();
        spawn_local(async move {
            if let Ok(v) = api_post::<Value, Value>(
                "/api/v1/rag/search",
                &csrf,
                &serde_json::json!({"query": q, "top_k": 6}),
            )
            .await
            {
                hits.set(
                    v.get("results")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"RAG Engineering Studio"</h1>
                    <p class="screen-subtitle">"Local-first structure-aware chunking with hybrid SQLite FTS5 BM25 + local cosine vector search merged via Reciprocal Rank Fusion (RRF)."</p>
                </div>
                <span class="tag tag-ok">"Formats: .md .txt .json .go .rs .sql .yaml .csv .html"</span>
            </header>

            <div class="split-even">
                <form class="panel stack" on:submit=ingest>
                    <h2 class="section-title" style="margin:0">"Ingest Local Document"</h2>
                    <input class="input" required=true placeholder="Document title" prop:value=move || title.get() on:input=move |ev| title.set(event_target_value(&ev)) />
                    <textarea class="textarea mono" rows="6" required=true placeholder="Paste Markdown, SQL, Go, Rust, or architecture notes..." prop:value=move || content.get() on:input=move |ev| content.set(event_target_value(&ev))></textarea>
                    <div class="row-between">
                        <div class="row">
                            <label class="field-label" for="rag-cc">"Chunk size"</label>
                            <input id="rag-cc" class="input mono" style="width:90px" prop:value=move || chunk_chars.get() on:input=move |ev| chunk_chars.set(event_target_value(&ev)) />
                        </div>
                        <label style="font-size:0.8rem;display:inline-flex;align-items:center;gap:6px">
                            <input type="checkbox" prop:checked=move || allow_ext.get() on:change=move |ev| {
                                use wasm_bindgen::JsCast;
                                if let Some(el) = ev.target().and_then(|t| t.dyn_into::<web_sys::HtmlInputElement>().ok()) {
                                    allow_ext.set(el.checked());
                                }
                            } />
                            "Consent to external AI transmission"
                        </label>
                    </div>
                    <button type="submit" class="btn btn-primary">"Chunk & Index Locally"</button>

                    <div class="table-wrap">
                        <table class="data-table">
                            <thead><tr><th>"Indexed Document"</th><th>"Chunks"</th><th>"Privacy"</th><th>"Action"</th></tr></thead>
                            <tbody>
                                {move || {
                                    let list = docs.get();
                                    if list.is_empty() {
                                        view! { <tr><td colspan="4" style="color:var(--ink-muted)">"No documents indexed yet."</td></tr> }.into_any()
                                    } else {
                                        list.into_iter().map(|d| {
                                            let id = d.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let tt = d.get("title").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let cc = d.get("chunk_count").and_then(|v| v.as_i64()).unwrap_or(0);
                                            let ext = d.get("allow_external_ai").and_then(|v| v.as_bool()).unwrap_or(false);
                                            view! {
                                                <tr>
                                                    <td><strong>{tt}</strong></td>
                                                    <td class="tabular">{cc}</td>
                                                    <td><span class=if ext { "tag tag-warn" } else { "tag tag-ok" }>{if ext { "External OK" } else { "Local Only" }}</span></td>
                                                    <td><button type="button" class="btn btn-danger btn-sm" on:click=move |_| {
                                                        let csrf = app.csrf_token.get_untracked();
                                                        let did = id.clone();
                                                        spawn_local(async move {
                                                            if api_delete::<Value>(&format!("/api/v1/rag/documents/{did}"), &csrf).await.is_ok() { load_docs(); }
                                                        });
                                                    }>"Delete"</button></td>
                                                </tr>
                                            }
                                        }).collect_view().into_any()
                                    }
                                }}
                            </tbody>
                        </table>
                    </div>
                </form>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Hybrid Retrieval Testing (RRF)"</h2>
                    <div class="row">
                        <input class="input" style="flex:1 1 200px" placeholder="Test retrieval query..." prop:value=move || query.get() on:input=move |ev| query.set(event_target_value(&ev)) />
                        <button type="button" class="btn btn-primary" on:click=search>"Search Chunks"</button>
                    </div>
                    <div class="stack" style="gap:8px">
                        {move || {
                            let list = hits.get();
                            if list.is_empty() {
                                view! { <div class="state-box"><strong>"No retrieved chunks yet"</strong><span>"Ingest a document (or click Load Demo Workspace on Home) and run a retrieval query."</span></div> }.into_any()
                            } else {
                                list.into_iter().map(|h| {
                                    let cite = h.get("citation").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let doc_t = h.get("document_title").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let head = h.get("heading").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let txt = h.get("content").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let vs = h.get("vector_score").and_then(|v| v.as_f64()).unwrap_or(0.0);
                                    let hs = h.get("hybrid_score").and_then(|v| v.as_f64()).unwrap_or(0.0);
                                    view! {
                                        <article class="reading-surface stack" style="padding:12px">
                                            <div class="row-between">
                                                <span><span class="tag tag-info mono">{cite}</span>" "<strong>{doc_t}</strong>" · "{head}</span>
                                                <span class="tag tag-neutral mono">{format!("RRF {:.4} · cos {:.3}", hs, vs)}</span>
                                            </div>
                                            <div style="font-size:0.84rem;white-space:pre-wrap;color:var(--ink-secondary)">{txt}</div>
                                        </article>
                                    }
                                }).collect_view().into_any()
                            }
                        }}
                    </div>
                </section>
            </div>
        </div>
    }
}

// --- 4. AI Evaluation Lab ---
#[component]
pub fn EvalsScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let datasets = RwSignal::new(Vec::<Value>::new());
    let active_ds = RwSignal::new(Option::<Value>::None);
    let eval_runs = RwSignal::new(Vec::<Value>::new());
    let ds_name = RwSignal::new(String::new());
    let case_in = RwSignal::new(String::new());
    let case_exp = RwSignal::new(String::new());
    let case_rule = RwSignal::new("contains".to_string());
    let candidate_json = RwSignal::new("{\"status\":\"ok\"}".to_string());

    let load_ds = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/evals/datasets").await {
                let list = v
                    .get("datasets")
                    .and_then(|x| x.as_array())
                    .cloned()
                    .unwrap_or_default();
                if active_ds.get_untracked().is_none() {
                    if let Some(first) = list.first().cloned() {
                        active_ds.set(Some(first));
                    }
                }
                datasets.set(list);
            }
        });
    };

    let load_runs = move |did: String| {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>(&format!("/api/v1/evals/datasets/{did}/runs")).await {
                eval_runs.set(
                    v.get("runs")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    load_ds();
    Effect::new(move |_| {
        if let Some(d) = active_ds.get() {
            if let Some(id) = d.get("id").and_then(|v| v.as_str()) {
                load_runs(id.to_string());
            }
        }
    });

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"AI Evaluation Lab"</h1>
                    <p class="screen-subtitle">"Regression testing suite clearly distinguishing objective deterministic assertions (exact, contains, regex, JSON valid) from subjective AI-judged rubrics."</p>
                </div>
            </header>

            <div class="split-pane">
                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Test Datasets"</h2>
                    <div class="row">
                        <input class="input" style="flex:1 1 140px" placeholder="New dataset name" prop:value=move || ds_name.get() on:input=move |ev| ds_name.set(event_target_value(&ev)) />
                        <button type="button" class="btn btn-primary btn-sm" on:click=move |_| {
                            let csrf = app.csrf_token.get_untracked();
                            let nm = ds_name.get_untracked();
                            spawn_local(async move {
                                match api_post::<Value, Value>("/api/v1/evals/datasets", &csrf, &serde_json::json!({"name": nm})).await {
                                    Ok(d) => { active_ds.set(Some(d)); ds_name.set(String::new()); load_ds(); }
                                    Err(e) => app.notify("err", e),
                                }
                            });
                        }>"Create"</button>
                    </div>
                    <div class="stack" style="gap:6px">
                        {move || datasets.get().into_iter().map(|d| {
                            let nm = d.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let dc = d.clone();
                            view! { <button type="button" class="nav-item" style="border:1px solid var(--border-subtle)" on:click=move |_| active_ds.set(Some(dc.clone()))>{nm}</button> }
                        }).collect_view()}
                    </div>
                </section>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Test Cases & Deterministic Evaluator"</h2>
                    <div class="row">
                        <input class="input" style="flex:2 1 160px" placeholder="Case input prompt" prop:value=move || case_in.get() on:input=move |ev| case_in.set(event_target_value(&ev)) />
                        <input class="input" style="flex:1 1 120px" placeholder="Expected output" prop:value=move || case_exp.get() on:input=move |ev| case_exp.set(event_target_value(&ev)) />
                        <select class="select" style="width:140px" aria-label="Rule Type" prop:value=move || case_rule.get() on:change=move |ev| case_rule.set(event_target_value(&ev))>
                            <option value="exact">"Exact (Deterministic)"</option>
                            <option value="contains">"Contains (Deterministic)"</option>
                            <option value="regex">"Regex (Deterministic)"</option>
                            <option value="json_valid">"JSON Valid (Deterministic)"</option>
                        </select>
                        <button type="button" class="btn btn-sm" on:click=move |_| {
                            let Some(did) = active_ds.get_untracked().and_then(|d| d.get("id").and_then(|v| v.as_str()).map(String::from)) else {
                                app.notify("err", "Select or create a dataset first.");
                                return;
                            };
                            let csrf = app.csrf_token.get_untracked();
                            let body = serde_json::json!({"input_text": case_in.get_untracked(), "expected_output": case_exp.get_untracked(), "rule_type": case_rule.get_untracked()});
                            spawn_local(async move {
                                if api_post::<Value, Value>(&format!("/api/v1/evals/datasets/{did}/cases"), &csrf, &body).await.is_ok() {
                                    case_in.set(String::new());
                                    case_exp.set(String::new());
                                    app.notify("ok", "Test case added.");
                                    load_ds();
                                }
                            });
                        }>"Add Case"</button>
                    </div>

                    <div class="row">
                        <input class="input mono" style="flex:1 1 240px" placeholder="Candidate output text to score against all cases..." prop:value=move || candidate_json.get() on:input=move |ev| candidate_json.set(event_target_value(&ev)) />
                        <button type="button" class="btn btn-primary" on:click=move |_| {
                            let Some(ds) = active_ds.get_untracked() else { return; };
                            let did = ds.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let mut cmap = serde_json::Map::new();
                            let sample = candidate_json.get_untracked();
                            if let Some(cs) = ds.get("cases").and_then(|v| v.as_array()) {
                                for c in cs {
                                    if let Some(cid) = c.get("id").and_then(|v| v.as_str()) {
                                        cmap.insert(cid.to_string(), Value::String(sample.clone()));
                                    }
                                }
                            }
                            let csrf = app.csrf_token.get_untracked();
                            spawn_local(async move {
                                match api_post::<Value, Value>(&format!("/api/v1/evals/datasets/{did}/run"), &csrf, &serde_json::json!({"candidate_outputs": cmap})).await {
                                    Ok(_) => { app.notify("ok", "Deterministic evaluation run completed."); load_runs(did); }
                                    Err(e) => app.notify("err", e),
                                }
                            });
                        }>"Run Deterministic Evaluation"</button>
                    </div>

                    <div class="table-wrap">
                        <table class="data-table">
                            <thead><tr><th>"Mode"</th><th>"Model / Candidate"</th><th>"Passed"</th><th>"Pass Rate"</th></tr></thead>
                            <tbody>
                                {move || {
                                    let list = eval_runs.get();
                                    if list.is_empty() {
                                        view! { <tr><td colspan="4" style="color:var(--ink-muted)">"No evaluation runs recorded for this dataset."</td></tr> }.into_any()
                                    } else {
                                        list.into_iter().map(|r| {
                                            let mode = r.get("evaluation_mode").and_then(|v| v.as_str()).unwrap_or("deterministic").to_string();
                                            let mdl = r.get("model_label").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let p = r.get("passed_cases").and_then(|v| v.as_i64()).unwrap_or(0);
                                            let tot = r.get("total_cases").and_then(|v| v.as_i64()).unwrap_or(0);
                                            let rate = r.get("pass_rate").and_then(|v| v.as_f64()).unwrap_or(0.0) * 100.0;
                                            let mode_cls = if mode == "deterministic" { "tag tag-ok" } else { "tag tag-warn" };
                                            view! {
                                                <tr>
                                                    <td><span class=mode_cls>{mode}</span></td>
                                                    <td class="mono">{mdl}</td>
                                                    <td class="tabular">{format!("{p}/{tot}")}</td>
                                                    <td class="tabular"><strong>{format!("{rate:.1}%")}</strong></td>
                                                </tr>
                                            }
                                        }).collect_view().into_any()
                                    }
                                }}
                            </tbody>
                        </table>
                    </div>
                </section>
            </div>
        </div>
    }
}

// --- 5. Automation Engine + Verified Rattle Experimental Adapter Status ---
#[component]
pub fn AutomationScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let workflows = RwSignal::new(Vec::<Value>::new());
    let selected = RwSignal::new(Option::<Value>::None);
    let runs = RwSignal::new(Vec::<Value>::new());
    let rattle = RwSignal::new(Option::<Value>::None);
    let wf_name = RwSignal::new(String::new());
    let target_url = RwSignal::new("http://127.0.0.1:8787/api/v1/health".to_string());

    let load_wfs = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/automation/workflows").await {
                let list = v
                    .get("workflows")
                    .and_then(|x| x.as_array())
                    .cloned()
                    .unwrap_or_default();
                if selected.get_untracked().is_none() {
                    if let Some(first) = list.first().cloned() {
                        selected.set(Some(first));
                    }
                }
                workflows.set(list);
                rattle.set(v.get("rattle").cloned());
            }
        });
    };

    let load_runs = move |wid: String| {
        spawn_local(async move {
            if let Ok(v) =
                api_get::<Value>(&format!("/api/v1/automation/workflows/{wid}/runs")).await
            {
                runs.set(
                    v.get("runs")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    load_wfs();
    Effect::new(move |_| {
        if let Some(w) = selected.get() {
            if let Some(id) = w.get("id").and_then(|v| v.as_str()) {
                load_runs(id.to_string());
            }
        }
    });

    let wf_nodes = Signal::derive(move || {
        let Some(w) = selected.get() else {
            return vec![];
        };
        w.get("nodes")
            .and_then(|v| v.as_array())
            .map(|arr| {
                arr.iter()
                    .enumerate()
                    .map(|(i, n)| TopoNodeData {
                        id: n.get("id").and_then(|v| v.as_str()).unwrap_or("").into(),
                        label: n
                            .get("label")
                            .and_then(|v| v.as_str())
                            .unwrap_or("Step")
                            .into(),
                        kind: n
                            .get("type")
                            .and_then(|v| v.as_str())
                            .unwrap_or("step")
                            .into(),
                        status: "ready".into(),
                        layer: i,
                        meta: n.get("config").map(|c| c.to_string()).unwrap_or_default(),
                    })
                    .collect()
            })
            .unwrap_or_default()
    });
    let wf_edges = Signal::derive(move || {
        let Some(w) = selected.get() else {
            return vec![];
        };
        w.get("edges")
            .and_then(|v| v.as_array())
            .map(|arr| {
                arr.iter()
                    .map(|e| TopoEdgeData {
                        from: e.get("from").and_then(|v| v.as_str()).unwrap_or("").into(),
                        to: e.get("to").and_then(|v| v.as_str()).unwrap_or("").into(),
                        label: e.get("label").and_then(|v| v.as_str()).unwrap_or("").into(),
                    })
                    .collect()
            })
            .unwrap_or_default()
    });

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Automation Engine"</h1>
                    <p class="screen-subtitle">"Acyclic visual workflow DAG executor in Go with cycle validation, SSRF-guarded HTTP nodes, bounded delays, idempotency keys, and audit traces."</p>
                </div>
            </header>

            {move || rattle.get().map(|rt| {
                let reason = rt.get("reason").and_then(|v| v.as_str()).unwrap_or("").to_string();
                let active = rt.get("active_engine").and_then(|v| v.as_str()).unwrap_or("").to_string();
                let host = rt.get("host_os_arch").and_then(|v| v.as_str()).unwrap_or("").to_string();
                view! {
                    <div class="notice-banner warn">
                        <div class="stack" style="gap:3px">
                            <strong>{format!("Experimental Rattle Language Adapter: Unavailable on {host}")}</strong>
                            <span>{reason}</span>
                            <span class="mono" style="font-size:0.78rem">{format!("Active Policy Engine: {active}")}</span>
                        </div>
                        <span class="tag tag-warn">"Verified Incompatible"</span>
                    </div>
                }
            })}

            <TopologyCanvas nodes=wf_nodes edges=wf_edges title="Visual Workflow DAG Canvas (Cycle-checked)" />

            <div class="split-pane">
                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Create HTTP -> Condition -> Transform Workflow"</h2>
                    <input class="input" placeholder="Workflow name" prop:value=move || wf_name.get() on:input=move |ev| wf_name.set(event_target_value(&ev)) />
                    <input class="input mono" placeholder="Target HTTP URL" prop:value=move || target_url.get() on:input=move |ev| target_url.set(event_target_value(&ev)) />
                    <button type="button" class="btn btn-primary" on:click=move |_| {
                        let csrf = app.csrf_token.get_untracked();
                        let u = target_url.get_untracked();
                        let payload = serde_json::json!({
                            "name": wf_name.get_untracked(),
                            "trigger_type": "manual",
                            "enabled": true,
                            "nodes": [
                                {"id":"n1","type":"manual","label":"Manual Trigger","config":{}},
                                {"id":"n2","type":"http","label":"HTTP Probe","config":{"method":"GET","url":u}},
                                {"id":"n3","type":"transform","label":"Trim Result","config":{"operation":"trim","template":"{{last_output}}"}},
                                {"id":"n4","type":"notification","label":"Notify","config":{"message":"Workflow finished"}}
                            ],
                            "edges": [
                                {"from":"n1","to":"n2","label":"start"},
                                {"from":"n2","to":"n3","label":"body"},
                                {"from":"n3","to":"n4","label":"done"}
                            ]
                        });
                        spawn_local(async move {
                            match api_post::<Value, Value>("/api/v1/automation/workflows", &csrf, &payload).await {
                                Ok(saved) => { selected.set(Some(saved)); wf_name.set(String::new()); app.notify("ok", "DAG workflow saved."); load_wfs(); }
                                Err(e) => app.notify("err", e),
                            }
                        });
                    }>"Save DAG Workflow"</button>

                    <div class="stack" style="gap:6px">
                        {move || workflows.get().into_iter().map(|w| {
                            let nm = w.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let ver = w.get("version").and_then(|v| v.as_i64()).unwrap_or(1);
                            let wc = w.clone();
                            view! {
                                <button type="button" class="nav-item" style="justify-content:space-between;border:1px solid var(--border-subtle)" on:click=move |_| selected.set(Some(wc.clone()))>
                                    <span>{nm}</span><span class="tag tag-neutral">{format!("v{ver}")}</span>
                                </button>
                            }
                        }).collect_view()}
                    </div>
                </section>

                <section class="panel stack">
                    <div class="row-between">
                        <h2 class="section-title" style="margin:0">"Execution Trace"</h2>
                        <button type="button" class="btn btn-primary" on:click=move |_| {
                            let Some(wid) = selected.get_untracked().and_then(|w| w.get("id").and_then(|v| v.as_str()).map(String::from)) else {
                                app.notify("err", "Select or create a workflow first.");
                                return;
                            };
                            let csrf = app.csrf_token.get_untracked();
                            spawn_local(async move {
                                match api_post::<Value, Value>(&format!("/api/v1/automation/workflows/{wid}/execute"), &csrf, &serde_json::json!({})).await {
                                    Ok(_) => { app.notify("ok", "Workflow executed."); load_runs(wid); }
                                    Err(e) => app.notify("err", e),
                                }
                            });
                        }>"Execute Selected Workflow"</button>
                    </div>
                    <div class="stack" style="gap:8px">
                        {move || {
                            let list = runs.get();
                            if list.is_empty() {
                                view! { <div class="state-box"><strong>"No workflow executions yet"</strong><span>"Select a workflow and click Execute Selected Workflow to run the Go DAG engine."</span></div> }.into_any()
                            } else {
                                list.into_iter().take(6).map(|r| {
                                    let st = r.get("status").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let ms = r.get("duration_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                                    let logs = r.get("logs").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                                    let st_cls = if st == "completed" { "tag tag-ok" } else { "tag tag-err" };
                                    view! {
                                        <article class="reading-surface stack" style="padding:12px">
                                            <div class="row-between">
                                                <span class=st_cls>{st}</span>
                                                <span class="tag tag-neutral tabular">{format!("{ms}ms")}</span>
                                            </div>
                                            <div class="table-wrap">
                                                <table class="data-table">
                                                    <thead><tr><th>"Node"</th><th>"Type"</th><th>"Status"</th><th>"Output"</th></tr></thead>
                                                    <tbody>
                                                        {logs.into_iter().map(|l| view! {
                                                            <tr>
                                                                <td class="mono">{l.get("node_id").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                                <td class="mono">{l.get("node_type").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                                <td><span class="tag tag-neutral">{l.get("status").and_then(|v| v.as_str()).unwrap_or("").to_string()}</span></td>
                                                                <td class="mono" style="font-size:0.76rem">{l.get("output").and_then(|v| v.as_str()).unwrap_or("").chars().take(120).collect::<String>()}</td>
                                                            </tr>
                                                        }).collect_view()}
                                                    </tbody>
                                                </table>
                                            </div>
                                        </article>
                                    }
                                }).collect_view().into_any()
                            }
                        }}
                    </div>
                </section>
            </div>
        </div>
    }
}
