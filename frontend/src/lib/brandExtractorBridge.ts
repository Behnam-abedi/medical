export interface BrandScanStats {
  totalActive: number;
  withBrand: number;
  reviewedNoBrand: number;
  unreviewedNoBrand: number;
  totalBrandsTable: number;
}

export interface ManualBrandBatchRequest {
  batchNumber: number;
  batchSize: number;
  includeReviewed?: boolean;
}

export interface ManualBrandBatchResult {
  batchNumber: number;
  batchSize: number;
  totalBatches: number;
  itemsInBatch: number;
  promptText: string;
  estimatedChars: number;
  promptProductIds: number[];
  stats: BrandScanStats;
}

export interface ManualBrandImportRequest {
  rawAiResponse: string;
  reviewedProductIds: number[];
}

export interface APIBrandScanRequest {
  batchSize: number;
  scanAllUnreviewed?: boolean;
  chunkSize: number;
  includeReviewed?: boolean;
  batchNumber: number;
}

export interface APIBrandScanProgress {
  running: boolean;
  cancelRequested: boolean;
  totalTarget: number;
  scannedSoFar: number;
  currentChunk: number;
  totalChunks: number;
  assignedSoFar: number;
  noBrandSoFar: number;
  createdBrandsSoFar: number;
  totalTokens: number;
  totalCostUsd: number;
}

export interface BrandScanResult {
  mode: "api" | "manual";
  scannedCount: number;
  assignedCount: number;
  noBrandCount: number;
  createdBrandsCount: number;
  allReviewed: boolean;
  chunksProcessed: number;
  totalTokens: number;
  totalCostUsd: number;
  durationMs: number;
  warnings: string[];
  message: string;
  stats: BrandScanStats;
}

interface BrandExtractorBinding {
  GetAIBrandExtractorState: () => Promise<BrandScanStats>;
  GetManualBrandBatch: (req: ManualBrandBatchRequest) => Promise<ManualBrandBatchResult>;
  ImportManualBrandResponse: (req: ManualBrandImportRequest) => Promise<BrandScanResult>;
  RunAPIBrandScan: (req: APIBrandScanRequest) => Promise<BrandScanResult>;
  GetAPIBrandScanProgress: () => Promise<APIBrandScanProgress>;
  CancelAPIBrandScan: () => Promise<boolean>;
}

function getBrandExtractorBinding(): BrandExtractorBinding {
  const win = window as unknown as {
    go?: { app?: { App?: BrandExtractorBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const getAIBrandExtractorState = () =>
  getBrandExtractorBinding().GetAIBrandExtractorState();

export const getManualBrandBatch = (req: ManualBrandBatchRequest) =>
  getBrandExtractorBinding().GetManualBrandBatch(req);

export const importManualBrandResponse = (req: ManualBrandImportRequest) =>
  getBrandExtractorBinding().ImportManualBrandResponse(req);

export const runAPIBrandScan = (req: APIBrandScanRequest) =>
  getBrandExtractorBinding().RunAPIBrandScan(req);

export const getAPIBrandScanProgress = () =>
  getBrandExtractorBinding().GetAPIBrandScanProgress();

export const cancelAPIBrandScan = () =>
  getBrandExtractorBinding().CancelAPIBrandScan();
