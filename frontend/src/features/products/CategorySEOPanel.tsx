import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import { type CategoryWithCount } from "../../lib/bridge";
import {
  addManualCategoryKeyword,
  analyzeAllCategoriesSEO,
  analyzeCategorySEOWithOptions,
  applyAITaxonomyActions,
  buildAITaxonomyAdvisorPrompt,
  clearAITaxonomyPlan,
  clearStoreSiteURLs,
  fetchCategorySERPFromAPI,
  generateCategoryContentBrief,
  getCachedAllCategoriesSEO,
  getLatestAITaxonomyPlan,
  getLatestCategorySEO,
  importSERPFile,
  importStoreURLsFile,
  listCategoryContentBriefs,
  listStoreSiteURLs,
  mergeCategoryInto,
  parseAITaxonomyAdvisorResponse,
  runAITaxonomyAdvisor,
  selectSERPFile,
  selectStoreURLsFile,
  setCategoryKeywordExcluded,
  type AITaxonomyApplyAction,
  type AITaxonomyPlanResult,
  type AITaxonomySuggestionItem,
  type AllCategoriesSEOResult,
  type CategoryContentBrief,
  type CategorySEOAnalysisResult,
  type CategorySEORankingItem,
  type StoreSiteURLsResponse,
  type TaxonomyDecisionType,
} from "../../lib/categorySeoBridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber, formatYearMonth } from "../../utils/format";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import { EChartBox } from "../../components/charts/EChartBox";
import { CategorySEOWeightsPanel } from "../settings/CategorySEOWeightsPanel";

interface CategorySEOPanelProps {
  categories: CategoryWithCount[];
  initialCategoryId?: number | null;
  onCategoriesChanged?: () => void;
}

function scoreTone(score: number | null): BadgeTone {
  if (score === null) return "neutral";
  if (score >= 70) return "success";
  if (score >= 45) return "warning";
  return "danger";
}

function dataLevelBadge(level: CategorySEOAnalysisResult["dataLevel"]): {
  label: string;
  tone: BadgeTone;
} {
  switch (level) {
    case "sufficient":
      return { label: "پوشش داده کامل", tone: "success" };
    case "partial":
      return { label: "پوشش داده جزئی", tone: "warning" };
    default:
      return { label: "داده ناکافی", tone: "neutral" };
  }
}

function decisionBadgeTone(decision: TaxonomyDecisionType): BadgeTone {
  switch (decision) {
    case "core_launch":
      return "success";
    case "subcategory_launch":
      return "info";
    case "merge_candidate":
      return "danger";
    case "filter_or_tag":
      return "warning";
    default:
      return "neutral";
  }
}

export function CategorySEOPanel({
  categories,
  initialCategoryId = null,
  onCategoriesChanged,
}: CategorySEOPanelProps) {
  const { numeralStyle, calendarMode, theme, addToast } = useUI();

  const selectableCats = useMemo(
    () => categories.filter((c) => c.status !== "inactive"),
    [categories]
  );

  // "all" یعنی نمای کلی رتبه‌بندی و چیدمان اولیه همه دسته‌بندی‌ها
  const [scope, setScope] = useState<"all" | number>(
    initialCategoryId && selectableCats.some((c) => c.id === initialCategoryId)
      ? initialCategoryId
      : "all"
  );

  // تنظیمات استعلام Google Ads (هماهنگ با تنظیمات محصولات)
  const [fetchFromGoogleAds, setFetchFromGoogleAds] = useState(true);
  const [geoScope, setGeoScope] = useState<"Global-All" | "Global-FA">("Global-All");
  const [showWeightsPanel, setShowWeightsPanel] = useState(false);

  // داده‌های نمای «کلیه دسته‌ها»
  const [allRanking, setAllRanking] = useState<AllCategoriesSEOResult | null>(null);
  const [mergeTargetsBySource, setMergeTargetsBySource] = useState<Record<number, number>>({});
  const [confirmMerge, setConfirmMerge] = useState<{
    source: CategorySEORankingItem;
    targetId: number;
    targetName: string;
  } | null>(null);

  // مشاور هوشمند چیدمان اولیه سایت با AI (دستی پرامپت + API + ذخیره دائمی در دیتابیس)
  const [showAIAdvisor, setShowAIAdvisor] = useState(false);
  const [aiAdvisorPrompt, setAiAdvisorPrompt] = useState("");
  const [aiAdvisorRawInput, setAiAdvisorRawInput] = useState("");
  const [aiPlan, setAiPlan] = useState<AITaxonomyPlanResult | null>(null);
  const [aiTargetOverrides, setAiTargetOverrides] = useState<Record<number, number>>({});
  const [selectedAISuggestionIds, setSelectedAISuggestionIds] = useState<number[]>([]);
  const [confirmBulkAIApply, setConfirmBulkAIApply] = useState(false);
  const [isBusyAIAdvisor, setIsBusyAIAdvisor] = useState(false);

  // داده‌های نمای جزئیات یک دسته‌بندی
  const [analysis, setAnalysis] = useState<CategorySEOAnalysisResult | null>(null);
  const [briefs, setBriefs] = useState<CategoryContentBrief[]>([]);
  const [activeBrief, setActiveBrief] = useState<CategoryContentBrief | null>(null);
  const [storeURLs, setStoreURLs] = useState<StoreSiteURLsResponse>({ total: 0, items: [] });
  const [replaceURLsOnImport, setReplaceURLsOnImport] = useState(true);

  const [isAnalyzing, setIsAnalyzing] = useState(false);
  const [isBusyAux, setIsBusyAux] = useState(false);
  const [useAIForBrief, setUseAIForBrief] = useState(false);
  const [manualKwTerm, setManualKwTerm] = useState("");
  const [manualKwRole, setManualKwRole] = useState("secondary");

  useEffect(() => {
    if (initialCategoryId && selectableCats.some((c) => c.id === initialCategoryId)) {
      setScope(initialCategoryId);
    }
  }, [initialCategoryId, selectableCats]);

  const loadStoreURLs = useCallback(async () => {
    try {
      const res = await listStoreSiteURLs(100);
      setStoreURLs(res);
    } catch {
      // بی‌سروصدا
    }
  }, []);

  const loadCachedAllRanking = useCallback(async () => {
    try {
      const cached = await getCachedAllCategoriesSEO();
      setAllRanking(cached);
      const defaults: Record<number, number> = {};
      for (const it of cached.items) {
        if (it.suggestedMergeTargetId) {
          defaults[it.categoryId] = it.suggestedMergeTargetId;
        }
      }
      setMergeTargetsBySource((prev) => ({ ...defaults, ...prev }));
    } catch {
      // بی‌سروصدا
    }
  }, []);

  const loadCategoryData = useCallback(async (catId: number) => {
    try {
      const [latest, savedBriefs] = await Promise.all([
        getLatestCategorySEO(catId),
        listCategoryContentBriefs(catId, 20),
      ]);
      setAnalysis(latest);
      setBriefs(savedBriefs);
      setActiveBrief(savedBriefs[0] ?? null);
    } catch {
      setAnalysis(null);
      setBriefs([]);
      setActiveBrief(null);
    }
  }, []);

  const hydrateAIPlanState = useCallback(
    (plan: AITaxonomyPlanResult | null, autoSelectPending = true) => {
      setAiPlan(plan);
      if (!plan || plan.suggestions.length === 0) {
        setSelectedAISuggestionIds([]);
        return;
      }
      setShowAIAdvisor(true);
      const nextOverrides: Record<number, number> = {};
      const pendingActionable: number[] = [];
      for (const sg of plan.suggestions) {
        if (sg.targetId && sg.targetId > 0) {
          nextOverrides[sg.categoryId] = sg.targetId;
        }
        if (
          !sg.applied &&
          (sg.action === "keep_main" || (sg.targetId !== null && sg.targetId > 0))
        ) {
          pendingActionable.push(sg.categoryId);
        }
      }
      setAiTargetOverrides((prev) => ({ ...nextOverrides, ...prev }));
      if (autoSelectPending) {
        setSelectedAISuggestionIds(pendingActionable);
      } else {
        setSelectedAISuggestionIds((prev) =>
          prev.filter((id) => {
            const row = plan.suggestions.find((s) => s.categoryId === id);
            return Boolean(row && !row.applied);
          })
        );
      }
    },
    []
  );

  const loadSavedAITaxonomyPlan = useCallback(
    async (autoSelectPending = true) => {
      try {
        const saved = await getLatestAITaxonomyPlan();
        if (saved && saved.suggestions.length > 0) {
          hydrateAIPlanState(saved, autoSelectPending);
        }
      } catch {
        // بی‌سروصدا
      }
    },
    [hydrateAIPlanState]
  );

  useEffect(() => {
    loadStoreURLs();
    loadCachedAllRanking();
    loadSavedAITaxonomyPlan(true);
  }, [loadCachedAllRanking, loadSavedAITaxonomyPlan, loadStoreURLs]);

  useEffect(() => {
    if (scope !== "all") {
      loadCategoryData(scope);
    }
  }, [loadCategoryData, scope]);

  const currentFetchOptions = useMemo(
    () => ({
      fetchFromGoogleAds,
      geoScope,
      cacheTtlHours: 168,
    }),
    [fetchFromGoogleAds, geoScope]
  );

  const handleRunAnalysis = async () => {
    setIsAnalyzing(true);
    try {
      if (scope === "all") {
        const res = await analyzeAllCategoriesSEO(currentFetchOptions);
        setAllRanking(res);
        const nextTargets: Record<number, number> = {};
        for (const it of res.items) {
          if (it.suggestedMergeTargetId) {
            nextTargets[it.categoryId] = it.suggestedMergeTargetId;
          }
        }
        setMergeTargetsBySource((prev) => ({ ...nextTargets, ...prev }));

        addToast({
          title: `تحلیل سئوی ${formatNumber(res.analyzedCategories, numeralStyle)} دسته‌بندی تکمیل شد`,
          description:
            res.googleAdsWarning ||
            `${formatNumber(res.googleAdsFetchedKeywords, numeralStyle)} کلیدواژه جدید از Google Ads دریافت شد (${formatNumber(res.googleAdsCachedKeywords, numeralStyle)} از کش) • ${formatNumber(res.coreLaunchCount, numeralStyle)} دسته اصلی راه‌اندازی.`,
          tone: res.googleAdsWarning ? "warning" : "success",
        });
      } else {
        const res = await analyzeCategorySEOWithOptions(scope, currentFetchOptions);
        setAnalysis(res);
        await loadCachedAllRanking();
        addToast({
          title:
            res.seoScore !== null
              ? `تحلیل سئو انجام شد — امتیاز: ${formatNumber(res.seoScore, numeralStyle)} از ۱۰۰`
              : "کلیدواژه‌ها بررسی شدند (برای این عنوان جستجوی ماهانه‌ای ثبت نشد)",
          description: res.summaryText,
          tone: res.seoScore !== null ? "success" : "warning",
        });
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای تحلیل سئوی دسته‌بندی‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsAnalyzing(false);
    }
  };

  const resolveAISuggestionTargetId = useCallback(
    (sg: AITaxonomySuggestionItem): number | null => {
      const override = aiTargetOverrides[sg.categoryId];
      if (override !== undefined) {
        return override > 0 ? override : null;
      }
      return sg.targetId && sg.targetId > 0 ? sg.targetId : null;
    },
    [aiTargetOverrides]
  );

  const isAISuggestionActionable = useCallback(
    (sg: AITaxonomySuggestionItem): boolean => {
      if (sg.applied) return false;
      if (sg.action === "keep_main") return true;
      const tid = resolveAISuggestionTargetId(sg);
      return tid !== null && tid > 0 && tid !== sg.categoryId;
    },
    [resolveAISuggestionTargetId]
  );

  const actionableAISuggestions = useMemo(
    () => (aiPlan ? aiPlan.suggestions.filter((sg) => isAISuggestionActionable(sg)) : []),
    [aiPlan, isAISuggestionActionable]
  );

  const selectedActionableSuggestions = useMemo(
    () =>
      actionableAISuggestions.filter((sg) =>
        selectedAISuggestionIds.includes(sg.categoryId)
      ),
    [actionableAISuggestions, selectedAISuggestionIds]
  );

  const handleConfirmMergeCategory = async () => {
    if (!confirmMerge) return;
    setIsBusyAux(true);
    try {
      const res = await mergeCategoryInto({
        sourceCategoryId: confirmMerge.source.categoryId,
        targetCategoryId: confirmMerge.targetId,
        deleteSource: true,
      });
      addToast({ title: res.message, tone: "success" });
      setConfirmMerge(null);
      onCategoriesChanged?.();
      await Promise.all([loadCachedAllRanking(), loadSavedAITaxonomyPlan(false)]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در ادغام دسته‌بندی‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAux(false);
    }
  };

  const handleCopyAITaxonomyPrompt = async () => {
    setIsBusyAIAdvisor(true);
    try {
      const prompt = await buildAITaxonomyAdvisorPrompt();
      setAiAdvisorPrompt(prompt);
      setShowAIAdvisor(true);
      await navigator.clipboard.writeText(prompt);
      addToast({
        title: "پرامپت مشاوره چیدمان اولیه دسته‌بندی‌های سایت کپی شد",
        description: "آن را به هوش مصنوعی بدهید و پاسخ JSON را در کادر پایین جای‌گذاری کنید.",
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در آماده‌سازی پرامپت چیدمان",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAIAdvisor(false);
    }
  };

  const handleParseAITaxonomyManual = async () => {
    if (!aiAdvisorRawInput.trim()) return;
    setIsBusyAIAdvisor(true);
    try {
      const parsed = await parseAITaxonomyAdvisorResponse(aiAdvisorRawInput);
      setAiTargetOverrides({});
      hydrateAIPlanState(parsed, true);
      setAiAdvisorPrompt("");
      setAiAdvisorRawInput("");
      addToast({
        title: `${formatNumber(parsed.suggestions.length, numeralStyle)} پیشنهاد چیدمان تحلیل و در دیتابیس ذخیره شد`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن پاسخ چیدمان AI",
        description: err instanceof Error ? err.message : "فرمت JSON معتبر نیست",
        tone: "error",
      });
    } finally {
      setIsBusyAIAdvisor(false);
    }
  };

  const handleRunAITaxonomyAPI = async () => {
    setIsBusyAIAdvisor(true);
    try {
      const res = await runAITaxonomyAdvisor();
      setAiTargetOverrides({});
      hydrateAIPlanState(res, true);
      addToast({
        title: "پیشنهاد چیدمان اولیه سایت با AI API تولید و ذخیره شد",
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای مشاوره چیدمان با API",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "warning",
      });
    } finally {
      setIsBusyAIAdvisor(false);
    }
  };

  const handleApplySingleAISuggestion = async (sg: AITaxonomySuggestionItem) => {
    const targetId = resolveAISuggestionTargetId(sg);
    if (sg.action === "merge_into") {
      if (!targetId) return;
      const targetCat = selectableCats.find((c) => c.id === targetId);
      const rankingRow = allRanking?.items.find((r) => r.categoryId === sg.categoryId);
      const catMeta = categories.find((c) => c.id === sg.categoryId);
      const sourceInfo: CategorySEORankingItem = rankingRow ?? {
        rank: 0,
        categoryId: sg.categoryId,
        categoryName: sg.categoryName,
        parentName: "",
        status: catMeta?.status ?? "confirmed",
        activeProductsCount: catMeta?.productCount ?? 0,
        seoScore: null,
        dataLevel: "insufficient",
        coveragePct: 0,
        totalKeywords: 0,
        keywordsWithData: 0,
        totalMonthlyVolume: null,
        growthPct: null,
        avgAdCompetitionIndex: null,
        organicDifficultyScore: null,
        clustersCount: 0,
        matchedStoreUrlsCount: 0,
        taxonomyDecision: "merge_candidate",
        taxonomyDecisionLabelFa: "ادغام در دسته مقصد",
        decisionReason: sg.reason,
        suggestedMergeTargetId: targetId,
        suggestedMergeTargetName: targetCat?.name ?? sg.targetCategory,
      };
      setConfirmMerge({
        source: sourceInfo,
        targetId,
        targetName: targetCat?.name ?? sg.targetCategory,
      });
      return;
    }

    setIsBusyAIAdvisor(true);
    try {
      const res = await applyAITaxonomyActions([
        {
          categoryId: sg.categoryId,
          action: sg.action,
          targetId: sg.action === "make_subcategory" ? targetId : null,
        },
      ]);
      if (res.updatedPlan) {
        hydrateAIPlanState(res.updatedPlan, false);
      } else {
        await loadSavedAITaxonomyPlan(false);
      }
      addToast({
        title: res.message,
        description: res.errors?.length ? res.errors.join(" | ") : undefined,
        tone: res.errors?.length ? "warning" : "success",
      });
      onCategoriesChanged?.();
      await loadCachedAllRanking();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اعمال پیشنهاد چیدمان",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAIAdvisor(false);
    }
  };

  const handleConfirmBulkApplyAI = async () => {
    setConfirmBulkAIApply(false);
    if (selectedActionableSuggestions.length === 0) return;

    const actions: AITaxonomyApplyAction[] = selectedActionableSuggestions.map((sg) => ({
      categoryId: sg.categoryId,
      action: sg.action,
      targetId: sg.action === "keep_main" ? null : resolveAISuggestionTargetId(sg),
    }));

    setIsBusyAIAdvisor(true);
    try {
      const res = await applyAITaxonomyActions(actions);
      if (res.updatedPlan) {
        hydrateAIPlanState(res.updatedPlan, true);
      } else {
        await loadSavedAITaxonomyPlan(true);
      }
      addToast({
        title: res.message,
        description: res.errors?.length ? res.errors.join(" | ") : undefined,
        tone: res.errors?.length ? "warning" : "success",
      });
      onCategoriesChanged?.();
      await loadCachedAllRanking();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اعمال گروهی پیشنهادهای چیدمان",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAIAdvisor(false);
    }
  };

  const handleClearAITaxonomyPlan = async () => {
    setIsBusyAIAdvisor(true);
    try {
      await clearAITaxonomyPlan();
      setAiPlan(null);
      setSelectedAISuggestionIds([]);
      setAiTargetOverrides({});
      setAiAdvisorRawInput("");
      setAiAdvisorPrompt("");
      setShowAIAdvisor(false);
      addToast({
        title: "لیست پیشنهادهای چیدمان پاک شد",
        tone: "info",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در پاک‌سازی پیشنهادهای چیدمان",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAIAdvisor(false);
    }
  };

  const handleImportStoreURLs = async () => {
    setIsBusyAux(true);
    try {
      const path = await selectStoreURLsFile();
      if (!path) return;
      const res = await importStoreURLsFile(path, replaceURLsOnImport);
      addToast({ title: res.message, tone: "success" });
      await loadStoreURLs();
      if (scope !== "all") {
        const refreshed = await analyzeCategorySEOWithOptions(scope, {
          ...currentFetchOptions,
          fetchFromGoogleAds: false,
        });
        setAnalysis(refreshed);
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در ورود فایل URLهای سایت",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAux(false);
    }
  };

  const handleClearStoreURLs = async () => {
    setIsBusyAux(true);
    try {
      const removed = await clearStoreSiteURLs();
      addToast({
        title: `${formatNumber(removed, numeralStyle)} آدرس ذخیره‌شده سایت پاک شد`,
        tone: "warning",
      });
      await loadStoreURLs();
    } catch (err: unknown) {
      addToast({
        title: "خطا در پاک‌سازی URLهای سایت",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAux(false);
    }
  };

  const handleImportSERPFile = async () => {
    setIsBusyAux(true);
    try {
      const path = await selectSERPFile();
      if (!path) return;
      const res = await importSERPFile(path);
      addToast({ title: res.message, tone: "success" });
      if (scope !== "all") {
        const refreshed = await analyzeCategorySEOWithOptions(scope, {
          ...currentFetchOptions,
          fetchFromGoogleAds: false,
        });
        setAnalysis(refreshed);
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در ورود فایل دستی SERP",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAux(false);
    }
  };

  const handleFetchSERPAPI = async () => {
    if (scope === "all") return;
    setIsBusyAux(true);
    try {
      const res = await fetchCategorySERPFromAPI(scope, 5);
      addToast({ title: res.message, tone: "success" });
      const refreshed = await analyzeCategorySEOWithOptions(scope, {
        ...currentFetchOptions,
        fetchFromGoogleAds: false,
      });
      setAnalysis(refreshed);
    } catch (err: unknown) {
      addToast({
        title: "استعلام SERP API انجام نشد",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "warning",
      });
    } finally {
      setIsBusyAux(false);
    }
  };

  const handleAddManualKeyword = async (e: React.FormEvent) => {
    e.preventDefault();
    if (scope === "all" || !manualKwTerm.trim()) return;
    setIsBusyAux(true);
    try {
      await addManualCategoryKeyword(scope, manualKwTerm.trim(), manualKwRole);
      setManualKwTerm("");
      addToast({ title: "کلیدواژه به جدول مشترک و این دسته‌بندی اضافه شد", tone: "success" });
      const refreshed = await analyzeCategorySEOWithOptions(scope, currentFetchOptions);
      setAnalysis(refreshed);
    } catch (err: unknown) {
      addToast({
        title: "خطا در افزودن کلیدواژه دستی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAux(false);
    }
  };

  const handleToggleKeywordExcluded = async (keywordId: number, currentExcluded: boolean) => {
    if (scope === "all") return;
    try {
      await setCategoryKeywordExcluded(scope, keywordId, !currentExcluded);
      const refreshed = await analyzeCategorySEOWithOptions(scope, {
        ...currentFetchOptions,
        fetchFromGoogleAds: false,
      });
      setAnalysis(refreshed);
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر وضعیت کلیدواژه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleGenerateBrief = async (clusterName: string) => {
    if (scope === "all") return;
    setIsBusyAux(true);
    try {
      const brief = await generateCategoryContentBrief(scope, clusterName, useAIForBrief);
      setActiveBrief(brief);
      const updatedBriefs = await listCategoryContentBriefs(scope, 20);
      setBriefs(updatedBriefs);
      addToast({
        title: `بریف محتوای خوشه «${clusterName}» آماده و ذخیره شد`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در تولید بریف محتوا",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyAux(false);
    }
  };

  const handleCopyBrief = async () => {
    if (!activeBrief?.briefMarkdown) return;
    try {
      await navigator.clipboard.writeText(activeBrief.briefMarkdown);
      addToast({ title: "متن کامل بریف محتوا کپی شد", tone: "success" });
    } catch {
      addToast({ title: "کپی خودکار ناموفق بود", tone: "warning" });
    }
  };

  // --- نمودارها ---
  const isDark = theme === "dark";
  const axisColor = isDark ? "#94a3b8" : "#475569";
  const splitColor = isDark ? "#1e293b" : "#e2e8f0";

  // نمودار مقایسه برترین دسته‌بندی‌ها در نمای «کلیه دسته‌ها»
  const allCategoriesBarOption = useMemo<EChartsOption | null>(() => {
    const scored = (allRanking?.items ?? [])
      .filter((it) => it.seoScore !== null)
      .slice(0, 12);
    if (scored.length === 0) return null;
    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 16, right: 20, top: 18, bottom: 55, containLabel: true },
      xAxis: {
        type: "category",
        data: scored.map((s) => s.categoryName),
        axisLabel: { color: axisColor, fontSize: 10, rotate: 20 },
      },
      yAxis: {
        type: "value",
        min: 0,
        max: 100,
        name: "امتیاز سئو",
        nameTextStyle: { color: axisColor, fontSize: 10 },
        axisLabel: { color: axisColor, fontSize: 10 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          type: "bar",
          barMaxWidth: 30,
          itemStyle: { color: "#0d9488", borderRadius: [6, 6, 0, 0] },
          data: scored.map((s) => s.seoScore ?? 0),
        },
      ],
    };
  }, [allRanking?.items, axisColor, splitColor]);

  // ۵ نمودار ECharts سطح تک‌دسته
  const intentChartOption = useMemo<EChartsOption | null>(() => {
    const items = (analysis?.intentBreakdown ?? []).filter(
      (i) => i.totalVolume > 0 || i.keywordCount > 0
    );
    if (items.length === 0) return null;
    const useVol = items.some((i) => i.totalVolume > 0);
    return {
      tooltip: { trigger: "item" },
      legend: { bottom: 0, textStyle: { color: axisColor, fontSize: 11 } },
      series: [
        {
          type: "pie",
          radius: ["42%", "70%"],
          center: ["50%", "44%"],
          label: { color: axisColor, fontSize: 11 },
          data: items.map((i) => ({
            name: i.labelFa,
            value: useVol ? i.totalVolume : i.keywordCount,
          })),
        },
      ],
    };
  }, [analysis?.intentBreakdown, axisColor]);

  const clusterChartOption = useMemo<EChartsOption | null>(() => {
    const items = (analysis?.clusters ?? []).slice(0, 8);
    if (items.length === 0) return null;
    const useVol = items.some((c) => (c.totalMonthlyVolume ?? 0) > 0);
    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 16, right: 16, top: 18, bottom: 50, containLabel: true },
      xAxis: {
        type: "category",
        data: items.map((c) => c.clusterName),
        axisLabel: { color: axisColor, fontSize: 10, rotate: 18 },
      },
      yAxis: {
        type: "value",
        name: useVol ? "حجم جستجو" : "تعداد کلیدواژه",
        nameTextStyle: { color: axisColor, fontSize: 10 },
        axisLabel: { color: axisColor, fontSize: 10 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          type: "bar",
          barMaxWidth: 32,
          itemStyle: { color: "#0d9488", borderRadius: [6, 6, 0, 0] },
          data: items.map((c) => (useVol ? c.totalMonthlyVolume ?? 0 : c.keywordCount)),
        },
      ],
    };
  }, [analysis?.clusters, axisColor, splitColor]);

  const trendChartOption = useMemo<EChartsOption | null>(() => {
    const pts = analysis?.monthlyTrend ?? [];
    if (pts.length < 2) return null;
    return {
      tooltip: { trigger: "axis" },
      grid: { left: 16, right: 16, top: 20, bottom: 32, containLabel: true },
      xAxis: {
        type: "category",
        data: pts.map((p) => formatYearMonth(p.yearMonth, numeralStyle, calendarMode)),
        axisLabel: { color: axisColor, fontSize: 10 },
      },
      yAxis: {
        type: "value",
        axisLabel: { color: axisColor, fontSize: 10 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          name: "حجم ماهانه",
          type: "line",
          smooth: true,
          symbolSize: 6,
          itemStyle: { color: "#0284c7" },
          areaStyle: { color: "rgba(2, 132, 199, 0.14)" },
          data: pts.map((p) => p.totalVolume),
        },
      ],
    };
  }, [analysis?.monthlyTrend, axisColor, calendarMode, numeralStyle, splitColor]);

  const scatterChartOption = useMemo<EChartsOption | null>(() => {
    const pts = analysis?.opportunityScatter ?? [];
    if (pts.length < 2) return null;
    const xLabel = pts[0]?.metricAxisLabel || "رقابت / سختی";
    return {
      tooltip: {
        trigger: "item",
        formatter: (params: unknown) => {
          const p = params as { data?: [number, number, string] };
          if (!p.data) return "";
          return `${p.data[2]}<br/>حجم ماهانه: ${p.data[1]}<br/>${xLabel}: ${p.data[0]}`;
        },
      },
      grid: { left: 16, right: 20, top: 20, bottom: 36, containLabel: true },
      xAxis: {
        type: "value",
        name: xLabel,
        min: 0,
        max: 100,
        nameLocation: "middle",
        nameGap: 24,
        nameTextStyle: { color: axisColor, fontSize: 10 },
        axisLabel: { color: axisColor, fontSize: 10 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        name: "حجم جستجو",
        nameTextStyle: { color: axisColor, fontSize: 10 },
        axisLabel: { color: axisColor, fontSize: 10 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          type: "scatter",
          symbolSize: 11,
          itemStyle: { color: "#14b8a6" },
          data: pts.map((p) => [p.competitionValue, p.monthlyVolume, p.term]),
        },
      ],
    };
  }, [analysis?.opportunityScatter, axisColor, splitColor]);

  const factorsChartOption = useMemo<EChartsOption | null>(() => {
    const avail = (analysis?.factors ?? []).filter(
      (f) => f.available && f.rawScore !== null
    );
    if (avail.length === 0) return null;
    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 16, right: 24, top: 12, bottom: 20, containLabel: true },
      xAxis: {
        type: "value",
        min: 0,
        max: 100,
        axisLabel: { color: axisColor, fontSize: 10 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "category",
        data: avail.map((f) => f.label),
        axisLabel: { color: axisColor, fontSize: 10 },
      },
      series: [
        {
          type: "bar",
          barMaxWidth: 20,
          itemStyle: { color: "#0f766e", borderRadius: [0, 6, 6, 0] },
          data: avail.map((f) => f.rawScore ?? 0),
        },
      ],
    };
  }, [analysis?.factors, axisColor, splitColor]);

  return (
    <div className="space-y-5 text-xs">
      {/* نوار کنترل اصلی: انتخاب دامنه (کلیه دسته‌ها یا تک‌دسته) + تنظیمات Google Ads + وزن‌های مستقل */}
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-bold">
              تحلیل سئو، اولویت‌بندی چیدمان اولیه سایت و نقشه محتوای دسته‌بندی‌ها
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              متصل به Google Ads API (مشابه بخش محصولات) با کش هوشمند • وزن‌های امتیازدهی کاملاً مستقل از محصولات
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <select
              value={scope === "all" ? "__all__" : String(scope)}
              onChange={(e) =>
                setScope(e.target.value === "__all__" ? "all" : Number(e.target.value))
              }
              className="px-3 py-2 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-semibold min-w-[260px]"
            >
              <option value="__all__">
                ★ کلیه دسته‌بندی‌ها — رتبه‌بندی و چیدمان اولیه سایت ({formatNumber(selectableCats.length, numeralStyle)} دسته)
              </option>
              {selectableCats.map((c) => (
                <option key={c.id} value={c.id}>
                  دسته: {c.name} ({formatNumber(c.productCount, numeralStyle)} محصول)
                </option>
              ))}
            </select>

            <button
              type="button"
              disabled={selectableCats.length === 0 || isAnalyzing}
              onClick={handleRunAnalysis}
              className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
            >
              {isAnalyzing
                ? "در حال استعلام از Google Ads و تحلیل..."
                : scope === "all"
                ? "اجرای تحلیل سئو روی کلیه دسته‌بندی‌ها"
                : "اجرا / بروزرسانی تحلیل سئوی این دسته"}
            </button>
          </div>
        </div>

        {/* تنظیمات دریافت خودکار Google Ads + دکمه وزن‌های سئو */}
        <div className="p-3.5 rounded-xl border border-teal-500/30 bg-teal-500/5 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-4">
            <label className="inline-flex items-center gap-2 font-semibold text-teal-900 dark:text-teal-200 cursor-pointer">
              <input
                type="checkbox"
                checked={fetchFromGoogleAds}
                onChange={(e) => setFetchFromGoogleAds(e.target.checked)}
              />
              <span>دریافت خودکار متریک از Google Ads API (با کش هوشمند ۷ روزه)</span>
            </label>

            {fetchFromGoogleAds && (
              <select
                value={geoScope}
                onChange={(e) => setGeoScope(e.target.value as "Global-All" | "Global-FA")}
                className="px-2.5 py-1.5 rounded-lg border border-teal-500/40 bg-white dark:bg-slate-900 text-[11px]"
              >
                <option value="Global-All">محدوده: Global-All (پیش‌فرض مشابه محصولات)</option>
                <option value="Global-FA">محدوده: Global-FA (فقط زبان فارسی)</option>
              </select>
            )}
          </div>

          <div className="flex items-center gap-2">
            {scope !== "all" && (
              <button
                type="button"
                onClick={() => setScope("all")}
                className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium"
              >
                بازگشت به رتبه‌بندی کلیه دسته‌ها
              </button>
            )}
            <button
              type="button"
              onClick={() => setShowWeightsPanel((v) => !v)}
              className="px-3 py-1.5 rounded-lg border border-teal-500/40 text-teal-800 dark:text-teal-200 bg-white/80 dark:bg-slate-900 hover:bg-teal-500/10 font-medium"
            >
              {showWeightsPanel ? "بستن تنظیمات وزن سئو" : "تنظیم وزن‌های سئوی دسته‌بندی"}
            </button>
          </div>
        </div>

        {showWeightsPanel && <CategorySEOWeightsPanel compact />}

        {/* دو کارت ابزار: ۱. ورود URLهای فعلی سایت | ۲. SERP (دستی یا API اختیاری) */}
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-3 pt-2 border-t border-slate-200 dark:border-slate-800">
          <div className="p-3.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 space-y-2">
            <div className="flex items-center justify-between gap-2">
              <span className="font-bold">صفحات فعلی سایت شما (اختیاری — Store URLs)</span>
              <StatusBadge
                label={`${formatNumber(storeURLs.total, numeralStyle)} صفحه ثبت‌شده`}
                tone={storeURLs.total > 0 ? "info" : "neutral"}
              />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <label className="inline-flex items-center gap-1.5 text-[11px] text-slate-600 dark:text-slate-400 cursor-pointer">
                <input
                  type="checkbox"
                  checked={replaceURLsOnImport}
                  onChange={(e) => setReplaceURLsOnImport(e.target.checked)}
                />
                <span>جایگزینی کامل لیست قبلی</span>
              </label>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={isBusyAux}
                  onClick={handleImportStoreURLs}
                  className="px-3 py-1.5 rounded-lg bg-sky-600 hover:bg-sky-700 text-white font-medium disabled:opacity-40"
                >
                  ایمپورت فایل URLها (CSV/Excel/XML)
                </button>
                {storeURLs.total > 0 && (
                  <button
                    type="button"
                    disabled={isBusyAux}
                    onClick={handleClearStoreURLs}
                    className="px-2.5 py-1.5 rounded-lg border border-rose-500/30 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
                  >
                    پاک‌سازی
                  </button>
                )}
              </div>
            </div>
          </div>

          <div className="p-3.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 space-y-2">
            <div className="flex items-center justify-between gap-2">
              <span className="font-bold">تحلیل نتایج صفحه اول گوگل (اختیاری — SERP)</span>
              <StatusBadge
                label="در نبود SERP بدون عددسازی جعلی حذف می‌شود"
                tone="neutral"
              />
            </div>
            <div className="flex flex-wrap items-center justify-end gap-2">
              <button
                type="button"
                disabled={isBusyAux}
                onClick={handleImportSERPFile}
                className="px-3 py-1.5 rounded-lg border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 hover:bg-teal-500/20 font-medium disabled:opacity-40"
              >
                ورود دستی فایل SERP (CSV/JSON)
              </button>
              {scope !== "all" && (
                <button
                  type="button"
                  disabled={isBusyAux}
                  onClick={handleFetchSERPAPI}
                  className="px-3 py-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-300 hover:bg-sky-500/20 font-medium disabled:opacity-40"
                >
                  دریافت SERP این دسته با API
                </button>
              )}
            </div>
          </div>
        </div>
      </section>

      {/* ==================== لایه ۱: نمای کلیه دسته‌بندی‌ها و چیدمان اولیه سایت ==================== */}
      {scope === "all" ? (
        <div className="space-y-5">
          {allRanking && (
            <>
              {allRanking.googleAdsWarning && (
                <div className="p-3.5 rounded-xl border border-amber-500/40 bg-amber-500/10 text-amber-900 dark:text-amber-200">
                  {allRanking.googleAdsWarning}
                </div>
              )}

              <section className="grid grid-cols-2 lg:grid-cols-5 gap-3">
                <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
                  <div className="text-slate-500">کل دسته‌بندی‌های فعال</div>
                  <div className="text-2xl font-bold mt-1">
                    {formatNumber(allRanking.analyzedCategories, numeralStyle)}
                  </div>
                </div>
                <div className="p-4 rounded-2xl border border-emerald-500/30 bg-emerald-500/5">
                  <div className="text-emerald-800 dark:text-emerald-300">
                    دسته‌های برنده راه‌اندازی سایت
                  </div>
                  <div className="text-2xl font-bold text-emerald-700 dark:text-emerald-300 mt-1">
                    {formatNumber(allRanking.coreLaunchCount, numeralStyle)}
                  </div>
                  <div className="text-[10px] text-slate-500 mt-0.5">دارای جستجو و محصول کافی</div>
                </div>
                <div className="p-4 rounded-2xl border border-rose-500/30 bg-rose-500/5">
                  <div className="text-rose-800 dark:text-rose-300">
                    کم‌تقاضا / کاندید ادغام
                  </div>
                  <div className="text-2xl font-bold text-rose-700 dark:text-rose-300 mt-1">
                    {formatNumber(allRanking.mergeCandidatesCount, numeralStyle)}
                  </div>
                  <div className="text-[10px] text-slate-500 mt-0.5">بهتر است در دسته قوی‌تر ادغام شوند</div>
                </div>
                <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
                  <div className="text-slate-500">دسته‌های دارای امتیاز</div>
                  <div className="text-2xl font-bold text-teal-600 dark:text-teal-400 mt-1">
                    {formatNumber(allRanking.scoredCategories, numeralStyle)}
                  </div>
                </div>
                <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
                  <div className="text-slate-500">استعلام Google Ads</div>
                  <div className="text-lg font-bold mt-1">
                    {formatNumber(allRanking.googleAdsFetchedKeywords, numeralStyle)} جدید
                  </div>
                  <div className="text-[10px] text-slate-500">
                    {formatNumber(allRanking.googleAdsCachedKeywords, numeralStyle)} مورد از کش
                  </div>
                </div>
              </section>

              {allCategoriesBarOption && (
                <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
                  <h4 className="font-bold mb-2">
                    مقایسه امتیاز سئوی برترین دسته‌بندی‌ها برای منوی اولیه سایت
                  </h4>
                  <EChartBox option={allCategoriesBarOption} height={240} />
                </section>
              )}

              {/* مشاور چیدمان اولیه سایت با AI (کپی پرامپت + API) */}
              <section className="rounded-2xl border border-sky-500/30 bg-white dark:bg-slate-900 p-4 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h4 className="font-bold">
                      مشاور هوشمند چیدمان منوی اولیه سایت (بر پایه امتیاز سئو + محصولات)
                    </h4>
                    <p className="text-[11px] text-slate-500">
                      پس از گرفتن امتیاز سئوی دسته‌ها از Google Ads، می‌توانید از هوش مصنوعی بخواهید دسته‌های اضافی را در دسته‌های قوی‌تر ادغام یا زیردسته کند.
                    </p>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={isBusyAIAdvisor}
                      onClick={handleCopyAITaxonomyPrompt}
                      className="px-3 py-1.5 rounded-xl border border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-300 hover:bg-sky-500/20 font-semibold"
                    >
                      کپی پرامپت چیدمان اولیه (دستی)
                    </button>
                    <button
                      type="button"
                      disabled={isBusyAIAdvisor}
                      onClick={handleRunAITaxonomyAPI}
                      className="px-3 py-1.5 rounded-xl bg-sky-600 hover:bg-sky-700 text-white font-semibold disabled:opacity-40"
                    >
                      پیشنهاد خودکار چیدمان با AI API
                    </button>
                  </div>
                </div>

                {showAIAdvisor && (
                  <div className="space-y-3 pt-2 border-t border-slate-200 dark:border-slate-800">
                    {aiAdvisorPrompt && (
                      <div className="space-y-2">
                        <textarea
                          rows={4}
                          dir="ltr"
                          value={aiAdvisorRawInput}
                          onChange={(e) => setAiAdvisorRawInput(e.target.value)}
                          placeholder="پاسخ JSON هوش مصنوعی برای چیدمان اولیه سایت را اینجا جای‌گذاری کنید..."
                          className="w-full p-2.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono text-[11px]"
                        />
                        <div className="flex justify-end">
                          <button
                            type="button"
                            disabled={isBusyAIAdvisor || !aiAdvisorRawInput.trim()}
                            onClick={handleParseAITaxonomyManual}
                            className="px-3.5 py-1.5 rounded-lg bg-teal-600 text-white font-medium disabled:opacity-40"
                          >
                            تحلیل پاسخ چیدمان AI
                          </button>
                        </div>
                      </div>
                    )}

                    {aiPlan && (
                      <div className="space-y-3">
                        {aiPlan.summary && (
                          <div className="p-3 rounded-xl bg-sky-500/10 text-sky-900 dark:text-sky-200 font-medium flex flex-wrap items-center justify-between gap-2">
                            <span>{aiPlan.summary}</span>
                            {aiPlan.savedAt && (
                              <span className="text-[10px] text-sky-700/80 dark:text-sky-300/80">
                                ذخیره‌شده در دیتابیس ({formatDateTime(aiPlan.savedAt, numeralStyle, calendarMode)})
                              </span>
                            )}
                          </div>
                        )}

                        <div className="flex flex-wrap items-center justify-between gap-2 p-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                          <div className="flex flex-wrap items-center gap-3">
                            <label className="inline-flex items-center gap-2 cursor-pointer font-medium">
                              <input
                                type="checkbox"
                                checked={
                                  actionableAISuggestions.length > 0 &&
                                  selectedActionableSuggestions.length ===
                                    actionableAISuggestions.length
                                }
                                disabled={actionableAISuggestions.length === 0 || isBusyAIAdvisor}
                                onChange={(e) => {
                                  if (e.target.checked) {
                                    setSelectedAISuggestionIds(
                                      actionableAISuggestions.map((s) => s.categoryId)
                                    );
                                  } else {
                                    setSelectedAISuggestionIds([]);
                                  }
                                }}
                                className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                              />
                              <span>
                                انتخاب همه پیشنهادهای آماده اعمال (
                                {formatNumber(actionableAISuggestions.length, numeralStyle)})
                              </span>
                            </label>
                            <StatusBadge
                              label={`${formatNumber(
                                aiPlan.suggestions.filter((s) => s.applied).length,
                                numeralStyle
                              )} از ${formatNumber(aiPlan.suggestions.length, numeralStyle)} اعمال‌شده`}
                              tone="success"
                            />
                          </div>

                          <div className="flex flex-wrap items-center gap-2">
                            <button
                              type="button"
                              disabled={
                                isBusyAIAdvisor || selectedActionableSuggestions.length === 0
                              }
                              onClick={() => setConfirmBulkAIApply(true)}
                              className="px-3.5 py-1.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
                            >
                              اعمال گروهی موارد انتخاب‌شده (
                              {formatNumber(selectedActionableSuggestions.length, numeralStyle)})
                            </button>
                            <button
                              type="button"
                              disabled={isBusyAIAdvisor}
                              onClick={handleClearAITaxonomyPlan}
                              className="px-2.5 py-1.5 rounded-xl border border-rose-500/40 text-rose-700 dark:text-rose-300 hover:bg-rose-500/10 text-[11px]"
                            >
                              پاک‌سازی لیست پیشنهادها
                            </button>
                          </div>
                        </div>

                        <div className="overflow-x-auto max-h-96 overflow-y-auto rounded-xl border border-slate-200 dark:border-slate-800">
                          <table className="w-full text-right border-collapse">
                            <thead className="sticky top-0 z-10 bg-slate-50 dark:bg-slate-950 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                              <tr>
                                <th className="px-3 py-2 w-9 text-center">انتخاب</th>
                                <th className="px-3 py-2">دسته‌بندی</th>
                                <th className="px-3 py-2">پیشنهاد AI</th>
                                <th className="px-3 py-2">دسته مقصد / مادر</th>
                                <th className="px-3 py-2">دلیل</th>
                                <th className="px-3 py-2">وضعیت / اعمال</th>
                              </tr>
                            </thead>
                            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                              {aiPlan.suggestions.map((sg) => {
                                const effectiveTargetId = resolveAISuggestionTargetId(sg);
                                const effectiveTargetCat = effectiveTargetId
                                  ? selectableCats.find((c) => c.id === effectiveTargetId)
                                  : undefined;
                                const actionable = isAISuggestionActionable(sg);
                                const isChecked =
                                  actionable && selectedAISuggestionIds.includes(sg.categoryId);
                                const needsTargetPicker =
                                  !sg.applied &&
                                  (sg.action === "merge_into" || sg.action === "make_subcategory");

                                return (
                                  <tr
                                    key={sg.categoryId}
                                    className={
                                      sg.applied
                                        ? "bg-emerald-500/5 text-slate-500"
                                        : "hover:bg-slate-50 dark:hover:bg-slate-800/40"
                                    }
                                  >
                                    <td className="px-3 py-2 text-center">
                                      <input
                                        type="checkbox"
                                        checked={isChecked}
                                        disabled={!actionable || isBusyAIAdvisor}
                                        onChange={(e) => {
                                          if (e.target.checked) {
                                            setSelectedAISuggestionIds((prev) =>
                                              prev.includes(sg.categoryId)
                                                ? prev
                                                : [...prev, sg.categoryId]
                                            );
                                          } else {
                                            setSelectedAISuggestionIds((prev) =>
                                              prev.filter((id) => id !== sg.categoryId)
                                            );
                                          }
                                        }}
                                        className="rounded border-slate-300 text-teal-600 focus:ring-teal-500 disabled:opacity-30"
                                      />
                                    </td>
                                    <td className="px-3 py-2 font-medium">{sg.categoryName}</td>
                                    <td className="px-3 py-2">
                                      <StatusBadge
                                        label={
                                          sg.action === "keep_main"
                                            ? "نگهداشت دسته اصلی"
                                            : sg.action === "make_subcategory"
                                            ? "تبدیل به زیردسته"
                                            : "ادغام در دسته مقصد"
                                        }
                                        tone={
                                          sg.action === "keep_main"
                                            ? "success"
                                            : sg.action === "make_subcategory"
                                            ? "info"
                                            : "warning"
                                        }
                                      />
                                    </td>
                                    <td className="px-3 py-2">
                                      {needsTargetPicker ? (
                                        <div className="space-y-1">
                                          <select
                                            value={effectiveTargetId ?? ""}
                                            onChange={(e) => {
                                              const val = Number(e.target.value) || 0;
                                              setAiTargetOverrides((prev) => ({
                                                ...prev,
                                                [sg.categoryId]: val,
                                              }));
                                              if (val > 0) {
                                                setSelectedAISuggestionIds((prev) =>
                                                  prev.includes(sg.categoryId)
                                                    ? prev
                                                    : [...prev, sg.categoryId]
                                                );
                                              } else {
                                                setSelectedAISuggestionIds((prev) =>
                                                  prev.filter((id) => id !== sg.categoryId)
                                                );
                                              }
                                            }}
                                            className="px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-[11px] max-w-[180px]"
                                          >
                                            <option value="">انتخاب دسته مقصد/مادر...</option>
                                            {selectableCats
                                              .filter((c) => c.id !== sg.categoryId)
                                              .map((c) => (
                                                <option key={c.id} value={c.id}>
                                                  {c.name}
                                                </option>
                                              ))}
                                          </select>
                                          {!effectiveTargetId && sg.targetCategory && (
                                            <div className="text-[10px] text-amber-600 dark:text-amber-400">
                                              پیشنهاد AI: «{sg.targetCategory}»
                                            </div>
                                          )}
                                        </div>
                                      ) : (
                                        <span>{sg.targetCategory || "—"}</span>
                                      )}
                                    </td>
                                    <td className="px-3 py-2 text-slate-500">{sg.reason}</td>
                                    <td className="px-3 py-2 whitespace-nowrap">
                                      {sg.applied ? (
                                        <div className="space-y-0.5">
                                          <StatusBadge label="اعمال‌شده" tone="success" dot />
                                          {sg.statusNote && (
                                            <div className="text-[10px] text-slate-400">
                                              {sg.statusNote}
                                            </div>
                                          )}
                                        </div>
                                      ) : sg.action === "merge_into" ? (
                                        <button
                                          type="button"
                                          disabled={!actionable || isBusyAIAdvisor}
                                          onClick={() => handleApplySingleAISuggestion(sg)}
                                          className="px-2.5 py-1 rounded-lg bg-amber-600 hover:bg-amber-700 text-white text-[11px] disabled:opacity-40"
                                        >
                                          ادغام در «
                                          {effectiveTargetCat?.name ?? sg.targetCategory ?? "..."}»
                                        </button>
                                      ) : sg.action === "make_subcategory" ? (
                                        <button
                                          type="button"
                                          disabled={!actionable || isBusyAIAdvisor}
                                          onClick={() => handleApplySingleAISuggestion(sg)}
                                          className="px-2.5 py-1 rounded-lg border border-sky-500/40 text-sky-700 dark:text-sky-300 hover:bg-sky-500/10 text-[11px] disabled:opacity-40"
                                        >
                                          تنظیم زیردسته
                                        </button>
                                      ) : (
                                        <button
                                          type="button"
                                          disabled={!actionable || isBusyAIAdvisor}
                                          onClick={() => handleApplySingleAISuggestion(sg)}
                                          className="px-2.5 py-1 rounded-lg border border-emerald-500/40 text-emerald-700 dark:text-emerald-300 hover:bg-emerald-500/10 text-[11px] disabled:opacity-40"
                                        >
                                          تثبیت دسته اصلی
                                        </button>
                                      )}
                                    </td>
                                  </tr>
                                );
                              })}
                            </tbody>
                          </table>
                        </div>
                      </div>
                    )}
                  </div>
                )}
              </section>

              {/* جدول رتبه‌بندی کلیه دسته‌بندی‌ها و تصمیم لایه ۱ (معماری سایت + ادغام) */}
              <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
                <div className="px-4 py-3 bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <span className="font-bold">
                      لایه ۱ — رتبه‌بندی کلیه دسته‌بندی‌ها و تصمیم ساختار اولیه سایت
                    </span>
                    <p className="text-[11px] text-slate-500 mt-0.5">
                      دسته‌های ردیف‌های بالا بهترین گزینه‌ها برای منوی اصلی سایت هستند؛ دسته‌های کم‌امتیاز را می‌توانید با حفظ تمام محصولاتشان در یک دسته قوی‌تر ادغام کنید.
                    </p>
                  </div>
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-right border-collapse">
                    <thead className="bg-slate-50/70 dark:bg-slate-950/40 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                      <tr>
                        <th className="px-3 py-2.5">رتبه</th>
                        <th className="px-4 py-2.5">دسته‌بندی</th>
                        <th className="px-3 py-2.5">محصولات</th>
                        <th className="px-3 py-2.5">حجم جستجوی ماهانه</th>
                        <th className="px-3 py-2.5">امتیاز سئو</th>
                        <th className="px-4 py-2.5">تصمیم پیشنهادی راه‌اندازی سایت</th>
                        <th className="px-4 py-2.5">ادغام محصولات در دسته قوی‌تر</th>
                        <th className="px-3 py-2.5">نقشه محتوا</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                      {allRanking.items.length === 0 ? (
                        <tr>
                          <td colSpan={8} className="px-6 py-10 text-center text-slate-500">
                            هنوز دسته‌بندی فعالی ثبت نشده است.
                          </td>
                        </tr>
                      ) : (
                        allRanking.items.map((it) => {
                          const targetId =
                            mergeTargetsBySource[it.categoryId] ??
                            it.suggestedMergeTargetId ??
                            0;
                          const targetCat = selectableCats.find((c) => c.id === targetId);
                          return (
                            <tr
                              key={it.categoryId}
                              className="hover:bg-slate-50 dark:hover:bg-slate-800/40"
                            >
                              <td className="px-3 py-2.5 font-mono text-slate-500">
                                #{formatNumber(it.rank, numeralStyle)}
                              </td>
                              <td className="px-4 py-2.5">
                                <div className="font-semibold">{it.categoryName}</div>
                                {it.parentName && (
                                  <div className="text-[10px] text-slate-400">
                                    زیرمجموعه: {it.parentName}
                                  </div>
                                )}
                              </td>
                              <td className="px-3 py-2.5 font-semibold">
                                {formatNumber(it.activeProductsCount, numeralStyle)}
                              </td>
                              <td className="px-3 py-2.5 font-semibold">
                                {it.totalMonthlyVolume !== null
                                  ? `${formatNumber(it.totalMonthlyVolume, numeralStyle)} / ماه`
                                  : "—"}
                              </td>
                              <td className="px-3 py-2.5">
                                <StatusBadge
                                  label={
                                    it.seoScore !== null
                                      ? `${formatNumber(it.seoScore, numeralStyle)} / ۱۰۰`
                                      : "بدون امتیاز"
                                  }
                                  tone={scoreTone(it.seoScore)}
                                  dot
                                />
                              </td>
                              <td className="px-4 py-2.5 max-w-[260px]">
                                <StatusBadge
                                  label={it.taxonomyDecisionLabelFa}
                                  tone={decisionBadgeTone(it.taxonomyDecision)}
                                />
                                <div className="text-[10px] text-slate-500 mt-1 leading-4">
                                  {it.decisionReason}
                                </div>
                              </td>
                              <td className="px-4 py-2.5">
                                <div className="flex items-center gap-1.5">
                                  <select
                                    value={targetId || ""}
                                    onChange={(e) =>
                                      setMergeTargetsBySource((prev) => ({
                                        ...prev,
                                        [it.categoryId]: Number(e.target.value),
                                      }))
                                    }
                                    className="px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-[11px] max-w-[165px]"
                                  >
                                    <option value="">انتخاب دسته مقصد...</option>
                                    {selectableCats
                                      .filter((c) => c.id !== it.categoryId)
                                      .map((c) => (
                                        <option key={c.id} value={c.id}>
                                          {c.name}
                                        </option>
                                      ))}
                                  </select>
                                  <button
                                    type="button"
                                    disabled={!targetCat || isBusyAux}
                                    onClick={() =>
                                      targetCat &&
                                      setConfirmMerge({
                                        source: it,
                                        targetId: targetCat.id,
                                        targetName: targetCat.name,
                                      })
                                    }
                                    className="px-2.5 py-1 rounded-lg border border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-300 hover:bg-amber-500/20 text-[11px] whitespace-nowrap disabled:opacity-40"
                                  >
                                    ادغام
                                  </button>
                                </div>
                              </td>
                              <td className="px-3 py-2.5 whitespace-nowrap">
                                <button
                                  type="button"
                                  onClick={() => setScope(it.categoryId)}
                                  className="px-2.5 py-1 rounded-lg bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30 hover:bg-teal-500/25 text-[11px]"
                                >
                                  جزئیات و محتوا
                                </button>
                              </td>
                            </tr>
                          );
                        })
                      )}
                    </tbody>
                  </table>
                </div>
              </section>
            </>
          )}
        </div>
      ) : !analysis ? (
        /* ==================== لایه ۲: جزئیات یک دسته‌بندی مشخص ==================== */
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-10 text-center space-y-3">
          <p className="text-slate-500">
            هنوز تحلیل سئویی برای این دسته‌بندی ثبت نشده است. دکمه «اجرا / بروزرسانی تحلیل سئوی این دسته» را بزنید تا متریک‌ها از Google Ads دریافت و تحلیل شوند.
          </p>
        </section>
      ) : (
        <>
          <section className="grid grid-cols-2 lg:grid-cols-6 gap-3">
            <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
              <div className="text-slate-500">امتیاز سئو دسته‌بندی</div>
              <div className="text-2xl font-bold text-teal-600 dark:text-teal-400 mt-1">
                {analysis.seoScore !== null
                  ? `${formatNumber(analysis.seoScore, numeralStyle)} / ۱۰۰`
                  : "داده ناکافی"}
              </div>
              <div className="mt-1">
                <StatusBadge
                  label={dataLevelBadge(analysis.dataLevel).label}
                  tone={scoreTone(analysis.seoScore)}
                  dot
                />
              </div>
            </div>

            <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
              <div className="text-slate-500">حجم جستجوی کل</div>
              <div className="text-xl font-bold mt-1">
                {analysis.totalMonthlyVolume !== null
                  ? formatNumber(analysis.totalMonthlyVolume, numeralStyle)
                  : "ثبت نشده"}
              </div>
              <div className="text-[11px] text-slate-500 mt-1">
                {formatNumber(analysis.keywordsWithData, numeralStyle)} از{" "}
                {formatNumber(analysis.totalKeywords, numeralStyle)} کلیدواژه داده‌دار
              </div>
            </div>

            <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
              <div className="text-slate-500">رقابت تبلیغاتی Ads</div>
              <div className="text-xl font-bold mt-1">
                {analysis.avgAdCompetitionIndex !== null
                  ? formatNumber(analysis.avgAdCompetitionIndex, numeralStyle)
                  : "—"}
              </div>
              <div className="text-[10px] text-slate-400 mt-1">جدا از سختی سئوی ارگانیک</div>
            </div>

            <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
              <div className="text-slate-500">سختی ارگانیک (SERP)</div>
              <div className="text-xl font-bold mt-1">
                {analysis.organicDifficultyScore !== null
                  ? `${formatNumber(analysis.organicDifficultyScore, numeralStyle)} / ۱۰۰`
                  : "بدون SERP"}
              </div>
              <div className="text-[10px] text-slate-400 mt-1">
                {analysis.hasSerpData
                  ? `مارکت‌پلیس: ${formatNumber(analysis.serpSummary.marketplaceSharePct, numeralStyle)}٪`
                  : "در نبود SERP حذف می‌شود"}
              </div>
            </div>

            <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
              <div className="text-slate-500">خوشه‌های محتوایی</div>
              <div className="text-xl font-bold mt-1">
                {formatNumber(analysis.clusters.length, numeralStyle)} خوشه
              </div>
              <div className="text-[11px] text-emerald-600 dark:text-emerald-400 mt-1">
                {formatNumber(analysis.matchedStoreUrlsCount, numeralStyle)} صفحه منطبق موجود
              </div>
            </div>

            <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
              <div className="text-slate-500">پوشش معیارها / CPC</div>
              <div className="text-xl font-bold mt-1">
                {formatNumber(analysis.coveragePct, numeralStyle)}٪
              </div>
              <div className="text-[11px] text-slate-500 mt-1">
                CPC: {analysis.avgCpc !== null ? analysis.avgCpc.toFixed(2) : "—"}
              </div>
            </div>
          </section>

          <section className="rounded-2xl border border-sky-500/30 bg-sky-500/5 p-4 space-y-2">
            <div className="font-bold text-sky-900 dark:text-sky-200">{analysis.summaryText}</div>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-[11px]">
              {analysis.positiveSignals.length > 0 && (
                <div className="space-y-1 text-emerald-800 dark:text-emerald-300">
                  {analysis.positiveSignals.map((s, i) => (
                    <div key={i}>✓ {s}</div>
                  ))}
                </div>
              )}
              {analysis.riskSignals.length > 0 && (
                <div className="space-y-1 text-amber-800 dark:text-amber-300">
                  {analysis.riskSignals.map((s, i) => (
                    <div key={i}>! {s}</div>
                  ))}
                </div>
              )}
            </div>
          </section>

          {(intentChartOption ||
            clusterChartOption ||
            trendChartOption ||
            scatterChartOption ||
            factorsChartOption) && (
            <section className="grid grid-cols-1 lg:grid-cols-2 gap-4">
              {intentChartOption && (
                <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
                  <h4 className="font-bold mb-2">۱. توزیع قصد جستجو (Intent)</h4>
                  <EChartBox option={intentChartOption} height={240} />
                </div>
              )}
              {clusterChartOption && (
                <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
                  <h4 className="font-bold mb-2">۲. مقایسه خوشه‌های محتوایی دسته‌بندی</h4>
                  <EChartBox option={clusterChartOption} height={240} />
                </div>
              )}
              {trendChartOption && (
                <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
                  <h4 className="font-bold mb-2">۳. روند ماهانه تقاضای دسته‌بندی</h4>
                  <EChartBox option={trendChartOption} height={240} />
                </div>
              )}
              {scatterChartOption && (
                <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
                  <h4 className="font-bold mb-2">۴. ماتریس فرصت سئو (حجم در برابر رقابت/سختی)</h4>
                  <EChartBox option={scatterChartOption} height={240} />
                </div>
              )}
              {factorsChartOption && (
                <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 lg:col-span-2">
                  <h4 className="font-bold mb-2">۵. تفکیک امتیاز معیارهای فعال سئوی دسته‌بندی</h4>
                  <EChartBox option={factorsChartOption} height={230} />
                </div>
              )}
            </section>
          )}

          {/* جدول شفاف ۶ معیار */}
          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="px-4 py-3 bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800 font-bold">
              شفافیت ۶ معیار امتیازدهی سئوی دسته‌بندی (با وزن‌های مستقل قابل تنظیم شما)
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-right border-collapse">
                <thead className="bg-slate-50/70 dark:bg-slate-950/40 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-4 py-2.5">معیار</th>
                    <th className="px-4 py-2.5">وضعیت داده</th>
                    <th className="px-4 py-2.5">مقدار مشاهده‌شده</th>
                    <th className="px-4 py-2.5">وزن پایه</th>
                    <th className="px-4 py-2.5">وزن مؤثر</th>
                    <th className="px-4 py-2.5">نمره خام</th>
                    <th className="px-4 py-2.5">توضیح شفاف</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {analysis.factors.map((f) => (
                    <tr key={f.key}>
                      <td className="px-4 py-2.5 font-medium">{f.label}</td>
                      <td className="px-4 py-2.5">
                        <StatusBadge
                          label={f.available ? "موجود" : "حذف از وزن"}
                          tone={f.available ? "success" : "neutral"}
                        />
                      </td>
                      <td className="px-4 py-2.5">{f.observedText}</td>
                      <td className="px-4 py-2.5">{formatNumber(f.baseWeight, numeralStyle)}٪</td>
                      <td className="px-4 py-2.5">
                        {f.available ? `${formatNumber(f.effectiveWeight, numeralStyle)}٪` : "—"}
                      </td>
                      <td className="px-4 py-2.5 font-semibold">
                        {f.rawScore !== null ? formatNumber(f.rawScore, numeralStyle) : "—"}
                      </td>
                      <td className="px-4 py-2.5 text-slate-500">{f.note}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          {/* لایه ۲: نقشه صفحات پشتیبان سئو برای تقویت رتبه این دسته‌بندی */}
          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="px-4 py-3 bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-2">
              <div>
                <span className="font-bold">
                  لایه ۲ — نقشه صفحات پشتیبان سئو برای تقویت رتبه دسته‌بندی «{analysis.categoryName}»
                </span>
                <p className="text-[11px] text-slate-500 mt-0.5">
                  علاوه بر خودِ «صفحه دسته‌بندی اصلی»، کاربران عبارت‌های راهنمای خرید و مقایسه‌ای را هم جستجو می‌کنند؛ ساخت مقالات پشتیبان زیر و لینک‌دادن آن‌ها به صفحه دسته‌بندی باعث رشد رتبه دسته در گوگل می‌شود.
                </p>
              </div>
              <label className="inline-flex items-center gap-1.5 text-[11px] text-slate-600 dark:text-slate-300 cursor-pointer">
                <input
                  type="checkbox"
                  checked={useAIForBrief}
                  onChange={(e) => setUseAIForBrief(e.target.checked)}
                />
                <span>غنی‌سازی بریف با AI API (در صورت تنظیم کلید)</span>
              </label>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-right border-collapse">
                <thead className="bg-slate-50/70 dark:bg-slate-950/40 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-4 py-2.5">خوشه جستجو و کلیدواژه هدف</th>
                    <th className="px-4 py-2.5">قالب صفحه (اصلی یا محتوای پشتیبان)</th>
                    <th className="px-4 py-2.5">حجم کل / کلیدواژه‌ها</th>
                    <th className="px-4 py-2.5">وضعیت در سایت فعلی</th>
                    <th className="px-4 py-2.5">بریف محتوا</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {analysis.clusters.map((cl) => (
                    <tr key={cl.clusterName} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-4 py-2.5">
                        <div className="font-semibold">{cl.clusterName}</div>
                        <div className="text-[11px] text-teal-700 dark:text-teal-300">
                          اصلی: {cl.primaryKeyword}
                        </div>
                        <div
                          className="text-[10px] text-slate-400 truncate max-w-xs"
                          title={cl.keywords.join("، ")}
                        >
                          {cl.keywords.slice(0, 5).join("، ")}
                        </div>
                      </td>
                      <td className="px-4 py-2.5 whitespace-nowrap">
                        <StatusBadge
                          label={cl.recommendedPageLabelFa}
                          tone={cl.recommendedPageType === "category_hub" ? "success" : "info"}
                        />
                      </td>
                      <td className="px-4 py-2.5 whitespace-nowrap">
                        <div className="font-semibold">
                          {cl.totalMonthlyVolume !== null
                            ? `${formatNumber(cl.totalMonthlyVolume, numeralStyle)} / ماه`
                            : "بدون حجم"}
                        </div>
                        <div className="text-[10px] text-slate-500">
                          {formatNumber(cl.keywordCount, numeralStyle)} کلیدواژه
                        </div>
                      </td>
                      <td className="px-4 py-2.5">
                        {cl.existingSiteUrl ? (
                          <div className="space-y-0.5">
                            <StatusBadge label="صفحه موجود ← بهینه‌سازی" tone="success" />
                            <div
                              className="text-[10px] font-mono text-slate-500 truncate max-w-[220px]"
                              dir="ltr"
                              title={cl.existingSiteUrl}
                            >
                              {cl.existingSiteUrl}
                            </div>
                          </div>
                        ) : (
                          <StatusBadge label="هنوز ساخته نشده" tone="neutral" />
                        )}
                      </td>
                      <td className="px-4 py-2.5 whitespace-nowrap">
                        <button
                          type="button"
                          disabled={isBusyAux}
                          onClick={() => handleGenerateBrief(cl.clusterName)}
                          className="px-3 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white text-[11px] font-medium disabled:opacity-40"
                        >
                          تولید بریف محتوا
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          {activeBrief && (
            <section className="rounded-2xl border border-teal-500/30 bg-white dark:bg-slate-900 p-5 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2 flex-wrap">
                  <h4 className="text-sm font-bold">بریف محتوا: {activeBrief.clusterName}</h4>
                  <StatusBadge label={activeBrief.pageTypeLabel} tone="info" />
                  <StatusBadge
                    label={
                      activeBrief.generatedBy === "ai_assisted"
                        ? "غنی‌شده با AI"
                        : "ساختاریافته محلی"
                    }
                    tone="success"
                  />
                </div>
                <div className="flex items-center gap-2">
                  {briefs.length > 1 && (
                    <select
                      value={activeBrief.id}
                      onChange={(e) => {
                        const found = briefs.find((b) => b.id === Number(e.target.value));
                        if (found) setActiveBrief(found);
                      }}
                      className="px-2.5 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-[11px]"
                    >
                      {briefs.map((b) => (
                        <option key={b.id} value={b.id}>
                          {b.clusterName} ({formatDateTime(b.createdAt, numeralStyle, calendarMode)})
                        </option>
                      ))}
                    </select>
                  )}
                  <button
                    type="button"
                    onClick={handleCopyBrief}
                    className="px-3 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white text-[11px] font-medium"
                  >
                    کپی متن کامل بریف
                  </button>
                </div>
              </div>
              <pre className="p-4 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 whitespace-pre-wrap font-sans text-xs leading-6 overflow-x-auto">
                {activeBrief.briefMarkdown}
              </pre>
            </section>
          )}

          {analysis.serpSummary.hasData && (
            <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h4 className="font-bold">رقبای برتر صفحه اول گوگل (SERP)</h4>
                <span className="text-[11px] text-slate-500">
                  پوشش: {formatNumber(analysis.serpSummary.coveredKeywords, numeralStyle)} کلیدواژه •{" "}
                  {formatNumber(analysis.serpSummary.totalResults, numeralStyle)} نتیجه
                </span>
              </div>
              <div className="flex flex-wrap gap-2">
                {analysis.serpSummary.topDomains.map((d) => (
                  <span
                    key={d.domain}
                    className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono text-[11px]"
                    dir="ltr"
                  >
                    {d.domain} ({d.appearances}× • avg #{d.avgPosition})
                  </span>
                ))}
              </div>
            </section>
          )}

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h4 className="font-bold">
                کلیدواژه‌های متصل به دسته‌بندی ({formatNumber(analysis.keywords.length, numeralStyle)})
              </h4>
              <form onSubmit={handleAddManualKeyword} className="flex flex-wrap items-center gap-2">
                <input
                  type="text"
                  value={manualKwTerm}
                  onChange={(e) => setManualKwTerm(e.target.value)}
                  placeholder="افزودن کلیدواژه دستی به این دسته..."
                  className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 w-56"
                />
                <select
                  value={manualKwRole}
                  onChange={(e) => setManualKwRole(e.target.value)}
                  className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value="primary">اصلی</option>
                  <option value="secondary">فرعی</option>
                  <option value="question">سؤالی / آموزشی</option>
                  <option value="comparison">مقایسه‌ای</option>
                  <option value="brand">برندی</option>
                </select>
                <button
                  type="submit"
                  disabled={isBusyAux || !manualKwTerm.trim()}
                  className="px-3 py-1.5 rounded-lg bg-teal-600 text-white font-medium disabled:opacity-40"
                >
                  افزودن
                </button>
              </form>
            </div>

            <div className="overflow-x-auto max-h-64 overflow-y-auto">
              <table className="w-full text-right border-collapse">
                <thead className="sticky top-0 bg-slate-50 dark:bg-slate-950 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-2">کلیدواژه</th>
                    <th className="px-3 py-2">حجم ماهانه</th>
                    <th className="px-3 py-2">رقابت Ads</th>
                    <th className="px-3 py-2">CPC</th>
                    <th className="px-3 py-2">وضعیت</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {analysis.keywords.map((kw) => (
                    <tr key={kw.keywordId}>
                      <td className="px-3 py-2 font-medium">{kw.term}</td>
                      <td className="px-3 py-2">
                        {kw.avgMonthlySearches !== null
                          ? formatNumber(kw.avgMonthlySearches, numeralStyle)
                          : "—"}
                      </td>
                      <td className="px-3 py-2">
                        {kw.competitionIndex !== null
                          ? formatNumber(kw.competitionIndex, numeralStyle)
                          : kw.competition || "—"}
                      </td>
                      <td className="px-3 py-2">{kw.cpc !== null ? kw.cpc.toFixed(2) : "—"}</td>
                      <td className="px-3 py-2">
                        <button
                          type="button"
                          onClick={() => handleToggleKeywordExcluded(kw.keywordId, kw.isExcluded)}
                          className="text-[11px] px-2 py-0.5 rounded border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
                        >
                          {kw.isExcluded ? "بازگردانی" : "حذف از این دسته"}
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}

      <ConfirmDialog
        open={confirmMerge !== null}
        title="ادغام دسته‌بندی در دسته مقصد"
        description={
          confirmMerge
            ? `آیا از ادغام دسته‌بندی «${confirmMerge.source.categoryName}» در «${confirmMerge.targetName}» مطمئن هستید؟ هیچ محصولی حذف نمی‌شود؛ تمام ${formatNumber(confirmMerge.source.activeProductsCount, numeralStyle)} محصول آن به «${confirmMerge.targetName}» منتقل شده و دسته مبدأ حذف می‌شود.`
            : ""
        }
        confirmLabel="ادغام و انتقال محصولات"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmMergeCategory}
        onCancel={() => setConfirmMerge(null)}
      />

      <ConfirmDialog
        open={confirmBulkAIApply}
        title="اعمال گروهی پیشنهادهای چیدمان هوش مصنوعی"
        description={`تعداد ${formatNumber(
          selectedActionableSuggestions.length,
          numeralStyle
        )} پیشنهاد انتخاب‌شده (${formatNumber(
          selectedActionableSuggestions.filter((s) => s.action === "merge_into").length,
          numeralStyle
        )} ادغام در دسته مقصد، ${formatNumber(
          selectedActionableSuggestions.filter((s) => s.action === "make_subcategory").length,
          numeralStyle
        )} تبدیل به زیردسته، ${formatNumber(
          selectedActionableSuggestions.filter((s) => s.action === "keep_main").length,
          numeralStyle
        )} تثبیت دسته اصلی) یکجا اعمال می‌شوند. هیچ محصولی حذف نمی‌شود و تمام محصولات دسته‌های ادغامی به دسته مقصد منتقل می‌گردند. ادامه می‌دهید؟`}
        confirmLabel="بله، اعمال گروهی در همین صفحه"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmBulkApplyAI}
        onCancel={() => setConfirmBulkAIApply(false)}
      />
    </div>
  );
}
