mod app;
mod components;
mod features;
mod glass;
mod services;
mod state;

fn main() {
    leptos::mount::mount_to_body(app::App);
}
