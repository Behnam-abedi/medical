import { useCallback, useEffect, useState } from "react";
import {
  approveMerge,
  listMergeCandidates,
  listMergeHistory,
  rejectMergeCandidate,
  revertMerge,
  scanDuplicateCandidates,
  type DedupScanResult,
  type MergeCandidateListResult,
  type MergeCandidateView,
  type MergeHistoryView,
  type MergeProductSummary,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber, formatToman } from "../../utils/format";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { DedupAIReviewPanel } from "./DedupAIReviewPanel";

interface DedupPanelProps {
  onChanged: () => void;
}

type DedupTab = "candidates" | "ai-review" | "history";

function ProductCompareCard({
  product,
  isPrimary,
  onSelectPrimary,
  numeralStyle,
}: {
  product: MergeProductSummary;
  isPrimary: boolean;
  onSelectPrimary: () => void;
  numeralStyle: "fa" | "en";
}) {
  return (
    <div
      className={`p-4 rounded-xl border transition-colors space-y-2.5 ${
        isPrimary
          ? "border-teal-500 bg-teal-500/5"
          : "border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60"
      }`}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="text-[11px] font-mono text-slate-400">
            #{formatNumber(product.id, numeralStyle)}
          </div>
          <div className="text-xs font-bold leading-5 mt-0.5">{product.name}</div>
        </div>
        <button
          type="button"
          onClick={onSelectPrimary}
          className={`shrink-0 px-2.5 py-1 rounded-lg text-[11px] font-medium border ${
            isPrimary
              ? "bg-teal-600 text-white border-teal-600"
              : "border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          }`}
        >
          {isPrimary ? "محصول اصلی (حفظ می‌شود)" : "انتخاب به‌عنوان اصلی"}
        </button>
      </div>

      <div className="grid grid-cols-2 gap-2 text-[11px] text-slate-600 dark:text-slate-300">
        <div>برند: {product.brand || "—"}</div>
        <div>دسته‌بندی: {product.categoryName || "دسته‌بندی‌نشده"}</div>
      </div>

      <div className="text-[11px] space-y-1 pt-1 border-t border-slate-200/70 dark:border-slate-800">
        <div className="text-slate-500">
          منابع ثبت‌شده ({formatNumber(product.sources.length, numeralStyle)}):
        </div>
        {product.sources.slice(0, 2).map((src) => (
          <div key={src.id} className="flex items-center justify-between gap-2">
            <span className="truncate">{src.sourceSite || "منبع بدون نام"}</span>
            <span className="shrink-0">{formatToman(src.sellPrice, numeralStyle)}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

export function DedupPanel({ onChanged }: DedupPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [subTab, setSubTab] = useState<DedupTab>("candidates");
  const [minSimilarity, setMinSimilarity] = useState(0.65);
  const [maxCandidates, setMaxCandidates] = useState(300);

  const [isScanning, setIsScanning] = useState(false);
  const [lastScan, setLastScan] = useState<DedupScanResult | null>(null);

  const [page, setPage] = useState(1);
  const [candidatesData, setCandidatesData] = useState<MergeCandidateListResult | null>(null);
  const [historyList, setHistoryList] = useState<MergeHistoryView[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [busyId, setBusyId] = useState<number | null>(null);

  // نگهداری انتخاب کاربر درباره اینکه در هر جفت کدام محصول اصلی بماند ('A' یا 'B')
  const [primaryChoice, setPrimaryChoice] = useState<Record<number, "A" | "B">>({});
  const [undoTarget, setUndoTarget] = useState<MergeHistoryView | null>(null);

  const loadCandidates = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await listMergeCandidates(page, 15);
      setCandidatesData(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن پیشنهادهای تشابه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [page, addToast]);

  const loadHistory = useCallback(async () => {
    setIsLoading(true);
    try {
      const list = await listMergeHistory(100);
      setHistoryList(list);
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن تاریخچه ادغام‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    if (subTab === "history") {
      loadHistory();
    } else {
      loadCandidates();
    }
  }, [subTab, loadCandidates, loadHistory]);

  const handleScan = async () => {
    setIsScanning(true);
    try {
      const result = await scanDuplicateCandidates({
        minSimilarity,
        maxCandidates,
      });
      setLastScan(result);
      setPage(1);
      addToast({
        title: "اسکن محصولات مشابه پایان یافت",
        description: `${formatNumber(result.scannedProducts, numeralStyle)} محصول بررسی شد و ${formatNumber(result.pendingTotal, numeralStyle)} جفت در انتظار بررسی است.`,
        tone: "success",
      });
      await loadCandidates();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اسکن محصولات مشابه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsScanning(false);
    }
  };

  const handleApprove = async (item: MergeCandidateView) => {
    const choice = primaryChoice[item.id] ?? "A";
    const primaryProductId = choice === "A" ? item.productA.id : item.productB.id;
    const mergedProductId = choice === "A" ? item.productB.id : item.productA.id;

    setBusyId(item.id);
    try {
      await approveMerge({
        candidateId: item.id,
        primaryProductId,
        mergedProductId,
        note: item.matchReason,
      });
      addToast({
        title: "ادغام با تأیید شما انجام شد",
        description: "تمام منابع منتقل شدند و Snapshot کامل برای امکان بازگردانی (Undo) ذخیره شد.",
        tone: "success",
      });
      await loadCandidates();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای ادغام",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyId(null);
    }
  };

  const handleReject = async (candidateId: number) => {
    setBusyId(candidateId);
    try {
      await rejectMergeCandidate(candidateId);
      addToast({
        title: "پیشنهاد ادغام رد شد",
        description: "این جفت دیگر به‌عنوان تکراری پیشنهاد نخواهد شد.",
        tone: "info",
      });
      await loadCandidates();
    } catch (err: unknown) {
      addToast({
        title: "خطا در رد پیشنهاد",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyId(null);
    }
  };

  const handleConfirmUndo = async () => {
    if (!undoTarget) {
      return;
    }
    setBusyId(undoTarget.id);
    try {
      await revertMerge(undoTarget.id);
      addToast({
        title: "ادغام با موفقیت بازگردانی شد (Undo)",
        description: `محصول «${undoTarget.mergedProductName}» و منابع اولیه آن به بانک فعال بازگشتند.`,
        tone: "success",
      });
      setUndoTarget(null);
      await loadHistory();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در بازگردانی ادغام",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-5">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-bold">تشخیص و ادغام محصولات مشابه</h3>
              <StatusBadge label="بررسی دستی + داوری هوشمند AI + Undo" tone="info" dot />
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-1">
              ابتدا اسکن تشابه‌یابی را اجرا کنید، سپس جفت‌های مشابه را به‌صورت دستی یا از طریق تب
              «داوری هوشمند با API» تأیید و رد نمایید.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-3 text-xs">
            <label className="flex items-center gap-2">
              <span className="text-slate-500">آستانه تشابه:</span>
              <select
                value={minSimilarity}
                onChange={(e) => setMinSimilarity(Number(e.target.value))}
                className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value={0.55}>۵۵٪ (گسترده‌تر)</option>
                <option value={0.65}>۶۵٪ (متعادل — پیشنهادی)</option>
                <option value={0.75}>۷۵٪ (دقیق‌تر)</option>
                <option value={0.85}>۸۵٪ (بسیار شبیه)</option>
              </select>
            </label>

            <label className="flex items-center gap-2">
              <span className="text-slate-500">سقف پیشنهاد هر اسکن:</span>
              <select
                value={maxCandidates}
                onChange={(e) => setMaxCandidates(Number(e.target.value))}
                className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value={100}>{formatNumber(100, numeralStyle)}</option>
                <option value={300}>{formatNumber(300, numeralStyle)}</option>
                <option value={1000}>{formatNumber(1000, numeralStyle)}</option>
              </select>
            </label>

            <button
              type="button"
              disabled={isScanning}
              onClick={handleScan}
              className="px-4 py-2 rounded-xl font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-50"
            >
              {isScanning ? "در حال اسکن بانک محصولات..." : "شروع اسکن محصولات مشابه"}
            </button>
          </div>
        </div>

        {lastScan && (
          <div className="rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 p-3 flex flex-wrap items-center gap-5 text-xs">
            <span>
              محصولات بررسی‌شده:{" "}
              <strong>{formatNumber(lastScan.scannedProducts, numeralStyle)}</strong>
            </span>
            <span>
              جفت‌های مشابه یافت‌شده:{" "}
              <strong>{formatNumber(lastScan.matchedPairs, numeralStyle)}</strong>
            </span>
            <span>
              در انتظار تصمیم:{" "}
              <strong>{formatNumber(lastScan.pendingTotal, numeralStyle)}</strong>
            </span>
            <span>
              زمان اسکن: <strong>{formatNumber(lastScan.durationMs, numeralStyle)} ms</strong>
            </span>
          </div>
        )}

        <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-slate-200 dark:border-slate-800">
          <button
            type="button"
            onClick={() => setSubTab("candidates")}
            className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
              subTab === "candidates"
                ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            بررسی دستی پیشنهادها ({formatNumber(candidatesData?.total ?? 0, numeralStyle)})
          </button>
          <button
            type="button"
            onClick={() => setSubTab("ai-review")}
            className={`px-3.5 py-2 rounded-xl text-xs font-semibold transition-colors ${
              subTab === "ai-review"
                ? "bg-sky-500/15 text-sky-700 dark:text-sky-300 border border-sky-500/30"
                : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            داوری و ادغام هوشمند با API ({formatNumber(candidatesData?.total ?? 0, numeralStyle)})
          </button>
          <button
            type="button"
            onClick={() => setSubTab("history")}
            className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
              subTab === "history"
                ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            تاریخچه ادغام‌ها و بازگردانی (Undo)
          </button>
        </div>
      </section>

      {subTab === "ai-review" ? (
        <DedupAIReviewPanel
          pendingTotal={candidatesData?.total ?? 0}
          onApplied={() => {
            loadCandidates();
            loadHistory();
            onChanged();
          }}
        />
      ) : subTab === "candidates" ? (
        <section className="space-y-4">
          {!candidatesData || candidatesData.items.length === 0 ? (
            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-10 text-center text-xs text-slate-500">
              {isLoading
                ? "در حال بارگذاری پیشنهادها..."
                : "پیشنهادی در صف انتظار نیست. برای بررسی بانک محصولات روی «شروع اسکن محصولات مشابه» کلیک کنید."}
            </div>
          ) : (
            <>
              {candidatesData.items.map((item) => {
                const choice = primaryChoice[item.id] ?? "A";
                const isBusy = busyId === item.id;
                const percent = Math.round(item.similarityScore * 100);

                return (
                  <div
                    key={item.id}
                    className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="flex flex-wrap items-center gap-2.5 text-xs">
                        <StatusBadge
                          label={`شباهت ${formatNumber(percent, numeralStyle)}٪`}
                          tone={percent >= 80 ? "warning" : "info"}
                          dot
                        />
                        <span className="text-slate-600 dark:text-slate-300">
                          {item.matchReason}
                        </span>
                      </div>

                      <div className="flex items-center gap-2">
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => handleReject(item.id)}
                          className="px-3.5 py-1.5 rounded-xl text-xs font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
                        >
                          رد ادغام (متفاوت‌اند)
                        </button>
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => handleApprove(item)}
                          className="px-4 py-1.5 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-40"
                        >
                          {isBusy ? "در حال ادغام..." : "تأیید و ادغام دستی"}
                        </button>
                      </div>
                    </div>

                    <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                      <ProductCompareCard
                        product={item.productA}
                        isPrimary={choice === "A"}
                        onSelectPrimary={() =>
                          setPrimaryChoice((prev) => ({ ...prev, [item.id]: "A" }))
                        }
                        numeralStyle={numeralStyle}
                      />
                      <ProductCompareCard
                        product={item.productB}
                        isPrimary={choice === "B"}
                        onSelectPrimary={() =>
                          setPrimaryChoice((prev) => ({ ...prev, [item.id]: "B" }))
                        }
                        numeralStyle={numeralStyle}
                      />
                    </div>
                  </div>
                );
              })}

              {candidatesData.totalPages > 1 && (
                <div className="flex items-center justify-between text-xs px-2">
                  <span className="text-slate-500">
                    صفحه {formatNumber(candidatesData.page, numeralStyle)} از{" "}
                    {formatNumber(candidatesData.totalPages, numeralStyle)}
                  </span>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      disabled={candidatesData.page <= 1}
                      onClick={() => setPage((p) => Math.max(1, p - 1))}
                      className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                    >
                      قبلی
                    </button>
                    <button
                      type="button"
                      disabled={candidatesData.page >= candidatesData.totalPages}
                      onClick={() => setPage((p) => p + 1)}
                      className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                    >
                      بعدی
                    </button>
                  </div>
                </div>
              )}
            </>
          )}
        </section>
      ) : (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-xs text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-4 py-3 font-semibold">محصول اصلی (حفظ‌شده)</th>
                  <th className="px-4 py-3 font-semibold">محصول ادغام‌شده</th>
                  <th className="px-4 py-3 font-semibold">منابع منتقل‌شده</th>
                  <th className="px-4 py-3 font-semibold">تاریخ ادغام</th>
                  <th className="px-4 py-3 font-semibold">وضعیت</th>
                  <th className="px-4 py-3 font-semibold">عملیات</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {historyList.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-6 py-10 text-center text-slate-500">
                      هنوز ادغامی ثبت نشده است.
                    </td>
                  </tr>
                ) : (
                  historyList.map((h) => (
                    <tr key={h.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-4 py-3 font-medium">
                        #{formatNumber(h.primaryProductId, numeralStyle)} — {h.primaryProductName}
                      </td>
                      <td className="px-4 py-3 text-slate-600 dark:text-slate-300">
                        #{formatNumber(h.mergedProductId, numeralStyle)} — {h.mergedProductName}
                      </td>
                      <td className="px-4 py-3">
                        {formatNumber(h.movedSourcesCount, numeralStyle)} منبع
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        {formatDateTime(h.mergedAt, numeralStyle)}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <StatusBadge
                          label={h.isReverted ? "بازگردانی‌شده (Undo)" : "ادغام فعال"}
                          tone={h.isReverted ? "neutral" : "success"}
                        />
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        {!h.isReverted ? (
                          <button
                            type="button"
                            disabled={busyId === h.id}
                            onClick={() => setUndoTarget(h)}
                            className="px-3 py-1 rounded-lg border border-amber-500/40 text-amber-700 dark:text-amber-300 hover:bg-amber-500/10 text-[11px] font-medium"
                          >
                            بازگردانی ادغام (Undo)
                          </button>
                        ) : (
                          <span className="text-[11px] text-slate-400">
                            {formatDateTime(h.revertedAt, numeralStyle)}
                          </span>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      <ConfirmDialog
        open={undoTarget !== null}
        title="بازگردانی ادغام (Undo Merge)"
        description={
          undoTarget
            ? `آیا می‌خواهید ادغام «${undoTarget.mergedProductName}» در «${undoTarget.primaryProductName}» را برگردانید؟ محصول ادغام‌شده و منابع اولیه آن بدون از دست رفتن اطلاعات به وضعیت قبل بازمی‌گردند.`
            : ""
        }
        confirmLabel="بله، بازگردانی شود"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmUndo}
        onCancel={() => setUndoTarget(null)}
      />
    </div>
  );
}