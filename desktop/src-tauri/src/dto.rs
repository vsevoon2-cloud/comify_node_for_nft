use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct DesktopConfig {
    pub execution_router_url: String,
    pub metadata_url: String,
}

impl Default for DesktopConfig {
    fn default() -> Self {
        Self {
            execution_router_url: "http://127.0.0.1:50051".to_string(),
            metadata_url: "http://127.0.0.1:50052".to_string(),
        }
    }
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct GenerateAssetResult {
    pub task_id: String,
    pub asset_id: String,
    pub status: String,
    pub content_uri: String,
    pub provider_used: String,
    pub model_used: String,
    pub error_message: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AssetListItem {
    pub id: String,
    pub prompt: String,
    pub created_at: String,
    pub provider: String,
    pub model: String,
    pub status: String,
    pub source_type: String,
    pub content_uri: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct TagView {
    pub id: String,
    pub asset_id: String,
    pub value: String,
    pub confidence: f64,
    pub source: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AnnotationView {
    pub id: String,
    pub asset_id: String,
    pub annotation_type: String,
    pub text: String,
    pub created_by: String,
    pub created_at: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AssetDetail {
    pub asset: AssetListItem,
    pub tags: Vec<TagView>,
    pub annotations: Vec<AnnotationView>,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ListAssetsResult {
    pub assets: Vec<AssetListItem>,
    pub next_page_token: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct HealthStatus {
    pub execution_router_ok: bool,
    pub metadata_ok: bool,
    pub execution_router_error: Option<String>,
    pub metadata_error: Option<String>,
}
