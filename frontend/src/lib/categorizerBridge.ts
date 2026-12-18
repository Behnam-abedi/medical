import type { ProductBrief } from "./catalogCleanerBridge";

export interface CatBrandReviewStats {
  totalActive: number;
  unreviewedCount: number;
  reviewedCount: number;
  needsManualReviewCount: number;
  pendingProposalsCount: number;
}

export interface ManualCategorizationBatchRequest {
  batchNumber: number;
  batchSize: number;
  uncategorizedOnly: boolean;
  includeReviewed?: boolean;
}

export interface ManualCategorizationBatchResult {
  batchNumber: number;
  batchSize: number;
  uncategorizedOnly: boolean;
  includeReviewed: boolean;
  totalProducts: number;
  totalBatches: number;
  itemsInBatch: number;
  rangeStart: number;
  rangeEnd: number;
  existingCategories: string[];
  existingBrands: string[];
  reviewStats: CatBrandReviewStats;
  promptText: string;
  estimatedChars: number;
  items: ProductBrief[];
}

export interface APICategorizationRequest {
  batchNumber: number;
  batchSize: number;
  scanAllUnreviewed?: boolean;
  chunkSize: number;
  uncategorizedOnly: boolean;
  includeReviewed?: boolean;
  autoApply: boolean;
  autoApproveNewHighConfidence?: boolean;
}

export interface APICategorizationProgress {
  running: boolean;
  status: "idle" | "running" | "paused" | "completed" | "failed";
  cancelRequested: boolean;
  totalTarget: number;
  scannedSoFar: number;
  currentChunk: number;
  totalChunks: number;
  activeCategoriesCount: number;
  createdCategoriesSoFar: number;
  autoAppliedSoFar: number;
  queuedReviewSoFar: number;
  failedChunksSoFar: number;
  lastMessage: string;
  totalTokens: number;
  totalCostUsd: number;
}

export interface CategorizationPreviewItem {
  productId: number;
  productName: string;
  brand: string;
  currentCategory: string;
  targetCategory: string;
  secondaryCategories: string[];
  targetBrand: string;
  isNewCategory: boolean;
  isNewBrand: boolean;
  categoryConfidence: number | null;
  brandConfidence: number | null;
  reason: string;
  autoApplyEligible: boolean;
  needsManualReview: boolean;
  changed: boolean;
}

export interface CategoryGroupSummary {
  categoryName: string;
  isNewCategory: boolean;
  productCount: number;
}

export interface CategorizationPreviewResult {
  mode: "manual" | "api";
  scannedCount: number;
  matchedCount: number;
  unknownIdsCount: number;
  newCategoriesToCreate: string[];
  newBrandsToCreate: string[];
  existingCategoriesUsed: string[];
  categorySummaries: CategoryGroupSummary[];
  items: CategorizationPreviewItem[];
  autoApplyReadyCount: number;
  manualReviewCount: number;
  queuedProposalsCount: number;
  chunksProcessed: number;
  totalTokens: number;
  totalCostUsd: number;
  autoAppliedCount: number;
  createdCategoriesCount: number;
  warnings: string[];
  durationMs: number;
}

export interface CategorizationApplyItem {
  productId: number;
  categoryName: string;
  secondaryCategories?: string[];
  brandName?: string;
  categoryConfidence?: number | null;
  brandConfidence?: number | null;
  reason?: string;
  source?: "ai_auto" | "ai_manual" | "user";
}

export interface CategorizationApplyResult {
  requestedCount: number;
  updatedProductsCount: number;
  updatedBrandsCount: number;
  createdCategoriesCount: number;
  createdCategoryNames: string[];
  createdBrandsCount: number;
  createdBrandNames: string[];
  queuedForReviewCount: number;
  message: string;
}

export interface AICatBrandProposal {
  id: number;
  productId: number;
  productName: string;
  currentCategory: string;
  currentBrand: string;
  primaryCategory: string;
  secondaryCategories: string[];
  brandName: string;
  categoryConfidence: number | null;
  brandConfidence: number | null;
  reason: string;
  mode: string;
  status: string;
  createdAt: string;
}

export interface CategorizationChangeSnapshotCat {
  categoryId: number;
  categoryName: string;
  isPrimary: boolean;
}

export interface CategorizationChangeRecord {
  id: number;
  productId: number;
  productName: string;
  source: string;
  beforeCategories: CategorizationChangeSnapshotCat[];
  afterCategories: CategorizationChangeSnapshotCat[];
  beforeBrandId: number | null;
  beforeBrandName: string;
  afterBrandId: number | null;
  afterBrandName: string;
  confidence: number | null;
  note: string;
  appliedAt: string;
  revertedAt: string | null;
  isReverted: boolean;
}

interface CatalogCategorizerBinding {
  GetManualCategorizationBatch: (
    req: ManualCategorizationBatchRequest
  ) => Promise<ManualCategorizationBatchResult>;
  PreviewManualCategorizationResponse: (
    rawAIResponse: string
  ) => Promise<CategorizationPreviewResult>;
  RunAPICategorization: (
    req: APICategorizationRequest
  ) => Promise<CategorizationPreviewResult>;
  StartAPICategorization: (
    req: APICategorizationRequest
  ) => Promise<APICategorizationProgress>;
  GetAPICategorizationProgress: () => Promise<APICategorizationProgress>;
  CancelAPICategorization: () => Promise<boolean>;
  ApplyCategorization: (
    items: CategorizationApplyItem[]
  ) => Promise<CategorizationApplyResult>;
  GetCategorizerReviewStats: () => Promise<CatBrandReviewStats>;
  QueueCategorizerManualReview: (
    mode: string,
    items: CategorizationPreviewItem[]
  ) => Promise<number>;
  ListCategorizerProposals: (limit: number) => Promise<AICatBrandProposal[]>;
  ApproveCategorizerProposals: (
    proposalIds: number[]
  ) => Promise<CategorizationApplyResult>;
  RejectCategorizerProposals: (proposalIds: number[]) => Promise<number>;
  ListCategorizationHistory: (
    limit: number
  ) => Promise<CategorizationChangeRecord[]>;
  UndoCategorizationChange: (historyId: number) => Promise<void>;
}

function getCategorizerBinding(): CatalogCategorizerBinding {
  const win = window as unknown as {
    go?: { app?: { App?: CatalogCategorizerBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const getManualCategorizationBatch = (req: ManualCategorizationBatchRequest) =>
  getCategorizerBinding().GetManualCategorizationBatch(req);

export const previewManualCategorizationResponse = (rawAIResponse: string) =>
  getCategorizerBinding().PreviewManualCategorizationResponse(rawAIResponse);

export const runAPICategorization = (req: APICategorizationRequest) =>
  getCategorizerBinding().RunAPICategorization(req);

export const startAPICategorization = (req: APICategorizationRequest) =>
  getCategorizerBinding().StartAPICategorization(req);

export const getAPICategorizationProgress = () =>
  getCategorizerBinding().GetAPICategorizationProgress();

export const cancelAPICategorization = () =>
  getCategorizerBinding().CancelAPICategorization();

export const applyCategorization = (items: CategorizationApplyItem[]) =>
  getCategorizerBinding().ApplyCategorization(items);

export const getCategorizerReviewStats = () =>
  getCategorizerBinding().GetCategorizerReviewStats();

export const queueCategorizerManualReview = (
  mode: string,
  items: CategorizationPreviewItem[]
) => getCategorizerBinding().QueueCategorizerManualReview(mode, items);

export const listCategorizerProposals = (limit = 200) =>
  getCategorizerBinding().ListCategorizerProposals(limit);

export const approveCategorizerProposals = (proposalIds: number[]) =>
  getCategorizerBinding().ApproveCategorizerProposals(proposalIds);

export const rejectCategorizerProposals = (proposalIds: number[]) =>
  getCategorizerBinding().RejectCategorizerProposals(proposalIds);

export const listCategorizationHistory = (limit = 100) =>
  getCategorizerBinding().ListCategorizationHistory(limit);

export const undoCategorizationChange = (historyId: number) =>
  getCategorizerBinding().UndoCategorizationChange(historyId);
