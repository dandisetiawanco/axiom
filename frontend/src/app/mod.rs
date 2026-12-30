use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen::closure::Closure;
use wasm_bindgen::JsCast;
use wasm_bindgen_futures::spawn_local;

use crate::components::{AxiomLogo, CommandPalette};
use crate::features::{
    ai_studio::{AiPlaygroundScreen, ArenaScreen, PromptsScreen},
    api_studio::ApiStudioScreen,
    database::DatabaseScreen,
    git_studio::GitScreen,
    home::HomeScreen,
    intelligence_ops::{AgentsScreen, AutomationScreen, EvalsScreen, McpScreen, RagScreen},
    projects::ProjectsScreen,
    security_settings::{SecurityScreen, SettingsScreen},
    toolbox::ToolboxScreen,
};
use crate::glass::update_glass_highlight;
use crate::services::api::{api_get, api_post};
use crate::state::{event_target_value, AppState, Lang, Route};

#[component]
pub fn App() -> impl IntoView {
    let app = AppState::new();
    provide_context(app);
    let pin_input = RwSignal::new(String::new());
    let pin_error = RwSignal::new(Option::<String>::None);

    // Bootstrap local loopback session + CSRF token on mount
    spawn_local(async move {
        if let Ok(v) = api_get::<Value>("/api/v1/auth/session").await {
            let auth = v
                .get("authenticated")
                .and_then(|x| x.as_bool())
                .unwrap_or(false);
            let req_pin = v
                .get("requires_pin")
                .and_then(|x| x.as_bool())
                .unwrap_or(false);
            app.authenticated.set(auth);
            app.requires_pin.set(req_pin);
            if let Some(tok) = v.get("csrf_token").and_then(|x| x.as_str()) {
                app.csrf_token.set(tok.to_string());
            }
        }
    });

    // Global IDE keyboard shortcuts: Cmd/Ctrl+K (Palette), Cmd/Ctrl+P (Projects), Cmd/Ctrl+B (Rail), Escape (Dismiss)
    if let Some(win) = web_sys::window() {
        let cb =
            Closure::<dyn FnMut(web_sys::KeyboardEvent)>::new(move |ev: web_sys::KeyboardEvent| {
                let meta = ev.meta_key() || ev.ctrl_key();
                let key = ev.key().to_ascii_lowercase();
                if meta && key == "k" {
                    ev.prevent_default();
                    app.palette_open.update(|o| *o = !*o);
                } else if meta && key == "p" {
                    ev.prevent_default();
                    app.navigate(Route::Projects);
                } else if meta && key == "b" {
                    ev.prevent_default();
                    app.toggle_rail();
                } else if key == "escape" {
                    app.palette_open.set(false);
                    app.mobile_sheet_open.set(false);
                }
            });
        let _ = win.add_event_listener_with_callback("keydown", cb.as_ref().unchecked_ref());
        cb.forget();
    }

    let groups = [
        (
            "Core Engineering",
            vec![
                Route::Home,
                Route::Projects,
                Route::ApiStudio,
                Route::Database,
                Route::Git,
                Route::Toolbox,
            ],
        ),
        (
            "AI Engineering",
            vec![
                Route::AiPlayground,
                Route::Prompts,
                Route::Arena,
                Route::Mcp,
            ],
        ),
        (
            "Autonomous Systems",
            vec![Route::Agents, Route::Rag, Route::Evals, Route::Automation],
        ),
        ("Operations", vec![Route::Security, Route::Settings]),
    ];

    let unlock_pin = move |ev: web_sys::SubmitEvent| {
        ev.prevent_default();
        pin_error.set(None);
        let pin = pin_input.get_untracked();
        spawn_local(async move {
            match api_post::<Value, Value>(
                "/api/v1/auth/unlock",
                "",
                &serde_json::json!({"pin": pin}),
            )
            .await
            {
                Ok(v) => {
                    if let Some(tok) = v.get("csrf_token").and_then(|x| x.as_str()) {
                        app.csrf_token.set(tok.to_string());
                    }
                    app.authenticated.set(true);
                    pin_input.set(String::new());
                }
                Err(e) => pin_error.set(Some(e)),
            }
        });
    };

    view! {
        <div class=move || if app.rail_collapsed.get() { "axiom-shell rail-collapsed" } else { "axiom-shell" }>
            <a class="sr-only" href="#axiom-main-workspace">"Skip to main engineering workspace"</a>

            <aside class="axiom-rail glass-nav" aria-label="AXIOM Workspace Navigation">
                <div class="brand-lockup">
                    <button
                        type="button"
                        class="brand-id"
                        style="background:transparent;border:none;padding:0;text-align:left"
                        on:click=move |_| app.navigate(Route::Home)
                    >
                        <AxiomLogo size=30 />
                        <div class="brand-text">
                            <div class="brand-name">"AXIOM"</div>
                            <div class="brand-sub">"Ngoprek Digital"</div>
                        </div>
                    </button>
                    <button
                        type="button"
                        class="btn btn-icon btn-sm"
                        aria-label="Toggle navigation rail"
                        aria-expanded=move || (!app.rail_collapsed.get()).to_string()
                        on:click=move |_| app.toggle_rail()
                    >
                        {move || if app.rail_collapsed.get() { ">" } else { "<" }}
                    </button>
                </div>

                {groups.into_iter().map(|(gname, routes)| {
                    view! {
                        <div>
                            <div class="nav-group-label">{gname}</div>
                            <ul class="nav-list">
                                {routes.into_iter().map(|r| {
                                    let is_act = move || app.active_route.get() == r;
                                    view! {
                                        <li>
                                            <button
                                                type="button"
                                                aria-current=move || if is_act() { Some("page") } else { None }
                                                aria-label=move || r.label(app.lang.get())
                                                title=move || r.label(app.lang.get())
                                                class=move || if is_act() { "nav-item active glass-selection" } else { "nav-item" }
                                                on:click=move |_| app.navigate(r)
                                            >
                                                <span class="nav-item-icon" aria-hidden="true">{r.short_code()}</span>
                                                <span class="nav-item-label">{move || r.label(app.lang.get())}</span>
                                            </button>
                                        </li>
                                    }
                                }).collect_view()}
                            </ul>
                        </div>
                    }
                }).collect_view()}
            </aside>

            <header class="axiom-toolbar glass-toolbar">
                <div class="tab-strip" role="tablist" aria-label="Open Studio Tabs">
                    {move || {
                        let lang = app.lang.get();
                        app.open_tabs.get().into_iter().map(|r| {
                            let is_act = move || app.active_route.get() == r;
                            view! {
                                <div class=move || if is_act() { "tab-chip active glass-selection" } else { "tab-chip" }>
                                    <button
                                        type="button"
                                        role="tab"
                                        aria-selected=is_act
                                        style="background:transparent;border:none;color:inherit;font:inherit;padding:0"
                                        on:click=move |_| app.navigate(r)
                                    >
                                        {r.label(lang)}
                                    </button>
                                    {if r != Route::Home {
                                        Some(view! {
                                            <button
                                                type="button"
                                                class="tab-close"
                                                aria-label=format!("Close {} tab", r.label(lang))
                                                on:click=move |_| app.close_tab(r)
                                            >"x"</button>
                                        })
                                    } else {
                                        None
                                    }}
                                </div>
                            }
                        }).collect_view()
                    }}
                </div>

                <div class="toolbar-actions">
                    <button type="button" class="cmd-trigger" on:click=move |_| app.palette_open.set(true)>
                        <span>"Search studios"</span>
                        <span class="kbd">"Cmd+K"</span>
                    </button>
                    <button
                        type="button"
                        class="btn btn-sm toolbar-inspector-btn"
                        aria-label="Toggle contextual inspector"
                        aria-pressed=move || app.inspector_open.get().to_string()
                        on:click=move |_| app.inspector_open.update(|o| *o = !*o)
                    >"Inspector"</button>
                    <button
                        type="button"
                        class="btn btn-sm"
                        aria-label="Switch interface language"
                        on:click=move |_| {
                            let next = if app.lang.get_untracked() == Lang::En { Lang::Id } else { Lang::En };
                            app.set_lang(next);
                        }
                    >
                        {move || if app.lang.get() == Lang::En { "EN" } else { "ID" }}
                    </button>
                </div>
            </header>

            <main id="axiom-main-workspace" class="axiom-main">
                <div class="workspace-content">
                    {move || match app.active_route.get() {
                        Route::Home => view! { <HomeScreen /> }.into_any(),
                        Route::Projects => view! { <ProjectsScreen /> }.into_any(),
                        Route::ApiStudio => view! { <ApiStudioScreen /> }.into_any(),
                        Route::Database => view! { <DatabaseScreen /> }.into_any(),
                        Route::Git => view! { <GitScreen /> }.into_any(),
                        Route::Toolbox => view! { <ToolboxScreen /> }.into_any(),
                        Route::AiPlayground => view! { <AiPlaygroundScreen /> }.into_any(),
                        Route::Prompts => view! { <PromptsScreen /> }.into_any(),
                        Route::Arena => view! { <ArenaScreen /> }.into_any(),
                        Route::Mcp => view! { <McpScreen /> }.into_any(),
                        Route::Agents => view! { <AgentsScreen /> }.into_any(),
                        Route::Rag => view! { <RagScreen /> }.into_any(),
                        Route::Evals => view! { <EvalsScreen /> }.into_any(),
                        Route::Automation => view! { <AutomationScreen /> }.into_any(),
                        Route::Security => view! { <SecurityScreen /> }.into_any(),
                        Route::Settings => view! { <SettingsScreen /> }.into_any(),
                    }}
                </div>

                <Show when=move || app.inspector_open.get()>
                    <aside class="inspector-pane glass-inspector" aria-label="Contextual Inspector">
                        <div class="row-between" style="margin-bottom:10px">
                            <strong style="font-size:0.9rem">{move || app.inspector_title.get()}</strong>
                            <button type="button" class="btn btn-sm" aria-label="Close inspector" on:click=move |_| app.inspector_open.set(false)>"Close"</button>
                        </div>
                        <pre class="code-viewer" style="min-height:180px">{move || app.inspector_body.get()}</pre>
                    </aside>
                </Show>
            </main>

            <footer class="axiom-statusbar">
                <div class="status-group">
                    <span class="row" style="gap:6px"><span class="status-dot ok" aria-hidden="true"></span><span>"AXIOM v1.0.0 · Local Loopback"</span></span>
                    <span class="mono">"Go Core + Rust/Leptos WASM + SQLite WAL"</span>
                </div>
                <div class="status-group">
                    <span>"Cmd+K Palette · Cmd+P Projects · Cmd+B Rail"</span>
                </div>
            </footer>

            // Mobile Floating Glass Bottom Navigation Dock (< 768px)
            <nav class="mobile-dock glass-dock glass-reactive" on:pointermove=update_glass_highlight aria-label="Mobile Navigation Dock">
                {[
                    (Route::Home, "Home", "CC"),
                    (Route::Projects, "Projects", "PI"),
                    (Route::ApiStudio, "API", "AP"),
                    (Route::Toolbox, "Tools", "TB"),
                ].into_iter().map(|(r, lbl, code)| {
                    view! {
                        <button
                            type="button"
                            class=move || if app.active_route.get() == r { "dock-btn active" } else { "dock-btn" }
                            on:click=move |_| app.navigate(r)
                        >
                            <span class="mono" style="font-size:0.74rem;font-weight:700">{code}</span>
                            <span>{lbl}</span>
                        </button>
                    }
                }).collect_view()}
                <button
                    type="button"
                    class=move || if app.mobile_sheet_open.get() { "dock-btn active" } else { "dock-btn" }
                    aria-expanded=move || app.mobile_sheet_open.get().to_string()
                    on:click=move |_| app.mobile_sheet_open.update(|o| *o = !*o)
                >
                    <span class="mono" style="font-size:0.74rem;font-weight:700">"++"</span>
                    <span>"Studios"</span>
                </button>
            </nav>

            // Expandable Mobile Glass Sheet for all 16 Studios
            <Show when=move || app.mobile_sheet_open.get()>
                <div class="mobile-sheet-scrim" role="dialog" aria-modal="true" aria-label="All AXIOM Studios" on:click=move |_| app.mobile_sheet_open.set(false)>
                    <div class="mobile-sheet glass-modal overlay-enter" on:click=move |ev| ev.stop_propagation()>
                        <div class="row-between">
                            <strong>"All AXIOM Studios"</strong>
                            <button type="button" class="btn btn-sm" on:click=move |_| app.mobile_sheet_open.set(false)>"Close"</button>
                        </div>
                        <div class="mobile-sheet-grid">
                            {move || {
                                let lang = app.lang.get();
                                Route::all().iter().map(|&r| {
                                    view! {
                                        <button type="button" class="mobile-sheet-btn" on:click=move |_| app.navigate(r)>
                                            <span class="mono" style="color:var(--accent-deep);margin-right:6px">{r.short_code()}</span>
                                            {r.label(lang)}
                                        </button>
                                    }
                                }).collect_view()
                            }}
                        </div>
                    </div>
                </div>
            </Show>

            <CommandPalette />

            // Toast Notification Stack
            <div class="toast-stack" aria-live="polite">
                {move || app.toasts.get().into_iter().map(|t| {
                    let tid = t.id;
                    let dot = match t.kind.as_str() { "ok" => "status-dot ok", "err" => "status-dot err", _ => "status-dot info" };
                    view! {
                        <div class="toast-card glass-toast toast-enter">
                            <span class="row" style="gap:8px"><span class=dot aria-hidden="true"></span><span>{t.message}</span></span>
                            <button type="button" class="btn btn-sm" style="border:none;min-height:24px" aria-label="Dismiss notification" on:click=move |_| app.dismiss_toast(tid)>"x"</button>
                        </div>
                    }
                }).collect_view()}
            </div>

            // Optional Local PIN Lock Screen (when AXIOM_ACCESS_PIN is configured)
            <Show when=move || app.requires_pin.get() && !app.authenticated.get()>
                <div class="backdrop-scrim" role="dialog" aria-modal="true" aria-label="Unlock AXIOM Workspace">
                    <form class="glass-modal stack overlay-enter" style="width:min(380px,100%);padding:24px;border-radius:18px" on:submit=unlock_pin>
                        <div class="row"><AxiomLogo size=32 /><strong>"Unlock AXIOM Workspace"</strong></div>
                        <p style="margin:0;font-size:0.85rem;color:var(--ink-secondary)">"Enter your configured local access PIN to establish a loopback session."</p>
                        <input class="input mono" type="password" required=true placeholder="Access PIN" prop:value=move || pin_input.get() on:input=move |ev| pin_input.set(event_target_value(&ev)) />
                        {move || pin_error.get().map(|e| view! { <div class="state-box error">{e}</div> })}
                        <button type="submit" class="btn btn-primary">"Unlock Session"</button>
                    </form>
                </div>
            </Show>
        </div>
    }
}
