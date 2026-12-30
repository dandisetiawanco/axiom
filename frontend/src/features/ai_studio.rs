use axiom_core::diff::compute_text_diff;
use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::services::api::{api_delete, api_get, api_post};
use crate::state::{event_target_value, AppState, Route};

#[component]
pub fn AiPlaygroundScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let providers = RwSignal::new(Vec::<Value>::new());
    let sessions = RwSignal::new(Vec::<Value>::new());
    let messages = RwSignal::new(Vec::<Value>::new());
    let active_session = RwSignal::new(String::new());

    let provider_id = RwSignal::new("prov-ollama".to_string());
    let model = RwSignal::new("qwen2.5:1.5b".to_string());
    let system_prompt =
        RwSignal::new("You are a concise, evidence-driven software engineer.".to_string());
    let user_message = RwSignal::new(String::new());
    let temperature = RwSignal::new("0.2".to_string());
    let max_tokens = RwSignal::new("1024".to_string());
    let sending = RwSignal::new(false);
    let err_msg = RwSignal::new(Option::<String>::None);

    let load_initial = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/ai/providers").await {
                providers.set(
                    v.get("providers")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
            if let Ok(v) = api_get::<Value>("/api/v1/ai/sessions").await {
                sessions.set(
                    v.get("sessions")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };
    load_initial();

    let load_session = move |sid: String| {
        active_session.set(sid.clone());
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>(&format!("/api/v1/ai/sessions/{sid}/messages")).await {
                messages.set(
                    v.get("messages")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    let send_chat = move |_| {
        let msg = user_message.get_untracked();
        if msg.trim().is_empty() {
            return;
        }
        sending.set(true);
        err_msg.set(None);
        let csrf = app.csrf_token.get_untracked();
        let temp: f64 = temperature.get_untracked().parse().unwrap_or(0.2);
        let mt: i64 = max_tokens.get_untracked().parse().unwrap_or(1024);
        let payload = serde_json::json!({
            "session_id": active_session.get_untracked(),
            "provider_id": provider_id.get_untracked(),
            "model": model.get_untracked(),
            "system_prompt": system_prompt.get_untracked(),
            "user_message": msg,
            "temperature": temp,
            "max_tokens": mt
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/ai/chat", &csrf, &payload).await {
                Ok(res) => {
                    user_message.set(String::new());
                    if let Some(sid) = res.get("session_id").and_then(|v| v.as_str()) {
                        load_session(sid.to_string());
                    }
                    load_initial();
                    sending.set(false);
                }
                Err(e) => {
                    err_msg.set(Some(e));
                    sending.set(false);
                }
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"AI Playground"</h1>
                    <p class="screen-subtitle">"Multi-provider workspace supporting Local Ollama, OpenAI-compatible APIs, Anthropic, and Google Gemini. Provider keys remain optional and encrypted in Developer Vault."</p>
                </div>
                <button type="button" class="btn" on:click=move |_| app.navigate(Route::Settings)>"Configure Providers"</button>
            </header>

            <div class="split-pane">
                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Model & Parameters"</h2>
                    <div class="field-group">
                        <label class="field-label" for="ai-prov">"Provider"</label>
                        <select id="ai-prov" class="select" prop:value=move || provider_id.get() on:change=move |ev| {
                            let val = event_target_value(&ev);
                            provider_id.set(val.clone());
                            if let Some(p) = providers.get_untracked().into_iter().find(|x| x.get("id").and_then(|v| v.as_str()) == Some(val.as_str())) {
                                if let Some(dm) = p.get("default_model").and_then(|v| v.as_str()) {
                                    model.set(dm.to_string());
                                }
                            }
                        }>
                            {move || providers.get().into_iter().map(|p| {
                                let id = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let nm = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let hint = p.get("status_hint").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                view! { <option value=id>{format!("{nm} ({hint})")}</option> }
                            }).collect_view()}
                        </select>
                    </div>
                    <div class="field-group">
                        <label class="field-label" for="ai-model">"Model ID"</label>
                        <input id="ai-model" class="input mono" prop:value=move || model.get() on:input=move |ev| model.set(event_target_value(&ev)) />
                    </div>
                    <div class="split-even">
                        <div class="field-group">
                            <label class="field-label" for="ai-temp">"Temperature"</label>
                            <input id="ai-temp" class="input mono" prop:value=move || temperature.get() on:input=move |ev| temperature.set(event_target_value(&ev)) />
                        </div>
                        <div class="field-group">
                            <label class="field-label" for="ai-maxt">"Max Tokens"</label>
                            <input id="ai-maxt" class="input mono" prop:value=move || max_tokens.get() on:input=move |ev| max_tokens.set(event_target_value(&ev)) />
                        </div>
                    </div>
                    <div class="field-group">
                        <label class="field-label" for="ai-sys">"System Instructions"</label>
                        <textarea id="ai-sys" class="textarea" rows="4" prop:value=move || system_prompt.get() on:input=move |ev| system_prompt.set(event_target_value(&ev))></textarea>
                    </div>

                    <div class="row-between" style="padding-top:6px;border-top:1px solid var(--border-subtle)">
                        <strong style="font-size:0.84rem">"Saved Sessions"</strong>
                        <button type="button" class="btn btn-sm" on:click=move |_| { active_session.set(String::new()); messages.set(vec![]); }>"New Session"</button>
                    </div>
                    <div class="stack" style="gap:4px;max-height:200px;overflow-y:auto">
                        {move || sessions.get().into_iter().map(|s| {
                            let sid = s.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let title = s.get("title").and_then(|v| v.as_str()).unwrap_or("Session").to_string();
                            view! {
                                <button type="button" class="nav-item" style="min-height:32px;font-size:0.8rem" on:click=move |_| load_session(sid.clone())>{title}</button>
                            }
                        }).collect_view()}
                    </div>
                </section>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Conversation & Real Usage Telemetry"</h2>
                    {move || err_msg.get().map(|e| view! {
                        <div class="state-box error" role="alert"><strong>"Provider Error"</strong><span>{e}</span></div>
                    })}
                    <div class="stack" style="min-height:260px;max-height:420px;overflow-y:auto">
                        {move || {
                            let list = messages.get();
                            if list.is_empty() {
                                view! {
                                    <div class="state-box">
                                        <strong>"Ready for local or remote inference"</strong>
                                        <span style="font-size:0.84rem;color:var(--ink-secondary)">"AXIOM never fabricates token counts or costs. Start Ollama on demand or link an API key in Developer Vault to run prompts here."</span>
                                    </div>
                                }.into_any()
                            } else {
                                list.into_iter().map(|m| {
                                    let role = m.get("role").and_then(|v| v.as_str()).unwrap_or("user").to_string();
                                    let content = m.get("content").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let lat = m.get("latency_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                                    let avail = m.get("usage_available").and_then(|v| v.as_bool()).unwrap_or(false);
                                    let pt = m.get("prompt_tokens").and_then(|v| v.as_i64());
                                    let ct = m.get("completion_tokens").and_then(|v| v.as_i64());
                                    let meta = if role == "assistant" {
                                        if avail {
                                            format!("{lat}ms · tokens in/out: {}/{}", pt.unwrap_or(0), ct.unwrap_or(0))
                                        } else {
                                            format!("{lat}ms · token usage: Unavailable from provider")
                                        }
                                    } else {
                                        "User prompt".to_string()
                                    };
                                    let role_cls = if role == "assistant" { "tag tag-info" } else { "tag tag-neutral" };
                                    view! {
                                        <article class="reading-surface" style="padding:12px">
                                            <div class="row-between" style="margin-bottom:6px">
                                                <span class=role_cls>{role}</span>
                                                <span class="mono" style="font-size:0.74rem;color:var(--ink-muted)">{meta}</span>
                                            </div>
                                            <div style="white-space:pre-wrap;font-size:0.88rem">{content}</div>
                                        </article>
                                    }
                                }).collect_view().into_any()
                            }
                        }}
                    </div>
                    <div class="stack" style="gap:8px">
                        <textarea class="textarea" rows="3" placeholder="Enter your engineering prompt..." prop:value=move || user_message.get() on:input=move |ev| user_message.set(event_target_value(&ev))></textarea>
                        <div class="row-between">
                            <span style="font-size:0.78rem;color:var(--ink-muted)">"Local source code is never transmitted automatically."</span>
                            <button type="button" class="btn btn-primary" disabled=move || sending.get() on:click=send_chat>
                                {move || if sending.get() { "Waiting for provider..." } else { "Send Prompt" }}
                            </button>
                        </div>
                    </div>
                </section>
            </div>
        </div>
    }
}

#[component]
pub fn PromptsScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let prompts = RwSignal::new(Vec::<Value>::new());
    let versions = RwSignal::new(Vec::<Value>::new());
    let active_id = RwSignal::new(String::new());
    let name = RwSignal::new(String::new());
    let category = RwSignal::new("Engineering".to_string());
    let tags = RwSignal::new("review, architecture".to_string());
    let sys_prompt = RwSignal::new(String::new());
    let user_tpl = RwSignal::new("Analyze {{module_name}} for {{goal}}.".to_string());
    let var_val = RwSignal::new("module_name=auth\ngoal=CSRF safety".to_string());
    let note = RwSignal::new("Updated instructions".to_string());
    let filter = RwSignal::new(String::new());

    let load_prompts = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/prompts").await {
                prompts.set(
                    v.get("prompts")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };
    load_prompts();

    let load_versions = move |pid: String| {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>(&format!("/api/v1/prompts/{pid}/versions")).await {
                versions.set(
                    v.get("versions")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };

    let save_prompt = move |_| {
        let csrf = app.csrf_token.get_untracked();
        let tag_vec: Vec<String> = tags
            .get_untracked()
            .split(',')
            .map(|s| s.trim().to_string())
            .filter(|s| !s.is_empty())
            .collect();
        let payload = serde_json::json!({
            "id": active_id.get_untracked(),
            "name": name.get_untracked(),
            "category": category.get_untracked(),
            "tags": tag_vec,
            "system_prompt": sys_prompt.get_untracked(),
            "user_template": user_tpl.get_untracked(),
            "note": note.get_untracked()
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/prompts", &csrf, &payload).await {
                Ok(saved) => {
                    if let Some(id) = saved.get("id").and_then(|v| v.as_str()) {
                        active_id.set(id.to_string());
                        load_versions(id.to_string());
                    }
                    app.notify("ok", "Prompt saved with immutable version snapshot.");
                    load_prompts();
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    let rendered_preview = Memo::new(move |_| {
        let mut out = user_tpl.get();
        for line in var_val.get().lines() {
            if let Some((k, v)) = line.split_once('=') {
                out = out.replace(&format!("{{{{{}}}}}", k.trim()), v.trim());
            }
        }
        out
    });

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Prompt Engineering Studio"</h1>
                    <p class="screen-subtitle">"Versioned prompt library with live {{variable}} rendering, immutable revision history, and local Rust diff comparison."</p>
                </div>
                <button type="button" class="btn" on:click=move |_| {
                    active_id.set(String::new());
                    name.set(String::new());
                    sys_prompt.set(String::new());
                    user_tpl.set(String::new());
                    versions.set(vec![]);
                }>"New Prompt"</button>
            </header>

            <div class="split-pane">
                <section class="panel stack">
                    <input class="input" type="search" placeholder="Search prompts..." prop:value=move || filter.get() on:input=move |ev| filter.set(event_target_value(&ev)) />
                    <div class="stack" style="gap:6px">
                        {move || {
                            let q = filter.get().to_ascii_lowercase();
                            let list: Vec<_> = prompts.get().into_iter().filter(|p| {
                                q.is_empty() || p.to_string().to_ascii_lowercase().contains(&q)
                            }).collect();
                            if list.is_empty() {
                                view! { <div class="state-box"><strong>"No prompts yet"</strong><span style="font-size:0.83rem;color:var(--ink-secondary)">"Create a versioned prompt on the right or load Demo Workspace."</span></div> }.into_any()
                            } else {
                                list.into_iter().map(|p| {
                                    let id = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let id_del = id.clone();
                                    let nm = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                    let ver = p.get("current_version").and_then(|v| v.as_i64()).unwrap_or(1);
                                    let p_c = p.clone();
                                    view! {
                                        <div class="row-between" style="padding:8px;border:1px solid var(--border-subtle);border-radius:10px">
                                            <button type="button" class="btn btn-sm" style="border:none;flex:1;justify-content:flex-start" on:click=move |_| {
                                                let pid = p_c.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                active_id.set(pid.clone());
                                                name.set(p_c.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string());
                                                category.set(p_c.get("category").and_then(|v| v.as_str()).unwrap_or("Engineering").to_string());
                                                sys_prompt.set(p_c.get("system_prompt").and_then(|v| v.as_str()).unwrap_or("").to_string());
                                                user_tpl.set(p_c.get("user_template").and_then(|v| v.as_str()).unwrap_or("").to_string());
                                                load_versions(pid);
                                            }>
                                                <strong>{nm}</strong>" "<span class="tag tag-info">{format!("v{ver}")}</span>
                                            </button>
                                            <button type="button" class="btn btn-danger btn-sm" on:click=move |_| {
                                                let csrf = app.csrf_token.get_untracked();
                                                let did = id_del.clone();
                                                spawn_local(async move {
                                                    if api_delete::<Value>(&format!("/api/v1/prompts/{did}"), &csrf).await.is_ok() {
                                                        load_prompts();
                                                    }
                                                });
                                            }>"Delete"</button>
                                        </div>
                                    }
                                }).collect_view().into_any()
                            }
                        }}
                    </div>
                </section>

                <section class="panel stack">
                    <div class="split-even">
                        <div class="field-group"><label class="field-label" for="pr-name">"Prompt Name"</label><input id="pr-name" class="input" prop:value=move || name.get() on:input=move |ev| name.set(event_target_value(&ev)) /></div>
                        <div class="field-group"><label class="field-label" for="pr-cat">"Category"</label><input id="pr-cat" class="input" prop:value=move || category.get() on:input=move |ev| category.set(event_target_value(&ev)) /></div>
                    </div>
                    <div class="field-group"><label class="field-label" for="pr-sys">"System Prompt"</label><textarea id="pr-sys" class="textarea" rows="3" prop:value=move || sys_prompt.get() on:input=move |ev| sys_prompt.set(event_target_value(&ev))></textarea></div>
                    <div class="field-group"><label class="field-label" for="pr-usr">"User Template (supports {{variable}})"</label><textarea id="pr-usr" class="textarea mono" rows="4" prop:value=move || user_tpl.get() on:input=move |ev| user_tpl.set(event_target_value(&ev))></textarea></div>
                    <div class="split-even">
                        <div class="field-group"><label class="field-label" for="pr-vars">"Test Variables (key=value per line)"</label><textarea id="pr-vars" class="textarea mono" rows="3" prop:value=move || var_val.get() on:input=move |ev| var_val.set(event_target_value(&ev))></textarea></div>
                        <div class="field-group"><label class="field-label">"Live Rendered Prompt Preview"</label><pre class="code-viewer" style="min-height:82px">{move || rendered_preview.get()}</pre></div>
                    </div>
                    <div class="row">
                        <input class="input" style="flex:1 1 200px" placeholder="Revision note..." prop:value=move || note.get() on:input=move |ev| note.set(event_target_value(&ev)) />
                        <button type="button" class="btn btn-primary" on:click=save_prompt>"Save Version"</button>
                    </div>
                    {move || {
                        let vers = versions.get();
                        if vers.len() >= 2 {
                            let latest = vers[0].get("user_template").and_then(|v| v.as_str()).unwrap_or("");
                            let prev = vers[1].get("user_template").and_then(|v| v.as_str()).unwrap_or("");
                            let d = compute_text_diff(prev, latest);
                            Some(view! {
                                <div class="stack">
                                    <span class="field-label">"Revision Diff (Previous -> Latest)"</span>
                                    <div class="code-viewer">
                                        {d.lines.into_iter().map(|l| {
                                            let cls = match l.kind.as_str() { "added" => "diff-line-add", "removed" => "diff-line-del", _ => "diff-line-ctx" };
                                            view! { <span class=cls>{l.text}</span> }
                                        }).collect_view()}
                                    </div>
                                </div>
                            })
                        } else {
                            None
                        }
                    }}
                </section>
            </div>
        </div>
    }
}

#[component]
pub fn ArenaScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let providers = RwSignal::new(Vec::<Value>::new());
    let runs = RwSignal::new(Vec::<Value>::new());
    let prompt_text = RwSignal::new(
        "Compare Go sync.Mutex and RWMutex trade-offs in 4 crisp bullets.".to_string(),
    );
    let target_a_prov = RwSignal::new("prov-ollama".to_string());
    let target_a_model = RwSignal::new("qwen2.5:1.5b".to_string());
    let target_b_prov = RwSignal::new("prov-openai".to_string());
    let target_b_model = RwSignal::new("gpt-4o-mini".to_string());
    let cost_ack = RwSignal::new(false);
    let running = RwSignal::new(false);
    let err_msg = RwSignal::new(Option::<String>::None);

    let load_data = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/ai/providers").await {
                providers.set(
                    v.get("providers")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
            if let Ok(v) = api_get::<Value>("/api/v1/arena/runs").await {
                runs.set(
                    v.get("runs")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };
    load_data();

    let execute_arena = move |_| {
        running.set(true);
        err_msg.set(None);
        let csrf = app.csrf_token.get_untracked();
        let payload = serde_json::json!({
            "prompt_text": prompt_text.get_untracked(),
            "targets": [
                {"provider_id": target_a_prov.get_untracked(), "model": target_a_model.get_untracked()},
                {"provider_id": target_b_prov.get_untracked(), "model": target_b_model.get_untracked()}
            ],
            "cost_acknowledged": cost_ack.get_untracked()
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/arena/runs", &csrf, &payload).await {
                Ok(_) => {
                    app.notify("ok", "Model Arena comparison recorded.");
                    running.set(false);
                    load_data();
                }
                Err(e) => {
                    err_msg.set(Some(e));
                    running.set(false);
                }
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Model Arena"</h1>
                    <p class="screen-subtitle">"Side-by-side AI model comparison with explicit cost awareness before invoking multiple configured providers."</p>
                </div>
            </header>

            <section class="panel stack">
                <div class="split-even">
                    <div class="row">
                        <select class="select" aria-label="Model A Provider" prop:value=move || target_a_prov.get() on:change=move |ev| target_a_prov.set(event_target_value(&ev))>
                            {move || providers.get().into_iter().map(|p| {
                                let id = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let nm = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                view! { <option value=id>{nm}</option> }
                            }).collect_view()}
                        </select>
                        <input class="input mono" aria-label="Model A ID" prop:value=move || target_a_model.get() on:input=move |ev| target_a_model.set(event_target_value(&ev)) />
                    </div>
                    <div class="row">
                        <select class="select" aria-label="Model B Provider" prop:value=move || target_b_prov.get() on:change=move |ev| target_b_prov.set(event_target_value(&ev))>
                            {move || providers.get().into_iter().map(|p| {
                                let id = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let nm = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                view! { <option value=id>{nm}</option> }
                            }).collect_view()}
                        </select>
                        <input class="input mono" aria-label="Model B ID" prop:value=move || target_b_model.get() on:input=move |ev| target_b_model.set(event_target_value(&ev)) />
                    </div>
                </div>
                <textarea class="textarea" rows="3" aria-label="Arena Prompt" prop:value=move || prompt_text.get() on:input=move |ev| prompt_text.set(event_target_value(&ev))></textarea>
                <div class="notice-banner warn">
                    <label style="display:inline-flex;align-items:center;gap:8px">
                        <input type="checkbox" prop:checked=move || cost_ack.get() on:change=move |ev| {
                            use wasm_bindgen::JsCast;
                            if let Some(el) = ev.target().and_then(|t| t.dyn_into::<web_sys::HtmlInputElement>().ok()) {
                                cost_ack.set(el.checked());
                            }
                        } />
                        "I understand that invoking external remote AI providers may incur API token charges."
                    </label>
                    <button type="button" class="btn btn-primary" disabled=move || running.get() on:click=execute_arena>
                        {move || if running.get() { "Comparing..." } else { "Run Side-by-Side Comparison" }}
                    </button>
                </div>
                {move || err_msg.get().map(|e| view! { <div class="state-box error" role="alert">{e}</div> })}
            </section>

            <div class="stack">
                {move || {
                    let list = runs.get();
                    if list.is_empty() {
                        view! { <div class="panel state-box"><strong>"No Arena runs recorded yet."</strong><span>"Select configured models above to compare latency, real usage, and response quality side by side."</span></div> }.into_any()
                    } else {
                        list.into_iter().take(5).map(|r| {
                            let rid = r.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let pr = r.get("prompt_text").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let winner = r.get("winner_model").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let entries = r.get("results").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                            view! {
                                <section class="panel stack">
                                    <div class="row-between">
                                        <strong>{pr}</strong>
                                        {if !winner.is_empty() { Some(view! { <span class="tag tag-ok">{format!("Winner: {winner}")}</span> }) } else { None }}
                                    </div>
                                    <div class="split-even">
                                        {entries.into_iter().map(|e| {
                                            let mdl = e.get("model").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let mdl_btn = mdl.clone();
                                            let rid_btn = rid.clone();
                                            let pname = e.get("provider_name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let ms = e.get("latency_ms").and_then(|v| v.as_i64()).unwrap_or(0);
                                            let content = e.get("content").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            let err = e.get("error").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                            view! {
                                                <div class="reading-surface stack" style="padding:12px">
                                                    <div class="row-between">
                                                        <strong>{format!("{pname} · {mdl}")}</strong>
                                                        <span class="tag tag-neutral tabular">{format!("{ms}ms")}</span>
                                                    </div>
                                                    {if !err.is_empty() {
                                                        view! { <div class="state-box error">{err}</div> }.into_any()
                                                    } else {
                                                        view! { <pre class="code-viewer">{content}</pre> }.into_any()
                                                    }}
                                                    <button type="button" class="btn btn-sm" on:click=move |_| {
                                                        let csrf = app.csrf_token.get_untracked();
                                                        let run_id = rid_btn.clone();
                                                        let win = mdl_btn.clone();
                                                        spawn_local(async move {
                                                            if api_post::<Value, Value>(&format!("/api/v1/arena/runs/{run_id}/rate"), &csrf, &serde_json::json!({"winner_model": win})).await.is_ok() {
                                                                app.notify("ok", "Saved Arena winner rating.");
                                                                load_data();
                                                            }
                                                        });
                                                    }>"Mark as Winner"</button>
                                                </div>
                                            }
                                        }).collect_view()}
                                    </div>
                                </section>
                            }
                        }).collect_view().into_any()
                    }
                }}
            </div>
        </div>
    }
}
