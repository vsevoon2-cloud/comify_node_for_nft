import { invoke } from "@tauri-apps/api/core";

export type DesktopConfig = {
  executionRouterUrl: string;
  metadataUrl: string;
};

export type GenerateAssetResult = {
  taskId: string;
  assetId: string;
  status: string;
  contentUri: string;
  providerUsed: string;
  modelUsed: string;
  errorMessage: string;
};

export type AssetListItem = {
  id: string;
  prompt: string;
  createdAt: string;
  provider: string;
  model: string;
  status: string;
  sourceType: string;
  contentUri: string;
};

export type TagView = {
  id: string;
  assetId: string;
  value: string;
  confidence: number;
  source: string;
};

export type AnnotationView = {
  id: string;
  assetId: string;
  annotationType: string;
  text: string;
  createdBy: string;
  createdAt: string;
};

export type AssetDetail = {
  asset: AssetListItem;
  tags: TagView[];
  annotations: AnnotationView[];
};

export type ListAssetsResult = {
  assets: AssetListItem[];
  nextPageToken: string;
};

export type HealthStatus = {
  executionRouterOk: boolean;
  metadataOk: boolean;
  executionRouterError: string | null;
  metadataError: string | null;
};

export async function getRuntimeConfig(): Promise<DesktopConfig> {
  return invoke("get_runtime_config");
}

export async function saveRuntimeConfig(c: DesktopConfig): Promise<void> {
  return invoke("save_runtime_config", { config: c });
}

export async function generateAsset(args: {
  prompt: string;
  preferredProvider?: string;
  negativePrompt?: string;
  mode?: string;
}): Promise<GenerateAssetResult> {
  return invoke("generate_asset", {
    prompt: args.prompt,
    preferred_provider: args.preferredProvider ?? null,
    negative_prompt: args.negativePrompt ?? null,
    mode: args.mode ?? null,
  });
}

export async function listAssets(
  limit: number,
  pageToken?: string | null,
): Promise<ListAssetsResult> {
  return invoke("list_assets", {
    limit,
    page_token: pageToken ?? null,
  });
}

export async function getAsset(assetId: string): Promise<AssetDetail> {
  return invoke("get_asset", { asset_id: assetId });
}

export async function addAnnotation(args: {
  assetId: string;
  annotationType: string;
  text: string;
  createdBy: string;
}): Promise<AnnotationView> {
  return invoke("add_annotation", {
    asset_id: args.assetId,
    annotation_type: args.annotationType,
    text: args.text,
    created_by: args.createdBy,
  });
}

export async function addTag(args: {
  assetId: string;
  value: string;
  confidence?: number | null;
}): Promise<TagView> {
  return invoke("add_tag", {
    asset_id: args.assetId,
    value: args.value,
    confidence: args.confidence ?? null,
  });
}

export async function checkBackendHealth(): Promise<HealthStatus> {
  return invoke("check_backend_health");
}
