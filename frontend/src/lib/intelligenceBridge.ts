import type { AdvancedFilterPayload, ProductTrendAnalysis } from "./bridge";

export type OpportunityTypeKey =
  | "high_demand_low_competition"
  | "fast_rising_demand"
  | "supply_gap_out_of_stock"
  | "high_margin_opportunity"
  | "upcoming_seasonal_peak";

export interface RankedProductItem {
  rank: number;
  productId: number;
  productName: string;
  brand: string;
  categoryId: number | null;
  categoryName: string;
  scoringVersionTag: string;
  demandScore: number | null;
  businessOpportunityScore: number | null;
  opportunityTier: string;
  dataConfidence: number;
  avgMonthlySearches: number | null;
  qoqGrowthPct: number | null;
  yoyGrowthPct: number | null;
  trendDirection: string;
  seasonalityStatus: string;
  peakMonth: string;
  competition: string;
  providerName: string;
  geoScope: string;
  buyPrice: number | null;
  sellPrice: number | null;
  profitMarginPct: number | null;
  stockStatus: string;
  sourcesCount: number;
  scoreSummary: string;
  calculatedAt: string;
}

export interface TopProductsQuery {
  search: string;
  brand: string;
  categoryId: number | null;
  trendDirection: string;
  competition: string;
  sortBy: string;
  minConfidence: number;
  limit: number;
  advancedFilter?: AdvancedFilterPayload | null;
}

export interface TopProductsResult {
  totalEligible: number;
  excludedNoScore: number;
  minConfidence: number;
  sortBy: string;
  items: RankedProductItem[];
}

export interface MarketOpportunityItem {
  product: RankedProductItem;
  opportunityType: OpportunityTypeKey;
  opportunityTypeLabel: string;
  opportunityScore: number;
  priorityLevel: "high" | "medium" | "watch";
  matchedSignals: string[];
  actionHint: string;
}

export interface OpportunityQuery {
  search: string;
  opportunityType: string;
  categoryId: number | null;
  brand: string;
  minConfidence: number;
  limit: number;
  advancedFilter?: AdvancedFilterPayload | null;
}

export interface OpportunityResult {
  totalOpportunities: number;
  typeCounts: Record<string, number>;
  items: MarketOpportunityItem[];
}

export interface ComparedProductItem {
  product: RankedProductItem;
  trend: ProductTrendAnalysis;
}

export interface ComparisonHighlight {
  bestDemandProductId: number | null;
  bestOpportunityProductId: number | null;
  fastestGrowingProductId: number | null;
  bestMarginProductId: number | null;
  highestVolumeProductId: number | null;
}

export interface ProductComparisonResult {
  productCount: number;
  trendChartComparable: boolean;
  comparabilityNote: string;
  unifiedMonths: string[];
  highlights: ComparisonHighlight;
  items: ComparedProductItem[];
}

interface IntelligenceAppBinding {
  GetTopProducts: (query: TopProductsQuery) => Promise<TopProductsResult>;
  DetectMarketOpportunities: (query: OpportunityQuery) => Promise<OpportunityResult>;
  CompareProducts: (productIds: number[]) => Promise<ProductComparisonResult>;
}

function getIntelligenceBinding(): IntelligenceAppBinding {
  const win = window as unknown as {
    go?: { app?: { App?: IntelligenceAppBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const getTopProducts = (query: TopProductsQuery) =>
  getIntelligenceBinding().GetTopProducts(query);

export const detectMarketOpportunities = (query: OpportunityQuery) =>
  getIntelligenceBinding().DetectMarketOpportunities(query);

export const compareProducts = (productIds: number[]) =>
  getIntelligenceBinding().CompareProducts(productIds);