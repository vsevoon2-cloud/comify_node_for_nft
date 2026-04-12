pub mod commands;
pub mod dto;

use tauri::Manager;

pub mod execution {
    pub mod v1 {
        tonic::include_proto!("execution.v1");
    }
}

pub mod metadata {
    pub mod v1 {
        tonic::include_proto!("metadata.v1");
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .setup(|app| {
            let cfg = commands::load_config_sync(app.handle())
                .map_err(|e| format!("config load: {e}"))?;
            app.manage(commands::AppState {
                config: tokio::sync::RwLock::new(cfg),
            });
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::generate_asset,
            commands::list_assets,
            commands::get_asset,
            commands::add_annotation,
            commands::add_tag,
            commands::get_runtime_config,
            commands::save_runtime_config,
            commands::check_backend_health,
        ])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
