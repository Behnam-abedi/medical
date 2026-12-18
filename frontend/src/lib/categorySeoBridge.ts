export interface CategorySEOWeightsConfig {
  searchVolume: number;
  demandTrend: number;
  commercialValue: number;
  clusterDepth: number;
  adCompetition: number;
  organicSerp: number;
  minCoverageForScore: number;
}

export interface CategorySEOFetchOptions {
  fetchFromGoogleAds: boolean;
  geoScope: "Global-All" | "Global-FA";
  cacheTtlHours: number;
}

export type TaxonomyDecisionType =
  | "core_launch"
  | "subcategory_launch"
  | "merge_candidate"
  | "filter_or_tag"
  | "needs_data";

export interface CategorySEORankingItem {
  rank: number;
  categoryId: number;
  categoryName: string;
  parentName: string;
  status: string;
  activeProductsCount: number;
  seoScore: number | null;
  dataLevel: "sufficient" | "partial" | "insufficient";
  coveragePct: number;
  totalKeywords: number;
  keywordsWithData: number;
  totalMonthlyVolume: number | null;
  growthPct: number | null;
  avgAdCompetitionIndex: number | null;
  organicDifficultyScore: number | null;
  clustersCount: number;
  matchedStoreUrlsCount: number;
  taxonomyDecision: TaxonomyDecisionType;
  taxonomyDecisionLabelFa: string;
  decisionReason: string;
  suggestedMergeTargetId: number | null;
  suggestedMergeTargetName: string;
}

export interface AllCategoriesSEOResult {
  analyzedCategories: number;
  scoredCategories: number;
  insufficientCategories: number;
  googleAdsFetchedKeywords: number;
  googleAdsCachedKeywords: number;
  googleAdsAvailable: boolean;
  googleAdsWarning: string;
  coreLaunchCount: number;
  mergeCandidatesCount: number;
  summaryText: string;
  items: CategorySEORankingItem[];
  analyzedAt: string;
}

export interface MergeCategoriesRequest {
  sourceCategoryId: number;
  targetCategoryId: number;
  deleteSource: boolean;
}

export interface MergeCategoriesResult {
  sourceCategoryId: number;
  targetCategoryId: number;
  sourceCategoryName: string;
  targetCategoryName: string;
  movedProductsCount: number;
  movedSubcategoriesCount: number;
  message: string;
}

export interface AITaxonomySuggestionItem {
  categoryId: number;
  categoryName: string;
  action: "keep_main" | "make_subcategory" | "merge_into";
  targetCategory: string;
  targetId: number | null;
  reason: string;
  applied: boolean;
  statusNote: string;
}

export interface AITaxonomyPlanResult {
  promptText: string;
  summary: string;
  savedAt: string;
  suggestions: AITaxonomySuggestionItem[];
}

export interface AITaxonomyApplyAction {
  categoryId: number;
  action: "keep_main" | "make_subcategory" | "merge_into";
  targetId: number | null;
}

export interface AITaxonomyApplyResult {
  mergedCount: number;
  subcategorizedCount: number;
  confirmedMainCount: number;
  movedProductsCount: number;
  skippedCount: number;
  errors: string[] | null;
  message: string;
  updatedPlan: AITaxonomyPlanResult | null;
}

export interface CategoryKeywordItem {
  categoryId: number;
  keywordId: number;
  term: string;
  normalizedTerm: string;
  language: string;
  intentType: string;
  keywordType: string;
  isBrandKeyword: boolean;
  role: string;
  clusterName: string;
  sourceType: string;
  isExcluded: boolean;
  dataStatus: string;
  avgMonthlySearches: number | null;
  competition: string;
  competitionIndex: number | null;
  cpc: number | null;
  providerName: string;
  geoScope: string;
}

export interface SERPResultRecord {
  id: number;
  keywordId: number | null;
  queryTerm: string;
  normalizedTerm: string;
  position: number;
  domain: string;
  url: string;
  title: string;
  snippet: string;
  pageType: string;
  sourceType: string;
  fetchedAt: string;
}

export interface StoreSiteURLRecord {
  id: number;
  url: string;
  normalizedUrl: string;
  pathSlug: string;
  title: string;
  pageType: string;
  importSource: string;
  importedAt: string;
}

export interface StoreSiteURLsResponse {
  total: number;
  items: StoreSiteURLRecord[];
}

export interface CategorySEOFactorBreakdown {
  key: string;
  label: string;
  available: boolean;
  baseWeight: number;
  effectiveWeight: number;
  rawScore: number | null;
  weightedScore: number | null;
  observedText: string;
  note: string;
}

export interface CategorySEOCluster {
  clusterName: string;
  primaryKeyword: string;
  intentType: string;
  recommendedPageType: string;
  recommendedPageLabelFa: string;
  keywordCount: number;
  keywordsWithData: number;
  totalMonthlyVolume: number | null;
  avgCompetitionIndex: number | null;
  avgCpc: number | null;
  organicDifficulty: number | null;
  existingSiteUrl: string;
  existingSiteTitle: string;
  actionRecommendation: "optimize_existing" | "create_new_page";
  keywords: string[];
}

export interface CategorySEOIntentStat {
  intentType: string;
  labelFa: string;
  keywordCount: number;
  totalVolume: number;
}

export interface CategorySEOTrendPoint {
  yearMonth: string;
  totalVolume: number;
  kwCount: number;
}

export interface CategorySEOScatterPoint {
  term: string;
  clusterName: string;
  intentType: string;
  monthlyVolume: number;
  competitionValue: number;
  metricAxisLabel: string;
}

export interface SERPDomainStat {
  domain: string;
  appearances: number;
  avgPosition: number;
}

export interface CategorySERPSummary {
  hasData: boolean;
  coveredKeywords: number;
  totalResults: number;
  dominantPageType: string;
  organicDifficulty: number | null;
  marketplaceSharePct: number;
  topDomains: SERPDomainStat[];
  sampleResults: SERPResultRecord[];
}

export interface CategorySEOAnalysisResult {
  categoryId: number;
  categoryName: string;
  activeProductsCount: number;
  seoScore: number | null;
  dataLevel: "sufficient" | "partial" | "insufficient";
  coveragePct: number;
  totalKeywords: number;
  keywordsWithData: number;
  totalMonthlyVolume: number | null;
  avgAdCompetitionIndex: number | null;
  avgCpc: number | null;
  organicDifficultyScore: number | null;
  growthPct: number | null;
  hasSerpData: boolean;
  matchedStoreUrlsCount: number;
  summaryText: string;
  positiveSignals: string[];
  riskSignals: string[];
  factors: CategorySEOFactorBreakdown[];
  clusters: CategorySEOCluster[];
  intentBreakdown: CategorySEOIntentStat[];
  monthlyTrend: CategorySEOTrendPoint[];
  opportunityScatter: CategorySEOScatterPoint[];
  serpSummary: CategorySERPSummary;
  keywords: CategoryKeywordItem[];
  analyzedAt: string;
}

export interface CategoryContentBrief {
  id: number;
  categoryId: number;
  clusterName: string;
  pageType: string;
  pageTypeLabel: string;
  targetKeyword: string;
  existingUrl: string;
  titleTag: string;
  h1: string;
  outlineH2: string[];
  secondaryKeywords: string[];
  faqQuestions: string[];
  internalLinks: string[];
  briefMarkdown: string;
  generatedBy: string;
  createdAt: string;
}

export interface StoreURLImportResult {
  importedCount: number;
  updatedCount: number;
  totalStored: number;
  message: string;
}

export interface SERPImportResult {
  sourceType: string;
  keywordsCount: number;
  savedResults: number;
  message: string;
}

interface CategorySEOBinding {
  AnalyzeCategorySEO: (categoryId: number) => Promise<CategorySEOAnalysisResult>;
  AnalyzeCategorySEOWithOptions: (
    categoryId: number,
    opts: CategorySEOFetchOptions
  ) => Promise<CategorySEOAnalysisResult>;
  AnalyzeAllCategoriesSEO: (
    opts: CategorySEOFetchOptions
  ) => Promise<AllCategoriesSEOResult>;
  GetCachedAllCategoriesSEO: () => Promise<AllCategoriesSEOResult>;
  GetCategorySEOWeights: () => Promise<CategorySEOWeightsConfig>;
  SaveCategorySEOWeights: (cfg: CategorySEOWeightsConfig) => Promise<void>;
  MergeCategoryInto: (req: MergeCategoriesRequest) => Promise<MergeCategoriesResult>;
  BuildAITaxonomyAdvisorPrompt: () => Promise<string>;
  ParseAITaxonomyAdvisorResponse: (rawText: string) => Promise<AITaxonomyPlanResult>;
  RunAITaxonomyAdvisor: () => Promise<AITaxonomyPlanResult>;
  GetLatestAITaxonomyPlan: () => Promise<AITaxonomyPlanResult | null>;
  ClearAITaxonomyPlan: () => Promise<void>;
  ApplyAITaxonomyActions: (
    actions: AITaxonomyApplyAction[]
  ) => Promise<AITaxonomyApplyResult>;
  GetLatestCategorySEO: (categoryId: number) => Promise<CategorySEOAnalysisResult | null>;
  AddManualCategoryKeyword: (categoryId: number, term: string, role: string) => Promise<void>;
  SetCategoryKeywordExcluded: (
    categoryId: number,
    keywordId: number,
    excluded: boolean
  ) => Promise<void>;
  SelectStoreURLsFile: () => Promise<string>;
  ImportStoreURLsFile: (filePath: string, replaceAll: boolean) => Promise<StoreURLImportResult>;
  ListStoreSiteURLs: (limit: number) => Promise<StoreSiteURLsResponse>;
  ClearStoreSiteURLs: () => Promise<number>;
  SelectSERPFile: () => Promise<string>;
  ImportSERPFile: (filePath: string) => Promise<SERPImportResult>;
  FetchCategorySERPFromAPI: (categoryId: number, maxKeywords: number) => Promise<SERPImportResult>;
  GenerateCategoryContentBrief: (
    categoryId: number,
    clusterName: string,
    useAI: boolean
  ) => Promise<CategoryContentBrief>;
  ListCategoryContentBriefs: (categoryId: number, limit: number) => Promise<CategoryContentBrief[]>;
}

function getSEOBinding(): CategorySEOBinding {
  const win = window as unknown as {
    go?: { app?: { App?: CategorySEOBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const analyzeCategorySEO = (categoryId: number) =>
  getSEOBinding().AnalyzeCategorySEO(categoryId);
export const analyzeCategorySEOWithOptions = (
  categoryId: number,
  opts: CategorySEOFetchOptions
) => getSEOBinding().AnalyzeCategorySEOWithOptions(categoryId, opts);
export const analyzeAllCategoriesSEO = (opts: CategorySEOFetchOptions) =>
  getSEOBinding().AnalyzeAllCategoriesSEO(opts);
export const getCachedAllCategoriesSEO = () =>
  getSEOBinding().GetCachedAllCategoriesSEO();
export const getCategorySEOWeights = () => getSEOBinding().GetCategorySEOWeights();
export const saveCategorySEOWeights = (cfg: CategorySEOWeightsConfig) =>
  getSEOBinding().SaveCategorySEOWeights(cfg);
export const mergeCategoryInto = (req: MergeCategoriesRequest) =>
  getSEOBinding().MergeCategoryInto(req);
export const buildAITaxonomyAdvisorPrompt = () =>
  getSEOBinding().BuildAITaxonomyAdvisorPrompt();
export const parseAITaxonomyAdvisorResponse = (rawText: string) =>
  getSEOBinding().ParseAITaxonomyAdvisorResponse(rawText);
export const runAITaxonomyAdvisor = () => getSEOBinding().RunAITaxonomyAdvisor();
export const getLatestAITaxonomyPlan = () => getSEOBinding().GetLatestAITaxonomyPlan();
export const clearAITaxonomyPlan = () => getSEOBinding().ClearAITaxonomyPlan();
export const applyAITaxonomyActions = (actions: AITaxonomyApplyAction[]) =>
  getSEOBinding().ApplyAITaxonomyActions(actions);
export const getLatestCategorySEO = (categoryId: number) =>
  getSEOBinding().GetLatestCategorySEO(categoryId);
export const addManualCategoryKeyword = (categoryId: number, term: string, role = "secondary") =>
  getSEOBinding().AddManualCategoryKeyword(categoryId, term, role);
export const setCategoryKeywordExcluded = (
  categoryId: number,
  keywordId: number,
  excluded: boolean
) => getSEOBinding().SetCategoryKeywordExcluded(categoryId, keywordId, excluded);
export const selectStoreURLsFile = () => getSEOBinding().SelectStoreURLsFile();
export const importStoreURLsFile = (filePath: string, replaceAll: boolean) =>
  getSEOBinding().ImportStoreURLsFile(filePath, replaceAll);
export const listStoreSiteURLs = (limit = 200) => getSEOBinding().ListStoreSiteURLs(limit);
export const clearStoreSiteURLs = () => getSEOBinding().ClearStoreSiteURLs();
export const selectSERPFile = () => getSEOBinding().SelectSERPFile();
export const importSERPFile = (filePath: string) => getSEOBinding().ImportSERPFile(filePath);
export const fetchCategorySERPFromAPI = (categoryId: number, maxKeywords = 5) =>
  getSEOBinding().FetchCategorySERPFromAPI(categoryId, maxKeywords);
export const generateCategoryContentBrief = (
  categoryId: number,
  clusterName: string,
  useAI = false
) => getSEOBinding().GenerateCategoryContentBrief(categoryId, clusterName, useAI);
export const listCategoryContentBriefs = (categoryId: number, limit = 20) =>
  getSEOBinding().ListCategoryContentBriefs(categoryId, limit);
