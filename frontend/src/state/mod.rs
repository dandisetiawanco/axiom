use leptos::prelude::*;
use wasm_bindgen::JsCast;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum Route {
    Home,
    Projects,
    ApiStudio,
    Database,
    Git,
    Toolbox,
    AiPlayground,
    Prompts,
    Arena,
    Mcp,
    Agents,
    Rag,
    Evals,
    Automation,
    Security,
    Settings,
}

impl Route {
    pub fn all() -> &'static [Route] {
        &[
            Route::Home,
            Route::Projects,
            Route::ApiStudio,
            Route::Database,
            Route::Git,
            Route::Toolbox,
            Route::AiPlayground,
            Route::Prompts,
            Route::Arena,
            Route::Mcp,
            Route::Agents,
            Route::Rag,
            Route::Evals,
            Route::Automation,
            Route::Security,
            Route::Settings,
        ]
    }

    pub fn slug(self) -> &'static str {
        match self {
            Route::Home => "home",
            Route::Projects => "projects",
            Route::ApiStudio => "api-studio",
            Route::Database => "database",
            Route::Git => "git",
            Route::Toolbox => "toolbox",
            Route::AiPlayground => "ai-playground",
            Route::Prompts => "prompts",
            Route::Arena => "arena",
            Route::Mcp => "mcp",
            Route::Agents => "agents",
            Route::Rag => "rag",
            Route::Evals => "evals",
            Route::Automation => "automation",
            Route::Security => "security",
            Route::Settings => "settings",
        }
    }

    pub fn short_code(self) -> &'static str {
        match self {
            Route::Home => "CC",
            Route::Projects => "PI",
            Route::ApiStudio => "AP",
            Route::Database => "DB",
            Route::Git => "GT",
            Route::Toolbox => "TB",
            Route::AiPlayground => "AI",
            Route::Prompts => "PR",
            Route::Arena => "AR",
            Route::Mcp => "MC",
            Route::Agents => "AG",
            Route::Rag => "RG",
            Route::Evals => "EV",
            Route::Automation => "WF",
            Route::Security => "SC",
            Route::Settings => "ST",
        }
    }

    pub fn label(self, lang: Lang) -> &'static str {
        match (self, lang) {
            (Route::Home, Lang::En) => "Command Center",
            (Route::Home, Lang::Id) => "Pusat Kendali",
            (Route::Projects, Lang::En) => "Project Intelligence",
            (Route::Projects, Lang::Id) => "Inteligensi Proyek",
            (Route::ApiStudio, Lang::En) => "API Studio",
            (Route::ApiStudio, Lang::Id) => "Studio API",
            (Route::Database, Lang::En) => "Database Studio",
            (Route::Database, Lang::Id) => "Studio Basis Data",
            (Route::Git, Lang::En) => "Git Workspace",
            (Route::Git, Lang::Id) => "Ruang Kerja Git",
            (Route::Toolbox, Lang::En) => "Developer Toolbox",
            (Route::Toolbox, Lang::Id) => "Perkakas Pengembang",
            (Route::AiPlayground, Lang::En) => "AI Playground",
            (Route::AiPlayground, Lang::Id) => "Arena Uji AI",
            (Route::Prompts, Lang::En) => "Prompt Studio",
            (Route::Prompts, Lang::Id) => "Studio Prompt",
            (Route::Arena, Lang::En) => "Model Arena",
            (Route::Arena, Lang::Id) => "Komparasi Model",
            (Route::Mcp, Lang::En) => "MCP Command",
            (Route::Mcp, Lang::Id) => "Kendali MCP",
            (Route::Agents, Lang::En) => "Agent Studio",
            (Route::Agents, Lang::Id) => "Studio Agen",
            (Route::Rag, Lang::En) => "RAG Studio",
            (Route::Rag, Lang::Id) => "Studio RAG",
            (Route::Evals, Lang::En) => "Evaluation Lab",
            (Route::Evals, Lang::Id) => "Lab Evaluasi",
            (Route::Automation, Lang::En) => "Automation Engine",
            (Route::Automation, Lang::Id) => "Mesin Otomasi",
            (Route::Security, Lang::En) => "Security & Vault",
            (Route::Security, Lang::Id) => "Keamanan & Brankas",
            (Route::Settings, Lang::En) => "Settings & Backup",
            (Route::Settings, Lang::Id) => "Pengaturan & Cadangan",
        }
    }

    pub fn group(self) -> &'static str {
        match self {
            Route::Home
            | Route::Projects
            | Route::ApiStudio
            | Route::Database
            | Route::Git
            | Route::Toolbox => "Core Engineering",
            Route::AiPlayground | Route::Prompts | Route::Arena | Route::Mcp => "AI Engineering",
            Route::Agents | Route::Rag | Route::Evals | Route::Automation => "Autonomous Systems",
            Route::Security | Route::Settings => "Operations",
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Lang {
    En,
    Id,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ToastItem {
    pub id: u64,
    pub message: String,
    pub kind: String, // "info" | "ok" | "err"
}

#[derive(Clone, Copy)]
pub struct AppState {
    pub active_route: RwSignal<Route>,
    pub open_tabs: RwSignal<Vec<Route>>,
    pub rail_collapsed: RwSignal<bool>,
    pub inspector_open: RwSignal<bool>,
    pub palette_open: RwSignal<bool>,
    pub mobile_sheet_open: RwSignal<bool>,
    pub lang: RwSignal<Lang>,
    pub csrf_token: RwSignal<String>,
    pub requires_pin: RwSignal<bool>,
    pub authenticated: RwSignal<bool>,
    pub toasts: RwSignal<Vec<ToastItem>>,
    pub inspector_title: RwSignal<String>,
    pub inspector_body: RwSignal<String>,
    pub next_toast_id: RwSignal<u64>,
}

impl AppState {
    pub fn new() -> Self {
        let saved_lang = read_storage("axiom_lang")
            .map(|v| if v == "id" { Lang::Id } else { Lang::En })
            .unwrap_or(Lang::En);
        let saved_collapsed = read_storage("axiom_rail_collapsed").as_deref() == Some("1");

        Self {
            active_route: RwSignal::new(Route::Home),
            open_tabs: RwSignal::new(vec![Route::Home, Route::Projects, Route::Toolbox]),
            rail_collapsed: RwSignal::new(saved_collapsed),
            inspector_open: RwSignal::new(false),
            palette_open: RwSignal::new(false),
            mobile_sheet_open: RwSignal::new(false),
            lang: RwSignal::new(saved_lang),
            csrf_token: RwSignal::new(String::new()),
            requires_pin: RwSignal::new(false),
            authenticated: RwSignal::new(true),
            toasts: RwSignal::new(Vec::new()),
            inspector_title: RwSignal::new("Workspace Inspector".into()),
            inspector_body: RwSignal::new("Select a node in the Topology Canvas or any module item to inspect structured metadata here.".into()),
            next_toast_id: RwSignal::new(1),
        }
    }

    pub fn navigate(&self, route: Route) {
        self.active_route.set(route);
        self.open_tabs.update(|tabs| {
            if !tabs.contains(&route) {
                if tabs.len() >= 8 {
                    tabs.remove(1);
                }
                tabs.push(route);
            }
        });
        self.palette_open.set(false);
        self.mobile_sheet_open.set(false);
    }

    pub fn close_tab(&self, route: Route) {
        if route == Route::Home {
            return;
        }
        let mut fallback = Route::Home;
        self.open_tabs.update(|tabs| {
            tabs.retain(|r| *r != route);
            if let Some(&last) = tabs.last() {
                fallback = last;
            }
        });
        if self.active_route.get_untracked() == route {
            self.active_route.set(fallback);
        }
    }

    pub fn toggle_rail(&self) {
        let next = !self.rail_collapsed.get_untracked();
        self.rail_collapsed.set(next);
        write_storage("axiom_rail_collapsed", if next { "1" } else { "0" });
    }

    pub fn set_lang(&self, l: Lang) {
        self.lang.set(l);
        write_storage("axiom_lang", if l == Lang::Id { "id" } else { "en" });
        if let Some(doc) = web_sys::window().and_then(|w| w.document()) {
            if let Some(el) = doc.document_element() {
                let _ = el.set_attribute("lang", if l == Lang::Id { "id" } else { "en" });
            }
        }
    }

    pub fn notify(&self, kind: &str, msg: impl Into<String>) {
        let id = self.next_toast_id.get_untracked();
        self.next_toast_id.set(id + 1);
        let item = ToastItem {
            id,
            message: msg.into(),
            kind: kind.to_string(),
        };
        self.toasts.update(|list| {
            list.push(item);
            if list.len() > 2 {
                list.remove(0);
            }
        });
    }

    pub fn dismiss_toast(&self, id: u64) {
        self.toasts.update(|list| list.retain(|t| t.id != id));
    }

    pub fn inspect(&self, title: impl Into<String>, body: impl Into<String>) {
        self.inspector_title.set(title.into());
        self.inspector_body.set(body.into());
        self.inspector_open.set(true);
    }
}

pub fn read_storage(key: &str) -> Option<String> {
    web_sys::window()
        .and_then(|w| w.local_storage().ok().flatten())
        .and_then(|s| s.get_item(key).ok().flatten())
}

pub fn write_storage(key: &str, val: &str) {
    if let Some(storage) = web_sys::window().and_then(|w| w.local_storage().ok().flatten()) {
        let _ = storage.set_item(key, val);
    }
}

pub fn copy_to_clipboard(text: &str) {
    if let Some(win) = web_sys::window() {
        let clip = win.navigator().clipboard();
        let _ = clip.write_text(text);
    }
}

pub fn event_target_value(ev: &web_sys::Event) -> String {
    let Some(target) = ev.target() else {
        return String::new();
    };
    if let Some(el) = target.dyn_ref::<web_sys::HtmlInputElement>() {
        return el.value();
    }
    if let Some(el) = target.dyn_ref::<web_sys::HtmlTextAreaElement>() {
        return el.value();
    }
    if let Some(el) = target.dyn_ref::<web_sys::HtmlSelectElement>() {
        return el.value();
    }
    String::new()
}
