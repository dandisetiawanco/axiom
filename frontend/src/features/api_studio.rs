use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::services::api::{api_get, api_post};
use crate::state::{event_target_value, AppState};

#[component]
pub fn ApiStudioScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let protocol = RwSignal::new("rest".to_string());
    let method = RwSignal::new("GET".to_string());
    let url = RwSignal::new("http://127.0.0.1:8787/api/v1/health".to_string());
    let headers_text = RwSignal::new("Accept: application/json".to_string());
    let body_text = RwSignal::new(String::new());
    let auth_type = RwSignal::new("none".to_string());
    let auth_token = RwSignal::new(String::new());
    let save_name = RwSignal::new(String::new());

    let sending = RwSignal::new(false);
    let response = RwSignal::new(Option::<Value>::None);
    let req_err = RwSignal::new(Option::<String>::None);
    let saved_requests = RwSignal::new(Vec::<Value>::new());
    let history = RwSignal::new(Vec::<Value>::new());
    let monitors = RwSignal::new(Vec::<Value>::new());
    let mon_name = RwSignal::new(String::new());
    let mon_url = RwSignal::new("http://127.0.0.1:8787/api/v1/health".to_string());

    let refresh_all = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/api-studio/requests").await {
                saved_requests.set(
                    v.get("requests")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
            if let Ok(v) = api_get::<Value>("/api/v1/api-studio/history").await {
                history.set(
                    v.get("history")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
            if let Ok(v) = api_get::<Value>("/api/v1/api-studio/monitors").await {
                monitors.set(
                    v.get("monitors")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };
    refresh_all();

    let parse_headers = |txt: &str| -> serde_json::Map<String, Value> {
        let mut m = serde_json::Map::new();
        for line in txt.lines() {
            if let Some((k, v)) = line.split_once(':') {
                let key = k.trim();
                if !key.is_empty() {
                    m.insert(key.to_string(), Value::String(v.trim().to_string()));
                }
            }
        }
        m
    };

    let execute_req = move |_| {
        sending.set(true);
        req_err.set(None);
        let csrf = app.csrf_token.get_untracked();
        let hdrs = parse_headers(&headers_text.get_untracked());
        let payload = serde_json::json!({
            "protocol": protocol.get_untracked(),
            "method": method.get_untracked(),
            "url": url.get_untracked(),
            "headers": hdrs,
            "body": body_text.get_untracked(),
            "body_type": "json",
            "auth": {
                "type": auth_type.get_untracked(),
                "token": auth_token.get_untracked(),
            }
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/api-studio/execute", &csrf, &payload).await {
                Ok(v) => {
                    response.set(Some(v));
                    sending.set(false);
                    refresh_all();
                }
                Err(e) => {
                    req_err.set(Some(e));
                    sending.set(false);
                    refresh_all();
                }
            }
        });
    };

    let save_current = move |_| {
        let name = save_name.get_untracked();
        if name.trim().is_empty() {
            app.notify("err", "Enter a name before saving the request.");
            return;
        }
        let csrf = app.csrf_token.get_untracked();
        let hdrs = parse_headers(&headers_text.get_untracked());
        let payload = serde_json::json!({
            "name": name,
            "protocol": protocol.get_untracked(),
            "method": method.get_untracked(),
            "url": url.get_untracked(),
            "headers": hdrs,
            "body": body_text.get_untracked(),
            "body_type": "json"
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/api-studio/requests", &csrf, &payload).await {
                Ok(_) => {
                    save_name.set(String::new());
                    app.notify("ok", "Saved API request to local SQLite collection.");
                    refresh_all();
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    let create_monitor = move |_| {
        let csrf = app.csrf_token.get_untracked();
        let payload = serde_json::json!({
            "name": mon_name.get_untracked(),
            "method": "GET",
            "url": mon_url.get_untracked(),
            "expected_status": 200,
            "interval_seconds": 300
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/api-studio/monitors", &csrf, &payload).await {
                Ok(_) => {
                    mon_name.set(String::new());
                    app.notify("ok", "Health monitor created.");
                    refresh_all();
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"API Studio"</h1>
                    <p class="screen-subtitle">"SSRF-guarded REST and GraphQL client with Developer Vault secret references ({{vault:NAME}}), response timing, collections, and health monitors."</p>
                </div>
                <span class="tag tag-info">"Private IPs blocked unless allowlisted"</span>
            </header>

            <div class="split-even">
                <section class="panel stack">
                    <div class="row">
                        <select class="select" style="width:110px" aria-label="Protocol" prop:value=move || protocol.get() on:change=move |ev| protocol.set(event_target_value(&ev))>
                            <option value="rest">"REST"</option>
                            <option value="graphql">"GraphQL"</option>
                        </select>
                        <select class="select" style="width:105px" aria-label="HTTP Method" prop:value=move || method.get() on:change=move |ev| method.set(event_target_value(&ev))>
                            <option value="GET">"GET"</option>
                            <option value="POST">"POST"</option>
                            <option value="PUT">"PUT"</option>
                            <option value="PATCH">"PATCH"</option>
                            <option value="DELETE">"DELETE"</option>
                        </select>
                        <input
                            class="input mono"
                            style="flex:1 1 220px"
                            type="url"
                            aria-label="Request URL"
                            placeholder="https://api.example.com/v1/resource"
                            prop:value=move || url.get()
                            on:input=move |ev| url.set(event_target_value(&ev))
                        />
                        <button type="button" class="btn btn-primary" disabled=move || sending.get() on:click=execute_req>
                            {move || if sending.get() { "Sending..." } else { "Send Request" }}
                        </button>
                    </div>

                    <div class="row">
                        <div class="field-group" style="flex:0 0 140px">
                            <label class="field-label" for="api-auth-type">"Authentication"</label>
                            <select id="api-auth-type" class="select" prop:value=move || auth_type.get() on:change=move |ev| auth_type.set(event_target_value(&ev))>
                                <option value="none">"None"</option>
                                <option value="bearer">"Bearer Token"</option>
                            </select>
                        </div>
                        <Show when=move || auth_type.get() == "bearer">
                            <div class="field-group" style="flex:1 1 200px">
                                <label class="field-label" for="api-auth-tok">"Token or {{vault:SECRET_NAME}}"</label>
                                <input id="api-auth-tok" class="input mono" type="password" placeholder="{{vault:API_TOKEN}}" prop:value=move || auth_token.get() on:input=move |ev| auth_token.set(event_target_value(&ev)) />
                            </div>
                        </Show>
                    </div>

                    <div class="field-group">
                        <label class="field-label" for="api-headers">"Headers (Key: Value per line)"</label>
                        <textarea id="api-headers" class="textarea mono" rows="3" prop:value=move || headers_text.get() on:input=move |ev| headers_text.set(event_target_value(&ev))></textarea>
                    </div>

                    <div class="field-group">
                        <label class="field-label" for="api-body">"Request Body (JSON or GraphQL query)"</label>
                        <textarea id="api-body" class="textarea mono" rows="6" placeholder="{\"key\": \"value\"}" prop:value=move || body_text.get() on:input=move |ev| body_text.set(event_target_value(&ev))></textarea>
                    </div>

                    <div class="row">
                        <input class="input" style="flex:1 1 180px" type="text" placeholder="Save request as..." prop:value=move || save_name.get() on:input=move |ev| save_name.set(event_target_value(&ev)) />
                        <button type="button" class="btn" on:click=save_current>"Save to Collection"</button>
                    </div>
                </section>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Response Inspector"</h2>
                    {move || {
                        if let Some(e) = req_err.get() {
                            return view! {
                                <div class="state-box error" role="alert">
                                    <strong>"Request failed or blocked"</strong>
                                    <span>{e}</span>
                                </div>
                            }.into_any();
                        }
                        let Some(res) = response.get() else {
                            return view! {
                                <div class="state-box">
                                    <strong>"No response yet"</strong>
                                    <span style="font-size:0.84rem;color:var(--ink-secondary)">"Click Send Request to execute against an approved local endpoint or public HTTPS API."</span>
                                </div>
                            }.into_any();
                        };
                        let code = res.get("status_code").and_then(|v| v.as_i64()).unwrap_or(0);
                        let dur = res.get("duration_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                        let sz = res.get("size_bytes").and_then(|v| v.as_i64()).unwrap_or(0);
                        let raw_body = res.get("body").and_then(|v| v.as_str()).unwrap_or("").to_string();
                        let pretty = axiom_core::json_yaml::format_json(&raw_body, 2).unwrap_or(raw_body);
                        let cls = if (200..300).contains(&code) { "tag tag-ok" } else if code >= 400 { "tag tag-err" } else { "tag tag-warn" };

                        view! {
                            <div class="stack">
                                <div class="row">
                                    <span class=cls>{format!("HTTP {code}")}</span>
                                    <span class="tag tag-neutral tabular">{format!("{dur} ms")}</span>
                                    <span class="tag tag-neutral tabular">{format!("{sz} bytes")}</span>
                                </div>
                                <pre class="code-viewer" style="min-height:280px">{pretty}</pre>
                            </div>
                        }.into_any()
                    }}
                </section>
            </div>

            <div class="split-even">
                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Saved Requests & Recent History"</h2>
                    <div class="table-wrap" style="max-height:220px;overflow-y:auto">
                        <table class="data-table">
                            <thead><tr><th>"Name / Method"</th><th>"URL"</th><th>"Load"</th></tr></thead>
                            <tbody>
                                {move || {
                                    let reqs = saved_requests.get();
                                    if reqs.is_empty() {
                                        view! { <tr><td colspan="3" style="color:var(--ink-muted)">"No saved requests yet."</td></tr> }.into_any()
                                    } else {
                                        reqs.into_iter().map(|r| {
                                            let nm = r.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let mth = r.get("method").and_then(|v| v.as_str()).unwrap_or("GET").to_string();
                                            let u = r.get("url").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let b = r.get("body").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let mth_c = mth.clone();
                                            let u_c = u.clone();
                                            view! {
                                                <tr>
                                                    <td><strong>{nm}</strong>" "<span class="tag tag-info mono">{mth}</span></td>
                                                    <td class="mono" style="font-size:0.76rem">{u}</td>
                                                    <td><button type="button" class="btn btn-sm" on:click=move |_| {
                                                        method.set(mth_c.clone());
                                                        url.set(u_c.clone());
                                                        body_text.set(b.clone());
                                                    }>"Load"</button></td>
                                                </tr>
                                            }
                                        }).collect_view().into_any()
                                    }
                                }}
                            </tbody>
                        </table>
                    </div>
                    <div class="table-wrap" style="max-height:180px;overflow-y:auto">
                        <table class="data-table">
                            <thead><tr><th>"Method"</th><th>"Endpoint"</th><th>"Status"</th><th>"Time"</th></tr></thead>
                            <tbody>
                                {move || history.get().into_iter().take(12).map(|h| {
                                    let m = h.get("method").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let u = h.get("url").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let st = h.get("status_code").and_then(|v| v.as_i64()).unwrap_or(0);
                                    let ms = h.get("duration_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                                    view! { <tr><td class="mono">{m}</td><td class="mono" style="font-size:0.75rem">{u}</td><td class="tabular">{st}</td><td class="tabular">{format!("{ms}ms")}</td></tr> }
                                }).collect_view()}
                            </tbody>
                        </table>
                    </div>
                </section>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"API Health Monitors"</h2>
                    <div class="row">
                        <input class="input" style="flex:1 1 130px" type="text" placeholder="Monitor name" prop:value=move || mon_name.get() on:input=move |ev| mon_name.set(event_target_value(&ev)) />
                        <input class="input mono" style="flex:2 1 180px" type="url" prop:value=move || mon_url.get() on:input=move |ev| mon_url.set(event_target_value(&ev)) />
                        <button type="button" class="btn" on:click=create_monitor>"Add"</button>
                    </div>
                    <div class="table-wrap">
                        <table class="data-table">
                            <thead><tr><th>"Monitor"</th><th>"Last Check"</th><th>"Action"</th></tr></thead>
                            <tbody>
                                {move || {
                                    let mons = monitors.get();
                                    if mons.is_empty() {
                                        view! { <tr><td colspan="3" style="color:var(--ink-muted)">"No monitors configured yet."</td></tr> }.into_any()
                                    } else {
                                        mons.into_iter().map(|m| {
                                            let id = m.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let nm = m.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let st = m.get("last_status").and_then(|v| v.as_i64()).unwrap_or(0);
                                            let ms = m.get("last_latency_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                                            let err = m.get("last_error").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let status_str = if !err.is_empty() { err } else if st == 0 { "Not checked".into() } else { format!("HTTP {st} ({ms}ms)") };
                                            view! {
                                                <tr>
                                                    <td><strong>{nm}</strong></td>
                                                    <td class="mono" style="font-size:0.78rem">{status_str}</td>
                                                    <td>
                                                        <button type="button" class="btn btn-sm" on:click=move |_| {
                                                            let csrf = app.csrf_token.get_untracked();
                                                            let mid = id.clone();
                                                            spawn_local(async move {
                                                                match api_post::<Value, Value>(&format!("/api/v1/api-studio/monitors/{mid}/run"), &csrf, &serde_json::json!({})).await {
                                                                    Ok(_) => { app.notify("ok", "Monitor check completed."); refresh_all(); }
                                                                    Err(e) => app.notify("err", e),
                                                                }
                                                            });
                                                        }>"Run Check"</button>
                                                    </td>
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
