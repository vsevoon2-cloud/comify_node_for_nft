use std::time::Duration;

use tauri::State;
use tonic::transport::{Channel, Endpoint};
use tonic::Request;

use crate::dto::{
    AnnotationView, AssetDetail, AssetListItem, DesktopConfig, GenerateAssetResult, HealthStatus,
    ListAssetsResult, TagView,
};
use crate::execution::v1::execution_router_client::ExecutionRouterClient;
use crate::execution::v1::{GenerateMode, GenerateRequest};
use crate::metadata::v1::metadata_service_client::MetadataServiceClient;
use crate::metadata::v1::{
    AddAnnotationRequest, AddTagRequest, GetAssetRequest, ListAssetsRequest, TagSource,
};

pub struct AppState {
    pub config: tokio::sync::RwLock<DesktopConfig>,
}

pub fn load_config_sync(handle: &tauri::AppHandle) -> Result<DesktopConfig, Box<dyn std::error::Error>> {
    use tauri::Manager;
    let dir = handle.path().app_config_dir()?;
    std::fs::create_dir_all(&dir)?;
    let p = dir.join("desktop-config.json");
    if p.exists() {
        let s = std::fs::read_to_string(&p)?;
        return Ok(serde_json::from_str(&s).unwrap_or_default());
    }
    Ok(DesktopConfig::default())
}

async fn channel_for(url: &str, timeout: Duration) -> Result<Channel, String> {
    Endpoint::from_shared(url.to_string())
        .map_err(|e| e.to_string())?
        .connect_timeout(Duration::from_secs(5))
        .timeout(timeout)
        .connect()
        .await
        .map_err(|e| e.to_string())
}

fn generate_status_str(v: i32) -> String {
    match v {
        1 => "COMPLETED".to_string(),
        2 => "FAILED".to_string(),
        _ => format!("UNSPECIFIED({v})"),
    }
}

fn asset_status_str(v: i32) -> String {
    match v {
        1 => "PENDING".to_string(),
        2 => "COMPLETED".to_string(),
        3 => "FAILED".to_string(),
        _ => format!("UNSPECIFIED({v})"),
    }
}

fn source_type_str(v: i32) -> String {
    match v {
        1 => "API".to_string(),
        2 => "MOCK".to_string(),
        _ => format!("UNSPECIFIED({v})"),
    }
}

fn tag_source_str(v: i32) -> String {
    match v {
        1 => "AUTO".to_string(),
        2 => "MANUAL".to_string(),
        _ => format!("UNSPECIFIED({v})"),
    }
}

fn map_asset(a: &crate::metadata::v1::Asset) -> AssetListItem {
    AssetListItem {
        id: a.id.clone(),
        prompt: a.prompt.clone(),
        created_at: a.created_at.clone(),
        provider: a.provider.clone(),
        model: a.model.clone(),
        status: asset_status_str(a.status),
        source_type: source_type_str(a.source_type),
        content_uri: a.content_uri.clone(),
    }
}

#[tauri::command]
pub async fn get_runtime_config(state: State<'_, AppState>) -> Result<DesktopConfig, String> {
    Ok(state.config.read().await.clone())
}

#[tauri::command]
pub async fn save_runtime_config(
    app: tauri::AppHandle,
    state: State<'_, AppState>,
    config: DesktopConfig,
) -> Result<(), String> {
    use tauri::Manager;
    let dir = app.path().app_config_dir().map_err(|e| e.to_string())?;
    tokio::fs::create_dir_all(&dir)
        .await
        .map_err(|e| e.to_string())?;
    let p = dir.join("desktop-config.json");
    let s = serde_json::to_string_pretty(&config).map_err(|e| e.to_string())?;
    tokio::fs::write(&p, s)
        .await
        .map_err(|e| e.to_string())?;
    *state.config.write().await = config;
    Ok(())
}

#[tauri::command]
pub async fn generate_asset(
    state: State<'_, AppState>,
    prompt: String,
    preferred_provider: Option<String>,
    negative_prompt: Option<String>,
    mode: Option<String>,
) -> Result<GenerateAssetResult, String> {
    let cfg = state.config.read().await;
    let ch = channel_for(&cfg.execution_router_url, Duration::from_secs(300)).await?;
    let mut client = ExecutionRouterClient::new(ch);
    let mode_i32 = match mode.as_deref() {
        Some("api") | Some("API") => GenerateMode::Api as i32,
        Some("auto") | Some("AUTO") | None => GenerateMode::Auto as i32,
        _ => GenerateMode::Unspecified as i32,
    };
    let req = GenerateRequest {
        prompt,
        mode: mode_i32,
        preferred_provider: preferred_provider.unwrap_or_default(),
        negative_prompt,
    };
    let resp = client
        .generate(Request::new(req))
        .await
        .map_err(|e| e.to_string())?
        .into_inner();
    Ok(GenerateAssetResult {
        task_id: resp.task_id,
        asset_id: resp.asset_id,
        status: generate_status_str(resp.status),
        content_uri: resp.content_uri,
        provider_used: resp.provider_used,
        model_used: resp.model_used,
        error_message: resp.error_message,
    })
}

#[tauri::command]
pub async fn list_assets(
    state: State<'_, AppState>,
    limit: i32,
    page_token: Option<String>,
) -> Result<ListAssetsResult, String> {
    let cfg = state.config.read().await;
    let ch = channel_for(&cfg.metadata_url, Duration::from_secs(30)).await?;
    let mut client = MetadataServiceClient::new(ch);
    let resp = client
        .list_assets(Request::new(ListAssetsRequest {
            limit,
            page_token: page_token.unwrap_or_default(),
        }))
        .await
        .map_err(|e| e.to_string())?
        .into_inner();
    let assets = resp.assets.iter().map(|a| map_asset(a)).collect();
    Ok(ListAssetsResult {
        assets,
        next_page_token: resp.next_page_token,
    })
}

#[tauri::command]
pub async fn get_asset(state: State<'_, AppState>, asset_id: String) -> Result<AssetDetail, String> {
    let cfg = state.config.read().await;
    let ch = channel_for(&cfg.metadata_url, Duration::from_secs(30)).await?;
    let mut client = MetadataServiceClient::new(ch);
    let resp = client
        .get_asset(Request::new(GetAssetRequest { asset_id }))
        .await
        .map_err(|e| e.to_string())?
        .into_inner();
    let a = resp
        .asset
        .ok_or_else(|| "missing asset".to_string())?;
    let tags: Vec<TagView> = resp
        .tags
        .iter()
        .map(|t| TagView {
            id: t.id.clone(),
            asset_id: t.asset_id.clone(),
            value: t.value.clone(),
            confidence: t.confidence,
            source: tag_source_str(t.source),
        })
        .collect();
    let annotations: Vec<AnnotationView> = resp
        .annotations
        .iter()
        .map(|x| AnnotationView {
            id: x.id.clone(),
            asset_id: x.asset_id.clone(),
            annotation_type: x.r#type.clone(),
            text: x.text.clone(),
            created_by: x.created_by.clone(),
            created_at: x.created_at.clone(),
        })
        .collect();
    Ok(AssetDetail {
        asset: map_asset(&a),
        tags,
        annotations,
    })
}

#[tauri::command]
pub async fn add_annotation(
    state: State<'_, AppState>,
    asset_id: String,
    annotation_type: String,
    text: String,
    created_by: String,
) -> Result<AnnotationView, String> {
    let cfg = state.config.read().await;
    let ch = channel_for(&cfg.metadata_url, Duration::from_secs(30)).await?;
    let mut client = MetadataServiceClient::new(ch);
    let resp = client
        .add_annotation(Request::new(AddAnnotationRequest {
            asset_id,
            r#type: annotation_type,
            text,
            created_by,
        }))
        .await
        .map_err(|e| e.to_string())?
        .into_inner();
    let x = resp.annotation.ok_or_else(|| "missing annotation".to_string())?;
    Ok(AnnotationView {
        id: x.id,
        asset_id: x.asset_id,
        annotation_type: x.r#type,
        text: x.text,
        created_by: x.created_by,
        created_at: x.created_at,
    })
}

#[tauri::command]
pub async fn add_tag(
    state: State<'_, AppState>,
    asset_id: String,
    value: String,
    confidence: Option<f64>,
) -> Result<TagView, String> {
    let cfg = state.config.read().await;
    let ch = channel_for(&cfg.metadata_url, Duration::from_secs(30)).await?;
    let mut client = MetadataServiceClient::new(ch);
    let resp = client
        .add_tag(Request::new(AddTagRequest {
            asset_id,
            value,
            confidence: confidence.unwrap_or(1.0),
            source: TagSource::Manual as i32,
        }))
        .await
        .map_err(|e| e.to_string())?
        .into_inner();
    let t = resp.tag.ok_or_else(|| "missing tag".to_string())?;
    Ok(TagView {
        id: t.id,
        asset_id: t.asset_id,
        value: t.value,
        confidence: t.confidence,
        source: tag_source_str(t.source),
    })
}

#[tauri::command]
pub async fn check_backend_health(state: State<'_, AppState>) -> Result<HealthStatus, String> {
    let cfg = state.config.read().await;
    let mut hs = HealthStatus {
        execution_router_ok: false,
        metadata_ok: false,
        execution_router_error: None,
        metadata_error: None,
    };
    match channel_for(&cfg.execution_router_url, Duration::from_secs(3)).await {
        Ok(_) => hs.execution_router_ok = true,
        Err(e) => hs.execution_router_error = Some(e),
    }
    match channel_for(&cfg.metadata_url, Duration::from_secs(3)).await {
        Ok(ch) => {
            let mut c = MetadataServiceClient::new(ch);
            let r = c
                .list_assets(Request::new(ListAssetsRequest {
                    limit: 1,
                    page_token: String::new(),
                }))
                .await;
            match r {
                Ok(_) => hs.metadata_ok = true,
                Err(e) => hs.metadata_error = Some(e.to_string()),
            }
        }
        Err(e) => hs.metadata_error = Some(e),
    }
    Ok(hs)
}
