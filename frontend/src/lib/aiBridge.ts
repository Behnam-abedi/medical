export type AIProviderType = "openai" | "gemini" | "openai_compatible";

export type AIMarketVerdict =
  | "strong_buy"
  | "selective_buy"
  | "monitor"
  | "avoid"
  | "insufficient_data";

export interface AISettings {
  enabled: boolean;
  activeProvider: AIProviderType;
  modelName: string;
  customBaseUrl: string;
  temperature: number;
  maxOutputTokens: number;
  timeoutSec: number;
  monthlyBudgetUsd: number;
  maxRunCostUsd: number;
  inputPricePer1m: number;
  outputPricePer1m: number;
  updatedAt: string;
}

export interface AIModelPreset {
  provider: AIProviderType;
  modelName: string;
  inputPricePer1m: number;
  outputPricePer1m: number;
}

export interface AICostEstimate {
  provider: AIProviderType;
  modelName: string;
  targetProducts: number;
  estimatedPromptTokens: number;
  estimatedOutputTokens: number;
  estimatedTotalTokens: number;
  estimatedCostUsd: number;
  monthlyBudgetUsd: number;
  monthSpentUsd: number;
  remainingBudgetUsd: number;
  maxRunCostUsd: number;
  withinBudget: boolean;
  apiKeyConfigured: boolean;
  blockingReason: string;
}

export interface AIAnalysisRecord {
  id: number;
  productId: number;
  productName: string;
  provider: string;
  modelName: string;
  promptVersion: string;
  dataConfidenceAtRun: number;
  inputSnapshotJson: string;
  status: "completed" | "failed";
  marketVerdict: AIMarketVerdict;
  executiveSummary: string;
  targetBuyers: string[];
  strengths: string[];
  risks: string[];
  recommendedActions: string[];
  missingDataNotes: string[];
  promptTokens: number;
  completionTokens: number;
  totalTokens: number;
  estimatedCostUsd: number;
  durationMs: number;
  errorMessage: string;
  createdAt: string;
}

export interface AIUsageSummary {
  monthStart: string;
  monthlyBudgetUsd: number;
  monthSpentUsd: number;
  remainingBudgetUsd: number;
  budgetUsedPct: number;
  monthCallsCount: number;
  monthFailedCalls: number;
  monthTotalTokens: number;
  allTimeAnalyses: number;
  activeProvider: AIProviderType;
  activeModel: string;
  apiKeyConfigured: boolean;
  enabled: boolean;
}

export interface AIBatchAnalysisRequest {
  productIds: number[];
  skipIfAnalyzed: boolean;
  maxProductsLimit: number;
}

export interface AIBatchAnalysisResult {
  batchId: string;
  requestedCount: number;
  completedCount: number;
  skippedCount: number;
  failedCount: number;
  stoppedByBudget: boolean;
  stopReason: string;
  totalTokens: number;
  totalCostUsd: number;
  durationMs: number;
  results: AIAnalysisRecord[];
}

export interface StartBatchAIAnalysisRequest {
  productIds: number[];
  skipIfAnalyzed: boolean;
  chunkSize: number;
}

export interface AIBatchAnalysisProgress {
  running: boolean;
  status: "idle" | "running" | "paused" | "completed" | "failed";
  batchId: string;
  chunkSize: number;
  totalProducts: number;
  processedProducts: number;
  completedCount: number;
  skippedCount: number;
  failedCount: number;
  currentChunk: number;
  totalChunks: number;
  totalTokens: number;
  totalCostUsd: number;
  stoppedByBudget: boolean;
  stopReason: string;
  currentProductName: string;
  remainingIds: number[];
  startedAt: string;
  updatedAt: string;
  errorMessage: string;
}

interface AIAppBinding {
  GetAISettings: () => Promise<AISettings>;
  SaveAISettings: (cfg: AISettings) => Promise<AISettings>;
  GetAIModelPresets: () => Promise<AIModelPreset[]>;
  GetAIUsageSummary: () => Promise<AIUsageSummary>;
  EstimateAICost: (productIds: number[]) => Promise<AICostEstimate>;
  AnalyzeProductWithAI: (productId: number) => Promise<AIAnalysisRecord>;
  AnalyzeProductsBatchWithAI: (req: AIBatchAnalysisRequest) => Promise<AIBatchAnalysisResult>;
  StartBatchAIAnalysis: (req: StartBatchAIAnalysisRequest) => Promise<AIBatchAnalysisProgress>;
  GetBatchAIAnalysisProgress: () => Promise<AIBatchAnalysisProgress>;
  CancelBatchAIAnalysis: () => Promise<boolean>;
  GetLatestAIAnalysis: (productId: number) => Promise<AIAnalysisRecord | null>;
  ListProductAIAnalyses: (productId: number, limit: number) => Promise<AIAnalysisRecord[]>;
  ListRecentAIAnalyses: (limit: number) => Promise<AIAnalysisRecord[]>;
}

function getAIBinding(): AIAppBinding {
  const win = window as unknown as {
    go?: { app?: { App?: AIAppBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const getAISettings = () => getAIBinding().GetAISettings();
export const saveAISettings = (cfg: AISettings) => getAIBinding().SaveAISettings(cfg);
export const getAIModelPresets = () => getAIBinding().GetAIModelPresets();
export const getAIUsageSummary = () => getAIBinding().GetAIUsageSummary();
export const estimateAICost = (productIds: number[]) => getAIBinding().EstimateAICost(productIds);
export const analyzeProductWithAI = (productId: number) =>
  getAIBinding().AnalyzeProductWithAI(productId);
export const analyzeProductsBatchWithAI = (req: AIBatchAnalysisRequest) =>
  getAIBinding().AnalyzeProductsBatchWithAI(req);
export const startBatchAIAnalysis = (req: StartBatchAIAnalysisRequest) =>
  getAIBinding().StartBatchAIAnalysis(req);
export const getBatchAIAnalysisProgress = () =>
  getAIBinding().GetBatchAIAnalysisProgress();
export const cancelBatchAIAnalysis = () =>
  getAIBinding().CancelBatchAIAnalysis();
export const getLatestAIAnalysis = (productId: number) =>
  getAIBinding().GetLatestAIAnalysis(productId);
export const listProductAIAnalyses = (productId: number, limit = 15) =>
  getAIBinding().ListProductAIAnalyses(productId, limit);
export const listRecentAIAnalyses = (limit = 40) =>
  getAIBinding().ListRecentAIAnalyses(limit);