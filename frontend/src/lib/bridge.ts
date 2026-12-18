export interface SystemInfo {
  appName: string;
  version: string;
  phase: string;
  substep: string;
  os: string;
  arch: string;
  goVersion: string;
  dataDir: string;
  logsDir: string;
  backupsDir: string;
  startedAt: string;
}

export interface PingResponse {
  status: string;
  message: string;
  timestamp: string;
}

export interface DatabaseStatus {
  connected: boolean;
  driver: string;
  filePath: string;
  journalMode: string;
  foreignKeysEnabled: boolean;
  schemaVersion: number;
  activeScoringVersion: string;
  totalProducts: number;
  totalCategories: number;
  totalJobs: number;
  openErrors: number;
}

export interface NameCountStat {
  name: string;
  count: number;
}

export interface DashboardOverview {
  totalProducts: number;
  processedProducts: number;
  unprocessedProducts: number;
  errorProducts: number;
  incompleteDataProducts: number;
  hasAnalyticsData: boolean;
  risingProducts: number;
  fallingProducts: number;
  stableProducts: number;
  seasonalProducts: number;
  totalCategories: number;
  uncategorizedProducts: number;
  totalKeywords: number;
  pendingMergeCandidates: number;
  recoverableJobsCount: number;
  openErrorsCount: number;
  lastUpdatedAt: string;
  topCategories: NameCountStat[];
  topBrands: NameCountStat[];
  recentJobs: JobRecord[];
  recentErrors: ErrorRecordItem[];
  recentLogs: SystemLogItem[];
}

export interface ScoringThresholds {
  min_confidence_for_score: number;
  min_base_volume_for_full_growth: number;
  volume_damping_log_base: number;
}

export interface ScoringVersionConfig {
  id: number;
  versionTag: string;
  formulaSemver: string;
  weights: Record<string, number>;
  businessWeights: Record<string, number>;
  thresholds: ScoringThresholds;
  description: string;
  isActive: boolean;
  createdAt: string;
}

export interface CreateScoringVersionRequest {
  versionTag: string;
  formulaSemver: string;
  weights: Record<string, number>;
  businessWeights: Record<string, number>;
  thresholds: ScoringThresholds;
  description: string;
  activate: boolean;
}

export interface ScoreFactorBreakdown {
  key: string;
  labelFa: string;
  baseWeight: number;
  effectiveWeight: number;
  available: boolean;
  rawScore: number | null;
  weightedPoints: number | null;
  observedValueStr: string;
  note: string;
}

export interface BusinessOpportunityBreakdown {
  score: number | null;
  status: "scored" | "insufficient_data";
  tier:
    | "high_priority"
    | "promising"
    | "moderate"
    | "low_priority"
    | "insufficient_data";
  profitMarginPct: number | null;
  availableWeightPct: number;
  excludedFactors: string[];
  factors: ScoreFactorBreakdown[];
  positiveReasons: string[];
  negativeReasons: string[];
  summaryText: string;
}

export interface ProductScoreResult {
  scoreHistoryId: number;
  productId: number;
  productName: string;
  snapshotId: number | null;
  scoringVersionId: number;
  scoringVersionTag: string;
  scoreStatus: "scored" | "insufficient_data";
  demandScore: number | null;
  businessOpportunityScore: number | null;
  businessOpportunity: BusinessOpportunityBreakdown | null;
  dataConfidence: number;
  availableWeightPct: number;
  providerName: string;
  geoScope: string;
  avgMonthlySearches: number | null;
  qoqGrowthPct: number | null;
  yoyGrowthPct: number | null;
  trendDirection: string;
  seasonalityStatus: string;
  peakMonth: string;
  competition: string;
  excludedFactors: string[];
  factors: ScoreFactorBreakdown[];
  positiveReasons: string[];
  negativeReasons: string[];
  summaryText: string;
  calculatedAt: string;
}

export interface ScoringVersionComparison {
  productId: number;
  productName: string;
  versionA: ScoringVersionConfig;
  versionB: ScoringVersionConfig;
  resultA: ProductScoreResult;
  resultB: ProductScoreResult;
  demandScoreDelta: number | null;
  businessScoreDelta: number | null;
  confidenceDelta: number;
}

export interface BatchScoringResult {
  processedProducts: number;
  scoredCount: number;
  insufficientCount: number;
  durationMs: number;
}

export interface TrendMonthPoint {
  yearMonth: string;
  labelFa: string;
  value: number | null;
  dataStatus: "data_available" | "no_data" | "fetch_error";
  isPeak: boolean;
  keywordCount: number;
}

export interface ProductTrendAnalysis {
  productId: number;
  productName: string;
  brand: string;
  categoryName: string;
  providerName: string;
  geoScope: string;
  dataNature: string;
  unit: string;
  dataStatus: "data_available" | "no_data";
  avgMonthlySearches: number | null;
  latestMonthVolume: number | null;
  totalWindowMonths: number;
  validMonthsCount: number;
  missingMonthsCount: number;
  qoqGrowthPct: number | null;
  adjustedQoqGrowthPct: number | null;
  yoyGrowthPct: number | null;
  adjustedYoyGrowthPct: number | null;
  baseVolumeDampingFactor: number;
  slopePerMonthPct: number | null;
  stabilityScore: number | null;
  coefficientOfVariation: number | null;
  trendDirection: "rising" | "falling" | "stable" | "insufficient_data";
  seasonalityStatus: "seasonal" | "non_seasonal" | "insufficient_data";
  peakMonth: string;
  peakMonthLabelFa: string;
  peakToMedianRatio: number | null;
  trendConfidence: number;
  positiveSignals: string[];
  riskSignals: string[];
  summaryText: string;
  series24m: TrendMonthPoint[];
  relativeTrends: TrendsSeriesView[];
  analyzedAt: string;
}

export interface AdvancedFilterPayload {
  brand: string;
  categoryId: number | null;
  uncategorizedOnly: boolean;
  processingStatus: string;
  stockStatus: string;
  priceFilter: string;
  trendDirection: string;
  seasonalityStatus: string;
  competition: string;
  purchaseIntent: string;
  minDemandScore: number | null;
  maxDemandScore: number | null;
  minBusinessScore: number | null;
  maxBusinessScore: number | null;
  minConfidence: number | null;
  maxConfidence: number | null;
  minDataCoverage: number | null;
  maxDataCoverage: number | null;
  minSearchVolume: number | null;
  maxSearchVolume: number | null;
  minQoqGrowth: number | null;
  maxQoqGrowth: number | null;
  minYoyGrowth: number | null;
  maxYoyGrowth: number | null;
  minStabilityScore: number | null;
  maxStabilityScore: number | null;
  minRelatedKeywordsWithData: number | null;
  maxRelatedKeywordsWithData: number | null;
  onlyIncompleteData: boolean;
  onlyWithErrors: boolean;
}

export interface TrendOverviewQuery {
  search: string;
  trendDirection: string;
  seasonalityStatus: string;
  categoryName: string;
  brand: string;
  onlyWithData: boolean;
  sortBy: string;
  limit: number;
  advancedFilter?: AdvancedFilterPayload | null;
}

export interface TrendOverviewResult {
  totalEvaluated: number;
  risingCount: number;
  fallingCount: number;
  stableCount: number;
  seasonalCount: number;
  insufficientCount: number;
  items: ProductTrendAnalysis[];
}

export interface BrandAnalysisItem {
  brandName: string;
  brandFa: string;
  productCount: number;
  keywordCount: number;
  providerName: string;
  geoScope: string;
  periodStart: string;
  periodEnd: string;
  comparisonGroupId: string;
  dataStatus: "data_available" | "no_data";
  demandMetric: number | null;
  growthPct: number | null;
  dataConfidence: number;
  demandSharePct: number | null;
  isGrowing: boolean;
  recommendationStatus: "recommended" | "watch" | "low_demand" | "unknown_data";
  recommendationReason: string;
  fetchedAt: string;
}

export interface BrandComparisonResult {
  scopeTitle: string;
  productId?: number | null;
  comparable: boolean;
  comparabilityReason: string;
  providerName: string;
  geoScope: string;
  periodStart: string;
  periodEnd: string;
  totalBrands: number;
  knownBrandsCount: number;
  unknownBrandsCount: number;
  growingBrandsCount: number;
  brands: BrandAnalysisItem[];
}

export interface BrandListQuery {
  search: string;
  onlyGrowing: boolean;
  onlyWithData: boolean;
  onlyRecommended: boolean;
  providerName: string;
  geoScope: string;
  limit: number;
}

export interface BrandAnalysisRunResult {
  analyzedProducts: number;
  analyzedBrands: number;
  savedRecords: number;
  knownBrandsCount: number;
  unknownBrandsCount: number;
  durationMs: number;
}

export interface KeywordGroupStat {
  key: string;
  keywordCount: number;
  withDataCount: number;
  noDataCount: number;
  totalVolume: number | null;
}

export interface KeywordAnalyticsSummary {
  totalUniqueKeywords: number;
  withDataCount: number;
  noDataCount: number;
  fetchErrorCount: number;
  notFetchedCount: number;
  dataCoveragePct: number;
  intentBreakdown: KeywordGroupStat[];
  typeBreakdown: KeywordGroupStat[];
  topKeywords: ProductKeywordView[];
  topCommercialKeywords: ProductKeywordView[];
  topBrandKeywords: ProductKeywordView[];
}

export interface CredentialSpec {
  key: string;
  providerId: string;
  label: string;
  description: string;
  required: boolean;
  isSecret: boolean;
  isConfigured: boolean;
}

export interface ProviderCapabilities {
  supportsIranGeo: boolean;
  supportsPersianLanguage: boolean;
  supportsMonthlyHistory: boolean;
  supportsCompetition: boolean;
  supportsBids: boolean;
  requiresCredentials: boolean;
  officialApi: boolean;
  supportedGeoScopes: string[];
  limitationsNote: string;
}

export interface AccessCheckResult {
  providerId: string;
  providerName: string;
  status:
    | "ready"
    | "missing_credentials"
    | "geo_restricted"
    | "no_public_official_api"
    | "connection_error";
  iranGeoSupported: boolean;
  persianGlobalSupported: boolean;
  credentialsComplete: boolean;
  missingCredentials: string[];
  summary: string;
  requiredSteps: string[];
  officialPolicyNote: string;
  canOperateOffline: boolean;
  checkedAt: string;
}

export interface ProviderSummaryView {
  id: string;
  displayName: string;
  kind: string;
  description: string;
  capabilities: ProviderCapabilities;
  access: AccessCheckResult;
  credentials: CredentialSpec[];
}

export interface IranAccessFeasibilityReport {
  targetMarket: string;
  primaryLanguage: string;
  googleAdsIranGeoStatus: string;
  googleTrendsOfficialNote: string;
  compliancePolicy: string;
  recommendedLegalSources: string[];
}

export interface ProvidersOverview {
  vaultBackendName: string;
  feasibility: IranAccessFeasibilityReport;
  providers: ProviderSummaryView[];
  aiCredentials: CredentialSpec[];
}

export interface ProviderGuardStats {
  providerId: string;
  configuredQps: number;
  totalApiCalls: number;
  successfulCalls: number;
  failedCalls: number;
  rateLimitHits: number;
  deduplicatedSkipped: number;
  circuitOpen: boolean;
  circuitCategory: string;
  circuitReason: string;
  cooldownUntil: string;
}

export interface KeywordListQuery {
  search: string;
  productId: number | null;
  keywordType: string;
  intentType: string;
  language: string;
  dataStatus: string;
  onlyBrand: boolean;
  includeExcluded: boolean;
  sortBy: string;
  sortDir: "asc" | "desc";
  page: number;
  pageSize: number;
  advancedFilter?: AdvancedFilterPayload | null;
}

export interface ProductKeywordView {
  linkId: number;
  productId: number;
  productName: string;
  keywordId: number;
  term: string;
  language: string;
  keywordType: string;
  intentType: string;
  isBrandKeyword: boolean;
  relevanceScore: number;
  sourceType: string;
  isExcluded: boolean;
  avgMonthlySearches: number | null;
  competition: string;
  competitionIndex: number | null;
  dataStatus: string;
  providerName: string;
  geoScope: string;
  dataNature: string;
  hasMonthlyHistory: boolean;
  demandSharePct: number | null;
  fetchedAt: string;
}

export interface KeywordListResult {
  items: ProductKeywordView[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface KeywordOverviewStats {
  totalUniqueKeywords: number;
  totalProductLinks: number;
  activeProductLinks: number;
  excludedLinks: number;
  productsWithKeywords: number;
  productsWithoutKeywords: number;
  brandKeywordsCount: number;
  typeCounts: Record<string, number>;
  intentCounts: Record<string, number>;
}

export interface AddManualKeywordRequest {
  productId: number;
  term: string;
  keywordType: string;
  intentType: string;
  isBrandKeyword: boolean;
  relevanceScore: number;
}

export interface KeywordExtractionSummary {
  productId: number;
  extractedCount: number;
  durationMs: number;
}

export interface BatchKeywordExtractionResult {
  processedProducts: number;
  totalKeywords: number;
  durationMs: number;
}

export interface DataSnapshotRecord {
  id: number;
  runType: string;
  scopeSummary: string;
  targetCount: number;
  completedCount: number;
  noDataCount: number;
  failedCount: number;
  status: string;
  startedAt: string;
  finishedAt: string | null;
}

export interface KeywordMonthlyVolumeItem {
  id: number;
  metricHistoryId: number;
  keywordId: number;
  yearMonth: string;
  searchVolume: number | null;
  dataStatus: string;
}

export interface KeywordMetricHistoryView {
  id: number;
  keywordId: number;
  term: string;
  snapshotId: number | null;
  providerName: string;
  providerRequestId: string;
  fetchedAt: string;
  periodStart: string;
  periodEnd: string;
  geoScope: string;
  dataType: string;
  unit: string;
  dataNature: string;
  dataStatus: string;
  validityStatus: string;
  avgMonthlySearches: number | null;
  competition: string;
  competitionIndex: number | null;
  topBidLow: number | null;
  topBidHigh: number | null;
  rawMetaJson: string;
  monthlyVolumes: KeywordMonthlyVolumeItem[];
}

export interface TrendsPointValue {
  dateLabel: string;
  value: number | null;
}

export interface TrendsSeriesView {
  id: number;
  productId: number | null;
  keywordId: number | null;
  term: string;
  snapshotId: number | null;
  providerName: string;
  comparisonGroupId: string;
  anchorTerm: string;
  geoScope: string;
  periodStart: string;
  periodEnd: string;
  dataNature: string;
  dataStatus: string;
  points: TrendsPointValue[];
  fetchedAt: string;
}

export interface SnapshotCompareItem {
  keywordId: number;
  term: string;
  providerName: string;
  geoScope: string;
  oldStatus: string;
  newStatus: string;
  oldVolume: number | null;
  newVolume: number | null;
  deltaAbs: number | null;
  deltaPct: number | null;
  changeType: "improved" | "declined" | "unchanged" | "status_changed" | "incomparable";
}

export interface SnapshotComparisonResult {
  oldSnapshot: DataSnapshotRecord;
  newSnapshot: DataSnapshotRecord;
  totalCompared: number;
  improvedCount: number;
  declinedCount: number;
  unchangedCount: number;
  items: SnapshotCompareItem[];
}

export interface KeywordMetricsImportRequest {
  filePath: string;
  sheetName: string;
  providerName: string;
  geoScope: string;
  dataNature: string;
  periodStart: string;
  periodEnd: string;
  scopeSummary: string;
}

export interface TrendsCSVImportRequest {
  filePath: string;
  comparisonGroupId: string;
  anchorTerm: string;
  geoScope: string;
  scopeSummary: string;
}

export interface SearchConsoleImportRequest {
  filePath: string;
  sheetName: string;
  geoScope: string;
  periodStart: string;
  periodEnd: string;
  scopeSummary: string;
}

export interface GoogleAdsFetchRequest {
  keywords: string[];
  language: string;
  geoScope: string;
  includeHistory: boolean;
  scopeSummary: string;
}

export interface MarketDataImportResult {
  snapshotId: number;
  importType: string;
  providerName: string;
  geoScope: string;
  comparisonGroupId?: string;
  savedRecords: number;
  savedMonthlyPoints: number;
  matchedExistingKeywords: number;
  createdNewKeywords: number;
  dataAvailableCount: number;
  noDataCount: number;
  skippedRows: number;
  warnings: string[];
  durationMs: number;
}

export type ExternalBundleSlot =
  | "products"
  | "product_keywords"
  | "central_keywords"
  | "monthly_metrics";

export interface ExternalBundleFileCheck {
  filePath: string;
  fileName: string;
  detectedType: ExternalBundleSlot | "unknown";
  headers: string[];
  rowCount: number;
}

export interface ExternalBundleImportRequest {
  productsFilePath: string;
  productKeywordsFilePath: string;
  centralKeywordsFilePath: string;
  monthlyMetricsFilePath: string;
  providerName: string;
  geoScope: string;
  productMatchMode: "match_or_create" | "always_create" | "match_only";
  includeUnconnectedCentralKeywords: boolean;
  autoCalculateScores: boolean;
  scopeSummary: string;
}

export interface ExternalBundleImportResult {
  snapshotId: number;
  importBatchId?: number;
  providerName: string;
  geoScope: string;
  productMatchMode: string;
  createdProducts: number;
  matchedExistingProducts: number;
  skippedProducts: number;
  createdCategories: number;
  totalKeywordsUpserted: number;
  createdNewKeywords: number;
  matchedExistingKeywords: number;
  productKeywordLinksSaved: number;
  unmatchedLinkRows: number;
  keywordMetricsSaved: number;
  dataAvailableMetrics: number;
  noDataMetrics: number;
  monthlyVolumePointsSaved: number;
  scoredProducts: number;
  insufficientScoreProducts: number;
  warnings: string[];
  durationMs: number;
}

export interface ColumnMapping {
  name: number;
  brand: number;
  category: number;
  description: number;
  buyPrice: number;
  sellPrice: number;
  stockStatus: number;
  sourceSite: number;
  sourceUrl: number;
  externalCode: number;
  sourceProductId: number;
  rawKeywords: number;
}

export interface FileInspectResult {
  filePath: string;
  fileName: string;
  fileType: string;
  sheets: string[];
  selectedSheet: string;
  headers: string[];
  sampleRows: string[][];
  estimatedRows: number;
  suggestedMapping: ColumnMapping;
}

export interface ImportRequest {
  filePath: string;
  sheetName: string;
  mapping: ColumnMapping;
  defaultSourceSite: string;
}

export interface ImportBatchResult {
  importBatchId?: number | null;
  totalRows: number;
  importedCount: number;
  skippedEmptyNameCount: number;
  createdCategoriesCount: number;
  unparsedPriceCount: number;
  warnings: string[];
  durationMs: number;
}

export interface ImportBatchRecord {
  id: number;
  fileName: string;
  sheetName: string;
  defaultSourceSite: string;
  totalRows: number;
  importedCount: number;
  skippedEmptyNameCount: number;
  createdCategoriesCount: number;
  activeProductsCount: number;
  createdAt: string;
}

export interface DeleteImportBatchResult {
  batchId: number;
  fileName: string;
  deletedProducts: number;
  deletedCategories: number;
  deletedKeywords: number;
  deletedJobs: number;
  message: string;
}

export interface DeleteProductsBatchResult {
  requestedCount: number;
  deletedCount: number;
  message: string;
}

export interface ProductListQuery {
  search: string;
  brand: string;
  categoryId: number | null;
  importBatchId?: number | null;
  uncategorizedOnly: boolean;
  processingStatus: string;
  stockStatus: string;
  priceFilter: string;
  trendDirection: string;
  seasonalityStatus?: string;
  competition: string;
  purchaseIntent?: string;
  minDemandScore: number | null;
  maxDemandScore: number | null;
  minBusinessScore: number | null;
  maxBusinessScore: number | null;
  minConfidence: number | null;
  maxConfidence: number | null;
  minDataCoverage?: number | null;
  maxDataCoverage?: number | null;
  minSearchVolume: number | null;
  maxSearchVolume: number | null;
  minQoqGrowth: number | null;
  maxQoqGrowth: number | null;
  minYoyGrowth: number | null;
  maxYoyGrowth: number | null;
  minStabilityScore?: number | null;
  maxStabilityScore?: number | null;
  minRelatedKeywordsWithData?: number | null;
  maxRelatedKeywordsWithData?: number | null;
  onlyIncompleteData: boolean;
  onlyWithErrors: boolean;
  sortBy: string;
  sortDir: "asc" | "desc";
  page: number;
  pageSize: number;
}

export interface ProductListItem {
  id: number;
  externalCode: string;
  name: string;
  brand: string;
  categoryId: number | null;
  categoryName: string;
  processingStatus: string;
  buyPrice: number | null;
  sellPrice: number | null;
  stockStatus: string;
  sourceSite: string;
  sourcesCount: number;
  demandScore: number | null;
  businessOpportunityScore: number | null;
  dataConfidenceScore: number | null;
  avgMonthlySearches: number | null;
  qoqGrowthPct: number | null;
  yoyGrowthPct: number | null;
  trendDirection: string;
  seasonalityStatus: string;
  peakMonth: string;
  competition: string;
  hasOpenErrors: boolean;
  firstImportedAt: string;
  lastProcessedAt: string;
}

export interface ProductListResult {
  items: ProductListItem[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface ProductSource {
  id: number;
  productId: number;
  originalProductId: number | null;
  sourceSite: string;
  sourceUrl: string;
  sourceProductId: string;
  buyPrice: number | null;
  sellPrice: number | null;
  stockStatus: string;
  rawKeywords: string;
  createdAt: string;
  updatedAt: string;
}

export interface ProductCategoryLink {
  categoryId: number;
  categoryName: string;
  slug: string;
  status: string;
  isPrimary: boolean;
  confidence: number | null;
  sourceType: string;
}

export interface ProductRecord {
  id: number;
  externalCode: string;
  name: string;
  normalizedName: string;
  brand: string;
  brandId?: number | null;
  categoryId: number | null;
  suggestedCategoryId: number | null;
  rawImportCategory?: string;
  description: string;
  processingStatus: string;
  isMerged: boolean;
  mergedIntoId: number | null;
  importBatchId?: number | null;
  aiCatBrandStatus: string;
  aiCatBrandConfidence: number | null;
  aiCatBrandNote: string;
  aiCatBrandReviewedAt: string | null;
  firstImportedAt: string;
  lastProcessedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface MergedSourceProduct {
  product: ProductRecord;
  categoryName: string;
  historyId: number | null;
  mergedAt: string | null;
  mergeNote: string;
  sources: ProductSource[];
}

export interface ProductDetail {
  product: ProductRecord;
  categoryName: string;
  categories?: ProductCategoryLink[];
  sources: ProductSource[];
  mergeCount: number;
  mergedFrom: MergedSourceProduct[];
  mergedIntoProduct: {
    id: number;
    name: string;
    brand: string;
    categoryId: number | null;
    categoryName: string;
  } | null;
}

export type CategoryStatus = "suggested" | "confirmed" | "inactive";

export interface CategoryWithCount {
  id: number;
  name: string;
  slug: string;
  parentId: number | null;
  parentName: string;
  sourceType: string;
  status: CategoryStatus;
  isConfirmed: boolean;
  productCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface FilterOptions {
  brands: string[];
  categories: CategoryWithCount[];
  sourceSites: string[];
}

export interface ExportColumnSpec {
  key: string;
  label: string;
  group: "base" | "analytics";
  defaultChecked: boolean;
}

export interface ExportRequest {
  format: "xlsx" | "csv";
  mode: "combined" | "base_only" | "analytics_only" | "separate_sheets";
  columns: string[];
  query: ProductListQuery;
  outputPath: string;
  calendarMode?: "jalali" | "gregorian";
}

export interface ExportResult {
  filePath: string;
  format: string;
  mode: string;
  exportedRows: number;
  columnCount: number;
  sheets: string[];
  durationMs: number;
}

export interface CreateCategoryInput {
  name: string;
  parentId: number | null;
}

export interface UpdateCategoryInput {
  id: number;
  name: string;
  parentId: number | null;
  status?: CategoryStatus;
}

export interface BulkDeleteCategoriesResult {
  requestedCount: number;
  deletedCount: number;
  message: string;
}

export interface BulkUpdateCategoryStatusRequest {
  categoryIds: number[];
  status: CategoryStatus;
}

export interface ExtractImportCategoriesResult {
  foundUniqueCount: number;
  createdSuggestedCount: number;
  alreadyExistingCount: number;
  suggestedCategories: CategoryWithCount[];
  message: string;
}

export interface SetProductCategoriesRequest {
  productId: number;
  categoryIds: number[];
  primaryCategoryId: number | null;
}

export type BrandMasterStatus = "suggested" | "confirmed" | "inactive";

export interface BrandRecord {
  id: number;
  name: string;
  nameFa: string;
  slug: string;
  aliases: string[];
  sourceType: string;
  status: BrandMasterStatus;
  productCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface CreateBrandInput {
  name: string;
  nameFa: string;
  aliases: string[];
  sourceType?: string;
  status?: BrandMasterStatus;
}

export interface UpdateBrandInput {
  id: number;
  name: string;
  nameFa: string;
  aliases: string[];
  status?: BrandMasterStatus;
}

export interface BulkUpdateBrandStatusRequest {
  brandIds: number[];
  status: BrandMasterStatus;
}

export interface BulkDeleteBrandsResult {
  requestedCount: number;
  deletedCount: number;
  message: string;
}

export interface AssignBrandRequest {
  productIds: number[];
  brandId: number | null;
}

export interface AssignCategoryRequest {
  productIds: number[];
  categoryId: number | null;
}

export interface AssignCategoryByFilterRequest {
  query: ProductListQuery;
  categoryId: number | null;
}

export interface DedupScanOptions {
  minSimilarity: number;
  maxCandidates: number;
}

export interface DedupScanResult {
  scannedProducts: number;
  matchedPairs: number;
  savedOrUpdated: number;
  pendingTotal: number;
  durationMs: number;
}

export interface MergeProductSummary {
  id: number;
  externalCode: string;
  name: string;
  brand: string;
  categoryName: string;
  description: string;
  sources: ProductSource[];
}

export interface MergeCandidateView {
  id: number;
  similarityScore: number;
  matchReason: string;
  status: string;
  createdAt: string;
  productA: MergeProductSummary;
  productB: MergeProductSummary;
}

export interface MergeCandidateListResult {
  items: MergeCandidateView[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface ApproveMergeRequest {
  candidateId: number | null;
  primaryProductId: number;
  mergedProductId: number;
  note: string;
}

export interface MergeHistoryView {
  id: number;
  primaryProductId: number;
  primaryProductName: string;
  mergedProductId: number;
  mergedProductName: string;
  movedSourcesCount: number;
  mergedAt: string;
  revertedAt: string;
  isReverted: boolean;
  note: string;
}

export interface BackupFileInfo {
  fileName: string;
  filePath: string;
  backupKind: "full_zip" | "database" | "settings";
  sizeBytes: number;
  modifiedAt: string;
}

export interface BackupOperationResult {
  operation: string;
  filePath: string;
  safetyBackup: string;
  sizeBytes: number;
  importedRecords: number;
  message: string;
  durationMs: number;
}

export type DeleteDataScope = "external_data" | "products_and_analytics" | "factory_reset";

export interface DeleteDataRequest {
  scope: DeleteDataScope;
  confirmPhrase: string;
  createBackupBeforeDelete: boolean;
}

export interface DeleteDataResult {
  scope: string;
  safetyBackupPath: string;
  deletedCounts: Record<string, number>;
  message: string;
  executedAt: string;
}

export interface SystemLogItem {
  id: number;
  createdAt: string;
  level: "DEBUG" | "INFO" | "WARN" | "ERROR" | "FATAL";
  operationId: string;
  productId: number | null;
  productName: string;
  module: string;
  apiName: string;
  requestType: string;
  durationMs: number;
  requestStatus: string;
  retryCount: number;
  errorCode: string;
  message: string;
  detailsJson: string;
}

export interface LogQuery {
  search: string;
  level: string;
  module: string;
  apiName: string;
  operationId: string;
  productQuery: string;
  productId: number | null;
  errorCode: string;
  requestStatus: string;
  dateFrom: string;
  dateTo: string;
  page: number;
  pageSize: number;
}

export interface LogListResult {
  items: SystemLogItem[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface LogFilterOptions {
  modules: string[];
  apiNames: string[];
  errorCodes: string[];
}

export interface LogExportRequest {
  format: "csv" | "jsonl";
  query: LogQuery;
  outputPath: string;
}

export interface LogExportResult {
  filePath: string;
  format: string;
  exportedRows: number;
  durationMs: number;
}

export interface ErrorRecordItem {
  id: number;
  jobId: number | null;
  jobItemId: number | null;
  productId: number | null;
  productName: string;
  stage: string;
  errorCategory: string;
  errorCode: string;
  errorMessage: string;
  technicalDetails: string;
  retryCount: number;
  status: "open" | "retrying" | "resolved" | "dismissed";
  occurredAt: string;
  resolvedAt: string | null;
}

export interface ErrorQuery {
  search: string;
  errorCategory: string;
  status: string;
  stage: string;
  dateFrom: string;
  dateTo: string;
  page: number;
  pageSize: number;
}

export interface ErrorListResult {
  items: ErrorRecordItem[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface ErrorSummary {
  totalErrors: number;
  openCount: number;
  retryingCount: number;
  resolvedCount: number;
  dismissedCount: number;
  categoryCounts: Record<string, number>;
  availableStages: string[];
}

export interface ErrorActionResult {
  affectedErrors: number;
  affectedProducts: number;
  message: string;
}

export interface ErrorExportRequest {
  format: "xlsx" | "csv";
  query: ErrorQuery;
  outputPath: string;
}

export interface ErrorExportResult {
  filePath: string;
  format: string;
  exportedRows: number;
  durationMs: number;
}

export interface ProcessingSettings {
  workerCount: number;
  requestTimeoutSec: number;
  maxRetries: number;
  rateLimitPerSec: number;
}

export interface CreateJobRequest {
  title: string;
  jobType: string;
  scopeType: "all" | "unprocessed" | "selected" | "filtered" | "categories" | "retry_failed";
  productIds: number[];
  categoryIds: number[];
  filterQuery?: ProductListQuery;
  workerCount: number;
  rateLimitPerSec: number;
  maxRetries: number;
  stages: string[];
  providerId?: string;
  geoScope?: string;
  language?: string;
  cacheTtlHours?: number;
  maxKeywordsPerProduct?: number;
}

export interface JobPreview {
  scopeType: string;
  scopeSummary: string;
  jobType: string;
  targetCount: number;
  stages: string[];
  workerCount: number;
  rateLimitPerSec: number;
  maxRetries: number;
  providerId?: string;
  geoScope?: string;
  language?: string;
  cacheTtlHours?: number;
  maxKeywordsPerProduct?: number;
}

export interface JobRecord {
  id: number;
  jobType: string;
  title: string;
  status: string;
  totalItems: number;
  completedItems: number;
  partialItems: number;
  failedItems: number;
  noDataItems: number;
  workerCount: number;
  configJson: string;
  startedAt: string | null;
  pausedAt: string | null;
  finishedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface JobItemView {
  id: number;
  jobId: number;
  productId: number;
  productName: string;
  priority: number;
  status: string;
  currentStage: string;
  completedStagesJson: string;
  retryCount: number;
  maxRetries: number;
  nextRetryAt: string | null;
  idempotencyKey: string;
  lastErrorCode: string;
  lastErrorMessage: string;
  startedAt: string | null;
  finishedAt: string | null;
  updatedAt: string;
}

export interface JobItemListResult {
  items: JobItemView[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface JobProgressEvent {
  job: JobRecord;
  progressPercent: number;
  remainingItems: number;
  activeWorkers: number;
}

export interface RecoveryReport {
  recoveredJobs: number;
  resetItems: number;
  recoverableIds: number[];
}

interface WailsAppBinding {
  GetSystemInfo: () => Promise<SystemInfo>;
  GetDatabaseStatus: () => Promise<DatabaseStatus>;
  GetDashboardOverview: () => Promise<DashboardOverview>;
  ScoreProduct: (productId: number) => Promise<ProductScoreResult>;
  ScoreProductsBatch: (onlyWithMarketData: boolean, limit: number) => Promise<BatchScoringResult>;
  GetLatestProductScore: (productId: number) => Promise<ProductScoreResult | null>;
  ListProductScoreHistory: (productId: number, limit: number) => Promise<ProductScoreResult[]>;
  GetActiveScoringVersion: () => Promise<ScoringVersionConfig>;
  ListScoringVersions: () => Promise<ScoringVersionConfig[]>;
  CreateScoringVersion: (req: CreateScoringVersionRequest) => Promise<ScoringVersionConfig>;
  ActivateScoringVersion: (versionId: number) => Promise<ScoringVersionConfig>;
  CompareScoringVersions: (
    productId: number,
    versionAId: number,
    versionBId: number
  ) => Promise<ScoringVersionComparison>;
  AnalyzeProductTrend: (productId: number) => Promise<ProductTrendAnalysis>;
  ListTrendOverview: (query: TrendOverviewQuery) => Promise<TrendOverviewResult>;
  AnalyzeProductBrands: (productId: number) => Promise<BrandComparisonResult>;
  AnalyzeBrandsBatch: (limit: number) => Promise<BrandAnalysisRunResult>;
  CompareProductBrands: (productId: number) => Promise<BrandComparisonResult>;
  ListBrandAnalytics: (query: BrandListQuery) => Promise<BrandComparisonResult>;
  GetKeywordAnalyticsSummary: (topLimit: number) => Promise<KeywordAnalyticsSummary>;
  GetProvidersOverview: () => Promise<ProvidersOverview>;
  CheckProviderAccess: (providerId: string) => Promise<AccessCheckResult>;
  GetProviderGuardStats: () => Promise<ProviderGuardStats[]>;
  ResetProviderCircuit: (providerId: string) => Promise<void>;
  SaveCredential: (key: string, value: string) => Promise<void>;
  DeleteCredential: (key: string) => Promise<void>;
  SelectMarketDataFile: (kind: string) => Promise<string>;
  ImportKeywordMetricsFile: (req: KeywordMetricsImportRequest) => Promise<MarketDataImportResult>;
  ImportGoogleTrendsCSV: (req: TrendsCSVImportRequest) => Promise<MarketDataImportResult>;
  ImportSearchConsoleFile: (req: SearchConsoleImportRequest) => Promise<MarketDataImportResult>;
  FetchGoogleAdsKeywords: (req: GoogleAdsFetchRequest) => Promise<MarketDataImportResult>;
  SelectExternalBundleFile: (slot: string) => Promise<string>;
  CheckExternalBundleFile: (filePath: string) => Promise<ExternalBundleFileCheck>;
  ImportExternalBundle: (req: ExternalBundleImportRequest) => Promise<ExternalBundleImportResult>;
  ListDataSnapshots: (limit: number) => Promise<DataSnapshotRecord[]>;
  CompareDataSnapshots: (oldId: number, newId: number, limit: number) => Promise<SnapshotComparisonResult>;
  GetKeywordMetricHistory: (keywordId: number, limit: number) => Promise<KeywordMetricHistoryView[]>;
  ListTrendsHistory: (productId: number | null, keywordId: number | null, limit: number) => Promise<TrendsSeriesView[]>;
  ExtractProductKeywords: (productId: number) => Promise<KeywordExtractionSummary>;
  ExtractBatchKeywords: (onlyWithoutKeywords: boolean, limit: number) => Promise<BatchKeywordExtractionResult>;
  ListKeywords: (query: KeywordListQuery) => Promise<KeywordListResult>;
  GetProductKeywords: (productId: number, includeExcluded: boolean) => Promise<ProductKeywordView[]>;
  AddManualProductKeyword: (req: AddManualKeywordRequest) => Promise<ProductKeywordView>;
  SetProductKeywordExcluded: (productId: number, keywordId: number, excluded: boolean) => Promise<void>;
  GetKeywordStats: () => Promise<KeywordOverviewStats>;
  Ping: () => Promise<PingResponse>;
  SelectImportFile: () => Promise<string>;
  InspectImportFile: (filePath: string, sheetName: string) => Promise<FileInspectResult>;
  ImportProductsFile: (req: ImportRequest) => Promise<ImportBatchResult>;
  ListImportBatches: (limit: number) => Promise<ImportBatchRecord[]>;
  DeleteImportBatch: (batchId: number) => Promise<DeleteImportBatchResult>;
  DeleteProducts: (productIds: number[]) => Promise<DeleteProductsBatchResult>;
  DeleteProductsByFilter: (query: ProductListQuery) => Promise<DeleteProductsBatchResult>;
  ListProducts: (query: ProductListQuery) => Promise<ProductListResult>;
  ListProductIDsByQuery: (query: ProductListQuery) => Promise<number[]>;
  GetProductFilterOptions: () => Promise<FilterOptions>;
  GetProductDetail: (id: number) => Promise<ProductDetail>;
  GetExportColumns: () => Promise<ExportColumnSpec[]>;
  SelectExportPath: (format: string) => Promise<string>;
  ExportProducts: (req: ExportRequest) => Promise<ExportResult>;
  ListCategories: () => Promise<CategoryWithCount[]>;
  CreateCategory: (input: CreateCategoryInput) => Promise<CategoryWithCount>;
  UpdateCategory: (input: UpdateCategoryInput) => Promise<CategoryWithCount>;
  DeleteCategory: (id: number) => Promise<void>;
  DeleteCategoriesBatch: (ids: number[]) => Promise<BulkDeleteCategoriesResult>;
  UpdateCategoriesStatusBatch: (req: BulkUpdateCategoryStatusRequest) => Promise<number>;
  ExtractImportCategories: (importBatchId: number | null) => Promise<ExtractImportCategoriesResult>;
  SetProductCategories: (req: SetProductCategoriesRequest) => Promise<void>;
  ListBrands: () => Promise<BrandRecord[]>;
  CreateBrand: (input: CreateBrandInput) => Promise<BrandRecord>;
  UpdateBrand: (input: UpdateBrandInput) => Promise<BrandRecord>;
  DeleteBrand: (id: number) => Promise<void>;
  DeleteBrandsBatch: (ids: number[]) => Promise<BulkDeleteBrandsResult>;
  UpdateBrandsStatusBatch: (req: BulkUpdateBrandStatusRequest) => Promise<number>;
  AssignProductsBrand: (req: AssignBrandRequest) => Promise<number>;
  SeedStandardMedicalCategories: () => Promise<number>;
  AssignProductsCategory: (req: AssignCategoryRequest) => Promise<number>;
  AssignProductsCategoryByFilter: (req: AssignCategoryByFilterRequest) => Promise<number>;
  ScanDuplicateCandidates: (opts: DedupScanOptions) => Promise<DedupScanResult>;
  ListMergeCandidates: (page: number, pageSize: number) => Promise<MergeCandidateListResult>;
  ApproveMerge: (req: ApproveMergeRequest) => Promise<MergeHistoryView>;
  RejectMergeCandidate: (candidateId: number) => Promise<void>;
  ListMergeHistory: (limit: number) => Promise<MergeHistoryView[]>;
  RevertMerge: (historyId: number) => Promise<void>;
  ListLocalBackups: () => Promise<BackupFileInfo[]>;
  SelectBackupSavePath: (kind: string) => Promise<string>;
  SelectBackupOpenPath: (kind: string) => Promise<string>;
  ExportFullBackup: (outputPath: string) => Promise<BackupOperationResult>;
  ImportFullBackup: (zipPath: string) => Promise<BackupOperationResult>;
  BackupDatabase: (outputPath: string) => Promise<BackupOperationResult>;
  RestoreDatabase: (sourcePath: string) => Promise<BackupOperationResult>;
  ExportSettings: (outputPath: string) => Promise<BackupOperationResult>;
  ImportSettings: (sourcePath: string) => Promise<BackupOperationResult>;
  DeleteAllData: (req: DeleteDataRequest) => Promise<DeleteDataResult>;
  ListLogs: (query: LogQuery) => Promise<LogListResult>;
  GetLogFilterOptions: () => Promise<LogFilterOptions>;
  GetProductRetryHistory: (productId: number, limit: number) => Promise<SystemLogItem[]>;
  SelectLogExportPath: (format: string) => Promise<string>;
  ExportLogs: (req: LogExportRequest) => Promise<LogExportResult>;
  ListErrors: (query: ErrorQuery) => Promise<ErrorListResult>;
  GetErrorSummary: () => Promise<ErrorSummary>;
  RetryErrorItems: (errorIds: number[]) => Promise<ErrorActionResult>;
  RetryAllOpenErrors: () => Promise<ErrorActionResult>;
  RemoveErrorsFromQueue: (errorIds: number[]) => Promise<ErrorActionResult>;
  ResolveErrorItems: (errorIds: number[]) => Promise<ErrorActionResult>;
  SelectErrorExportPath: (format: string) => Promise<string>;
  ExportErrors: (req: ErrorExportRequest) => Promise<ErrorExportResult>;
  GetProcessingSettings: () => Promise<ProcessingSettings>;
  SaveProcessingSettings: (cfg: ProcessingSettings) => Promise<void>;
  GetJobRecoveryReport: () => Promise<RecoveryReport>;
  PreviewJob: (req: CreateJobRequest) => Promise<JobPreview>;
  StartJob: (req: CreateJobRequest) => Promise<JobRecord>;
  ListJobs: (limit: number) => Promise<JobRecord[]>;
  ListJobItems: (jobId: number, status: string, page: number, pageSize: number) => Promise<JobItemListResult>;
  PauseJob: (jobId: number) => Promise<JobRecord>;
  ResumeJob: (jobId: number) => Promise<JobRecord>;
  CancelJob: (jobId: number) => Promise<JobRecord>;
  RetryFailedJobItems: (jobId: number) => Promise<JobRecord>;
}

interface WailsRuntimeBridge {
  EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => () => void;
}

declare global {
  interface Window {
    go?: {
      app?: {
        App?: WailsAppBinding;
      };
    };
    runtime?: WailsRuntimeBridge;
  }
}

function getBinding(): WailsAppBinding {
  const binding = window.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export function subscribeEvent<T>(eventName: string, handler: (payload: T) => void): () => void {
  const eventsOn = window.runtime?.EventsOn;
  if (!eventsOn) {
    return () => {};
  }
  return eventsOn(eventName, (data: unknown) => {
    handler(data as T);
  });
}

export const fetchSystemInfo = () => getBinding().GetSystemInfo();
export const fetchDatabaseStatus = () => getBinding().GetDatabaseStatus();
export const getDashboardOverview = () => getBinding().GetDashboardOverview();
export const scoreProduct = (productId: number) => getBinding().ScoreProduct(productId);
export const scoreProductsBatch = (onlyWithMarketData = true, limit = 1000) =>
  getBinding().ScoreProductsBatch(onlyWithMarketData, limit);
export const getLatestProductScore = (productId: number) =>
  getBinding().GetLatestProductScore(productId);
export const listProductScoreHistory = (productId: number, limit = 20) =>
  getBinding().ListProductScoreHistory(productId, limit);
export const getActiveScoringVersion = () => getBinding().GetActiveScoringVersion();
export const listScoringVersions = () => getBinding().ListScoringVersions();
export const createScoringVersion = (req: CreateScoringVersionRequest) =>
  getBinding().CreateScoringVersion(req);
export const activateScoringVersion = (versionId: number) =>
  getBinding().ActivateScoringVersion(versionId);
export const compareScoringVersions = (
  productId: number,
  versionAId: number,
  versionBId: number
) => getBinding().CompareScoringVersions(productId, versionAId, versionBId);
export const analyzeProductTrend = (productId: number) =>
  getBinding().AnalyzeProductTrend(productId);
export const listTrendOverview = (query: TrendOverviewQuery) =>
  getBinding().ListTrendOverview(query);
export const analyzeProductBrands = (productId: number) =>
  getBinding().AnalyzeProductBrands(productId);
export const analyzeBrandsBatch = (limit: number) =>
  getBinding().AnalyzeBrandsBatch(limit);
export const compareProductBrands = (productId: number) =>
  getBinding().CompareProductBrands(productId);
export const listBrandAnalytics = (query: BrandListQuery) =>
  getBinding().ListBrandAnalytics(query);
export const getKeywordAnalyticsSummary = (topLimit = 15) =>
  getBinding().GetKeywordAnalyticsSummary(topLimit);
export const getProvidersOverview = () => getBinding().GetProvidersOverview();
export const checkProviderAccess = (providerId: string) =>
  getBinding().CheckProviderAccess(providerId);
export const getProviderGuardStats = () => getBinding().GetProviderGuardStats();
export const resetProviderCircuit = (providerId: string) =>
  getBinding().ResetProviderCircuit(providerId);
export const saveCredential = (key: string, value: string) =>
  getBinding().SaveCredential(key, value);
export const deleteCredential = (key: string) =>
  getBinding().DeleteCredential(key);
export const selectMarketDataFile = (kind: "keyword_metrics" | "trends" | "gsc") =>
  getBinding().SelectMarketDataFile(kind);
export const importKeywordMetricsFile = (req: KeywordMetricsImportRequest) =>
  getBinding().ImportKeywordMetricsFile(req);
export const importGoogleTrendsCSV = (req: TrendsCSVImportRequest) =>
  getBinding().ImportGoogleTrendsCSV(req);
export const importSearchConsoleFile = (req: SearchConsoleImportRequest) =>
  getBinding().ImportSearchConsoleFile(req);
export const fetchGoogleAdsKeywords = (req: GoogleAdsFetchRequest) =>
  getBinding().FetchGoogleAdsKeywords(req);
export const selectExternalBundleFile = (slot: ExternalBundleSlot) =>
  getBinding().SelectExternalBundleFile(slot);
export const checkExternalBundleFile = (filePath: string) =>
  getBinding().CheckExternalBundleFile(filePath);
export const importExternalBundle = (req: ExternalBundleImportRequest) =>
  getBinding().ImportExternalBundle(req);
export const listDataSnapshots = (limit = 50) =>
  getBinding().ListDataSnapshots(limit);
export const compareDataSnapshots = (oldId: number, newId: number, limit = 200) =>
  getBinding().CompareDataSnapshots(oldId, newId, limit);
export const getKeywordMetricHistory = (keywordId: number, limit = 24) =>
  getBinding().GetKeywordMetricHistory(keywordId, limit);
export const listTrendsHistory = (
  productId: number | null = null,
  keywordId: number | null = null,
  limit = 30
) => getBinding().ListTrendsHistory(productId, keywordId, limit);
export const extractProductKeywords = (productId: number) =>
  getBinding().ExtractProductKeywords(productId);
export const extractBatchKeywords = (onlyWithoutKeywords: boolean, limit: number) =>
  getBinding().ExtractBatchKeywords(onlyWithoutKeywords, limit);
export const listKeywords = (query: KeywordListQuery) =>
  getBinding().ListKeywords(query);
export const getProductKeywords = (productId: number, includeExcluded = true) =>
  getBinding().GetProductKeywords(productId, includeExcluded);
export const addManualProductKeyword = (req: AddManualKeywordRequest) =>
  getBinding().AddManualProductKeyword(req);
export const setProductKeywordExcluded = (
  productId: number,
  keywordId: number,
  excluded: boolean
) => getBinding().SetProductKeywordExcluded(productId, keywordId, excluded);
export const getKeywordStats = () => getBinding().GetKeywordStats();
export const pingBackend = () => getBinding().Ping();
export const selectImportFile = () => getBinding().SelectImportFile();
export const inspectImportFile = (filePath: string, sheetName = "") =>
  getBinding().InspectImportFile(filePath, sheetName);
export const importProductsFile = (req: ImportRequest) =>
  getBinding().ImportProductsFile(req);
export const listImportBatches = (limit = 100) =>
  getBinding().ListImportBatches(limit);
export const deleteImportBatch = (batchId: number) =>
  getBinding().DeleteImportBatch(batchId);
export const deleteProducts = (productIds: number[]) =>
  getBinding().DeleteProducts(productIds);
export const deleteProductsByFilter = (query: ProductListQuery) =>
  getBinding().DeleteProductsByFilter(query);
export const listProducts = (query: ProductListQuery) =>
  getBinding().ListProducts(query);
export const listFilteredProductIds = (query: ProductListQuery) =>
  getBinding().ListProductIDsByQuery(query);
export const getProductFilterOptions = () => getBinding().GetProductFilterOptions();
export const getProductDetail = (id: number) => getBinding().GetProductDetail(id);
export const getExportColumns = () => getBinding().GetExportColumns();
export const selectExportPath = (format: "xlsx" | "csv") =>
  getBinding().SelectExportPath(format);
export const exportProducts = (req: ExportRequest) =>
  getBinding().ExportProducts(req);
export const listCategories = () => getBinding().ListCategories();
export const createCategory = (input: CreateCategoryInput) =>
  getBinding().CreateCategory(input);
export const updateCategory = (input: UpdateCategoryInput) =>
  getBinding().UpdateCategory(input);
export const deleteCategory = (id: number) => getBinding().DeleteCategory(id);
export const deleteCategoriesBatch = (ids: number[]) =>
  getBinding().DeleteCategoriesBatch(ids);
export const updateCategoriesStatusBatch = (req: BulkUpdateCategoryStatusRequest) =>
  getBinding().UpdateCategoriesStatusBatch(req);
export const extractImportCategories = (importBatchId: number | null = null) =>
  getBinding().ExtractImportCategories(importBatchId);
export const setProductCategories = (req: SetProductCategoriesRequest) =>
  getBinding().SetProductCategories(req);
export const listBrands = () => getBinding().ListBrands();
export const createBrand = (input: CreateBrandInput) => getBinding().CreateBrand(input);
export const updateBrand = (input: UpdateBrandInput) => getBinding().UpdateBrand(input);
export const deleteBrand = (id: number) => getBinding().DeleteBrand(id);
export const deleteBrandsBatch = (ids: number[]) => getBinding().DeleteBrandsBatch(ids);
export const updateBrandsStatusBatch = (req: BulkUpdateBrandStatusRequest) =>
  getBinding().UpdateBrandsStatusBatch(req);
export const assignProductsBrand = (req: AssignBrandRequest) =>
  getBinding().AssignProductsBrand(req);
export const seedStandardMedicalCategories = () =>
  getBinding().SeedStandardMedicalCategories();
export const assignProductsCategory = (req: AssignCategoryRequest) =>
  getBinding().AssignProductsCategory(req);
export const assignProductsCategoryByFilter = (req: AssignCategoryByFilterRequest) =>
  getBinding().AssignProductsCategoryByFilter(req);
export const scanDuplicateCandidates = (opts: DedupScanOptions) =>
  getBinding().ScanDuplicateCandidates(opts);
export const listMergeCandidates = (page: number, pageSize: number) =>
  getBinding().ListMergeCandidates(page, pageSize);
export const approveMerge = (req: ApproveMergeRequest) =>
  getBinding().ApproveMerge(req);
export const rejectMergeCandidate = (candidateId: number) =>
  getBinding().RejectMergeCandidate(candidateId);
export const listMergeHistory = (limit = 100) =>
  getBinding().ListMergeHistory(limit);
export const revertMerge = (historyId: number) =>
  getBinding().RevertMerge(historyId);
export const listLocalBackups = () => getBinding().ListLocalBackups();
export const selectBackupSavePath = (kind: "full" | "database" | "settings") =>
  getBinding().SelectBackupSavePath(kind);
export const selectBackupOpenPath = (kind: "full" | "database" | "settings") =>
  getBinding().SelectBackupOpenPath(kind);
export const exportFullBackup = (outputPath: string) =>
  getBinding().ExportFullBackup(outputPath);
export const importFullBackup = (zipPath: string) =>
  getBinding().ImportFullBackup(zipPath);
export const backupDatabase = (outputPath: string) =>
  getBinding().BackupDatabase(outputPath);
export const restoreDatabase = (sourcePath: string) =>
  getBinding().RestoreDatabase(sourcePath);
export const exportSettings = (outputPath: string) =>
  getBinding().ExportSettings(outputPath);
export const importSettings = (sourcePath: string) =>
  getBinding().ImportSettings(sourcePath);
export const deleteAllData = (req: DeleteDataRequest) =>
  getBinding().DeleteAllData(req);
export const listLogs = (query: LogQuery) => getBinding().ListLogs(query);
export const getLogFilterOptions = () => getBinding().GetLogFilterOptions();
export const getProductRetryHistory = (productId: number, limit = 50) =>
  getBinding().GetProductRetryHistory(productId, limit);
export const selectLogExportPath = (format: "csv" | "jsonl") =>
  getBinding().SelectLogExportPath(format);
export const exportLogs = (req: LogExportRequest) => getBinding().ExportLogs(req);
export const listErrors = (query: ErrorQuery) => getBinding().ListErrors(query);
export const getErrorSummary = () => getBinding().GetErrorSummary();
export const retryErrorItems = (errorIds: number[]) =>
  getBinding().RetryErrorItems(errorIds);
export const retryAllOpenErrors = () => getBinding().RetryAllOpenErrors();
export const removeErrorsFromQueue = (errorIds: number[]) =>
  getBinding().RemoveErrorsFromQueue(errorIds);
export const resolveErrorItems = (errorIds: number[]) =>
  getBinding().ResolveErrorItems(errorIds);
export const selectErrorExportPath = (format: "xlsx" | "csv") =>
  getBinding().SelectErrorExportPath(format);
export const exportErrors = (req: ErrorExportRequest) =>
  getBinding().ExportErrors(req);
export const getProcessingSettings = () => getBinding().GetProcessingSettings();
export const saveProcessingSettings = (cfg: ProcessingSettings) =>
  getBinding().SaveProcessingSettings(cfg);
export const getJobRecoveryReport = () => getBinding().GetJobRecoveryReport();
export const previewJob = (req: CreateJobRequest) => getBinding().PreviewJob(req);
export const startJob = (req: CreateJobRequest) => getBinding().StartJob(req);
export const listJobs = (limit = 50) => getBinding().ListJobs(limit);
export const listJobItems = (
  jobId: number,
  status: string,
  page: number,
  pageSize: number
) => getBinding().ListJobItems(jobId, status, page, pageSize);
export const pauseJob = (jobId: number) => getBinding().PauseJob(jobId);
export const resumeJob = (jobId: number) => getBinding().ResumeJob(jobId);
export const cancelJob = (jobId: number) => getBinding().CancelJob(jobId);
export const retryFailedJobItems = (jobId: number) =>
  getBinding().RetryFailedJobItems(jobId);