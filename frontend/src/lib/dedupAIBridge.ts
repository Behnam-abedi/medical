export type DedupAIAction = "merge" | "reject" | "uncertain";

export interface AIDedupReviewRequest {
  maxCandidates: number;
  chunkSize: number;
  minConfidence: number;
  autoExecute: boolean;
  executeRejects: boolean;
}

export interface AIDedupDecisionItem {
  candidateId: number;
  similarityScore: number;
  productAId: number;
  productAName: string;
  productABrand: string;
  productBId: number;
  productBName: string;
  productBBrand: string;
  action: DedupAIAction;
  keep: "A" | "B";
  primaryProductId: number;
  mergedProductId: number;
  confidence: number;
  reason: string;
  executionStatus:
    | "preview"
    | "merged"
    | "rejected"
    | "skipped_low_confidence"
    | "failed";
  executionError: string;
  mergeHistoryId: number | null;
}

export interface AIDedupReviewResult {
  reviewedCount: number;
  suggestedMergeCount: number;
  suggestedRejectCount: number;
  uncertainCount: number;
  executedMergeCount: number;
  executedRejectCount: number;
  skippedCount: number;
  failedCount: number;
  chunksProcessed: number;
  totalTokens: number;
  totalCostUsd: number;
  durationMs: number;
  warnings: string[];
  items: AIDedupDecisionItem[];
}

export interface AIDedupApplyItem {
  candidateId: number;
  action: "merge" | "reject";
  primaryProductId: number;
  mergedProductId: number;
  reason: string;
}

export interface AIDedupApplyResult {
  requestedCount: number;
  mergedCount: number;
  rejectedCount: number;
  failedCount: number;
  warnings: string[];
  message: string;
}

interface DedupAIBinding {
  RunAIDedupReview: (req: AIDedupReviewRequest) => Promise<AIDedupReviewResult>;
  ApplyAIDedupDecisions: (items: AIDedupApplyItem[]) => Promise<AIDedupApplyResult>;
}

function getDedupAIBinding(): DedupAIBinding {
  const win = window as unknown as {
    go?: { app?: { App?: DedupAIBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const runAIDedupReview = (req: AIDedupReviewRequest) =>
  getDedupAIBinding().RunAIDedupReview(req);

export const applyAIDedupDecisions = (items: AIDedupApplyItem[]) =>
  getDedupAIBinding().ApplyAIDedupDecisions(items);