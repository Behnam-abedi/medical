import type { AIAnalysisRecord } from "./aiBridge";
import type { MarketOpportunityItem, RankedProductItem } from "./intelligenceBridge";

export interface MonthlyReportKPIs {
  totalActiveProducts: number;
  scoredProductsCount: number;
  unscoredProductsCount: number;
  risingCount: number;
  fallingCount: number;
  stableCount: number;
  seasonalCount: number;
  highPriorityCount: number;
  avgDemandScore: number | null;
  avgBusinessOpportunityScore: number | null;
  totalOpportunities: number;
  openErrorsCount: number;
  monthAiAnalysesCount: number;
  monthAiCostUsd: number;
}

export interface MonthlyComparisonDelta {
  previousReportId: number | null;
  previousReportMonth: string;
  comparable: boolean;
  note: string;
  scoredDelta: number | null;
  risingDelta: number | null;
  opportunitiesDelta: number | null;
  avgDemandDelta: number | null;
  avgBusinessDelta: number | null;
}

export interface CategoryReportStat {
  categoryName: string;
  productCount: number;
  scoredCount: number;
  avgDemandScore: number | null;
  avgBusinessScore: number | null;
}

export interface MonthlyReportSummary {
  id: number;
  reportMonth: string;
  title: string;
  scoringVersionTag: string;
  minConfidence: number;
  notes: string;
  kpis: MonthlyReportKPIs;
  generatedAt: string;
}

export interface MonthlyReportRecord {
  id: number;
  reportMonth: string;
  title: string;
  scoringVersionTag: string;
  minConfidence: number;
  notes: string;
  kpis: MonthlyReportKPIs;
  comparison: MonthlyComparisonDelta;
  topProducts: RankedProductItem[];
  opportunities: MarketOpportunityItem[];
  topCategories: CategoryReportStat[];
  aiHighlights: AIAnalysisRecord[];
  generatedAt: string;
}

export interface GenerateMonthlyReportRequest {
  reportMonth: string;
  title: string;
  minConfidence: number;
  topLimit: number;
  notes: string;
}

export interface ExportReportRequest {
  reportId: number;
  format: "xlsx" | "html";
  outputPath: string;
  calendarMode?: "jalali" | "gregorian";
}

export interface ExportReportResult {
  reportId: number;
  format: string;
  filePath: string;
  sheets: string[];
  sizeBytes: number;
  durationMs: number;
}

interface ReportAppBinding {
  GenerateMonthlyReport: (req: GenerateMonthlyReportRequest) => Promise<MonthlyReportRecord>;
  ListMonthlyReports: (limit: number) => Promise<MonthlyReportSummary[]>;
  GetMonthlyReport: (reportId: number) => Promise<MonthlyReportRecord | null>;
  DeleteMonthlyReport: (reportId: number) => Promise<void>;
  SelectReportExportPath: (format: "xlsx" | "html", reportMonth: string) => Promise<string>;
  ExportMonthlyReport: (req: ExportReportRequest) => Promise<ExportReportResult>;
}

function getReportBinding(): ReportAppBinding {
  const win = window as unknown as {
    go?: { app?: { App?: ReportAppBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const generateMonthlyReport = (req: GenerateMonthlyReportRequest) =>
  getReportBinding().GenerateMonthlyReport(req);

export const listMonthlyReports = (limit = 36) =>
  getReportBinding().ListMonthlyReports(limit);

export const getMonthlyReport = (reportId: number) =>
  getReportBinding().GetMonthlyReport(reportId);

export const deleteMonthlyReport = (reportId: number) =>
  getReportBinding().DeleteMonthlyReport(reportId);

export const selectReportExportPath = (format: "xlsx" | "html", reportMonth: string) =>
  getReportBinding().SelectReportExportPath(format, reportMonth);

export const exportMonthlyReport = (req: ExportReportRequest) =>
  getReportBinding().ExportMonthlyReport(req);