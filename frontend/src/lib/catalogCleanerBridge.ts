export interface ProductBrief {
  id: number;
  name: string;
  brand: string;
  categoryId: number | null;
  categoryName: string;
}

export interface ManualRelevanceBatchRequest {
  batchNumber: number;
  batchSize: number;
  includeReviewed?: boolean;
}

export interface RelevanceReviewStats {
  totalActive: number;
  totalReviewed: number;
  totalUnreviewed: number;
  totalFlaggedIrrelevant: number;
  totalKept: number;
}

export interface ManualRelevanceBatchResult {
  batchNumber: number;
  batchSize: number;
  totalProducts: number;
  totalBatches: number;
  itemsInBatch: number;
  rangeStart: number;
  rangeEnd: number;
  pageTotal: number;
  pageUnreviewedCount: number;
  pageAlreadyReviewed: number;
  allPageReviewed: boolean;
  pageEmptyDeleted: boolean;
  message: string;
  promptText: string;
  estimatedChars: number;
  promptProductIds: number[];
  stats: RelevanceReviewStats;
  items: ProductBrief[];
}

export interface ManualRelevanceImportRequest {
  rawAiResponse: string;
  reviewedProductIds: number[];
}

export interface APIRelevanceScanRequest {
  batchNumber: number;
  batchSize: number;
  scanAllUnreviewed?: boolean;
  chunkSize: number;
  autoDelete: boolean;
  includeReviewed?: boolean;
}

export interface APIRelevanceScanProgress {
  running: boolean;
  cancelRequested: boolean;
  totalTarget: number;
  scannedSoFar: number;
  currentChunk: number;
  totalChunks: number;
  flaggedSoFar: number;
  autoDeletedSoFar: number;
  totalTokens: number;
  totalCostUsd: number;
}

export interface RelevanceCandidateItem {
  productId: number;
  productName: string;
  brand: string;
  categoryName: string;
  reason: string;
  mode?: string;
  reviewedAt?: string | null;
}

export interface RelevanceScanResult {
  mode: "api" | "manual";
  scannedCount: number;
  irrelevantCount: number;
  autoDeletedCount: number;
  markedReviewedCount: number;
  allPageReviewed: boolean;
  unknownIdsCount: number;
  chunksProcessed: number;
  totalTokens: number;
  totalCostUsd: number;
  durationMs: number;
  warnings: string[];
  stats?: RelevanceReviewStats;
  candidates: RelevanceCandidateItem[];
}

export interface DeleteProductsResult {
  requestedCount: number;
  deletedCount: number;
  message: string;
}

export interface KeepProductsResult {
  requestedCount: number;
  keptCount: number;
  message: string;
}

export interface CatalogCleanerState {
  stats: RelevanceReviewStats;
  flaggedCandidates: RelevanceCandidateItem[];
}

interface CatalogCleanerBinding {
  GetManualRelevanceBatch: (
    req: ManualRelevanceBatchRequest
  ) => Promise<ManualRelevanceBatchResult>;
  SelectPromptSavePath: (prefix: string, batchNumber: number) => Promise<string>;
  SaveManualPromptFile: (
    content: string,
    outputPath: string,
    prefix: string,
    batchNumber: number
  ) => Promise<string>;
  PreviewManualRelevanceResponse: (
    rawAIResponse: string
  ) => Promise<RelevanceScanResult>;
  ImportManualRelevanceResponse: (
    req: ManualRelevanceImportRequest
  ) => Promise<RelevanceScanResult>;
  RunAPIRelevanceScan: (
    req: APIRelevanceScanRequest
  ) => Promise<RelevanceScanResult>;
  GetAPIRelevanceScanProgress: () => Promise<APIRelevanceScanProgress>;
  CancelAPIRelevanceScan: () => Promise<boolean>;
  DeleteIrrelevantProducts: (productIds: number[]) => Promise<DeleteProductsResult>;
  KeepIrrelevantProducts: (productIds: number[]) => Promise<KeepProductsResult>;
  GetCatalogCleanerState: () => Promise<CatalogCleanerState>;
  RebuildCleanerBatches: (batchSize: number) => Promise<ManualRelevanceBatchResult>;
}

function getCleanerBinding(): CatalogCleanerBinding {
  const win = window as unknown as {
    go?: { app?: { App?: CatalogCleanerBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const getManualRelevanceBatch = (req: ManualRelevanceBatchRequest) =>
  getCleanerBinding().GetManualRelevanceBatch(req);

export const selectPromptSavePath = (prefix: string, batchNumber: number) =>
  getCleanerBinding().SelectPromptSavePath(prefix, batchNumber);

export const saveManualPromptFile = (
  content: string,
  outputPath: string,
  prefix: string,
  batchNumber: number
) => getCleanerBinding().SaveManualPromptFile(content, outputPath, prefix, batchNumber);

export const previewManualRelevanceResponse = (rawAIResponse: string) =>
  getCleanerBinding().PreviewManualRelevanceResponse(rawAIResponse);

export const importManualRelevanceResponse = (req: ManualRelevanceImportRequest) =>
  getCleanerBinding().ImportManualRelevanceResponse(req);

export const runAPIRelevanceScan = (req: APIRelevanceScanRequest) =>
  getCleanerBinding().RunAPIRelevanceScan(req);

export const getAPIRelevanceScanProgress = () =>
  getCleanerBinding().GetAPIRelevanceScanProgress();

export const cancelAPIRelevanceScan = () =>
  getCleanerBinding().CancelAPIRelevanceScan();

export const deleteIrrelevantProducts = (productIds: number[]) =>
  getCleanerBinding().DeleteIrrelevantProducts(productIds);

export const keepIrrelevantProducts = (productIds: number[]) =>
  getCleanerBinding().KeepIrrelevantProducts(productIds);

export const getCatalogCleanerState = () =>
  getCleanerBinding().GetCatalogCleanerState();

export const rebuildCleanerBatches = (batchSize: number) =>
  getCleanerBinding().RebuildCleanerBatches(batchSize);