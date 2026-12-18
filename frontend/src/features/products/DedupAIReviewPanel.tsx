import { useState } from "react";
import {
  applyAIDedupDecisions,
  runAIDedupReview,
  type DedupAIAction,
  type AIDedupApplyItem,
  type AIDedupDecisionItem,
  type AIDedupReviewResult,
} from "../../lib/dedupAIBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";

interface DedupAIReviewPanelProps {
  pendingTotal: number;
  onApplied: () => void;
}

function executionStatusBadge(
  status: AIDedupDecisionItem["executionStatus"]
): { label: string; tone: BadgeTone } {
  switch (status) {
    case "merged":
      return { label: "ادغام انجام شد", tone: "success" };
    case "rejected":
      return { label: "رد شد", tone: "info" };
    case "skipped_low_confidence":
      return { label: "رد از اجرا (اطمینان پایین)", tone: "warning" };
    case "failed":
      return { label: "خطا در اجرا", tone: "danger" };
    default:
      return { label: "پیش‌نمایش", tone: "neutral" };
  }
}

export function DedupAIReviewPanel({
  pendingTotal,
  onApplied,
}: DedupAIReviewPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [maxCandidates, setMaxCandidates] = useState(50);
  const [chunkSize, setChunkSize] = useState(15);
  const [minConfidence, setMinConfidence] = useState(85);
  const [autoExecute, setAutoExecute] = useState(false);
  const [executeRejects, setExecuteRejects] = useState(true);

  const [isRunning, setIsRunning] = useState(false);
  const [isApplying, setIsApplying] = useState(false);
  const [result, setResult] = useState<AIDedupReviewResult | null>(null);
  const [editableItems, setEditableItems] = useState<AIDedupDecisionItem[]>([]);
  const [selectedCandidateIds, setSelectedCandidateIds] = useState<number[]>([]);
  const [confirmApplyOpen, setConfirmApplyOpen] = useState(false);

  const handleRunReview = async () => {
    setIsRunning(true);
    try {
      const res = await runAIDedupReview({
        maxCandidates,
        chunkSize,
        minConfidence,
        autoExecute,
        executeRejects,
      });
      setResult(res);
      setEditableItems(res.items);

      if (autoExecute) {
        setSelectedCandidateIds([]);
        addToast({
          title: `بررسی و اجرای خودکار AI پایان یافت (${formatNumber(res.executedMergeCount, numeralStyle)} ادغام، ${formatNumber(res.executedRejectCount, numeralStyle)} رد)`,
          description: `بررسی ${formatNumber(res.reviewedCount, numeralStyle)} جفت • هزینه: $${res.totalCostUsd.toFixed(5)}`,
          tone: res.failedCount > 0 ? "warning" : "success",
        });
        if (res.executedMergeCount > 0 || res.executedRejectCount > 0) {
          onApplied();
        }
      } else {
        // انتخاب خودکار موارد دارای اطمینان بالا و تصمیم قطعی merge یا reject
        const preselected = res.items
          .filter(
            (it) =>
              (it.action === "merge" || it.action === "reject") &&
              it.confidence >= minConfidence
          )
          .map((it) => it.candidateId);
        setSelectedCandidateIds(preselected);

        addToast({
          title: `داوری هوشمند ${formatNumber(res.reviewedCount, numeralStyle)} جفت پایان یافت`,
          description: `${formatNumber(res.suggestedMergeCount, numeralStyle)} ادغام • ${formatNumber(res.suggestedRejectCount, numeralStyle)} رد • ${formatNumber(res.uncertainCount, numeralStyle)} نامطمئن • هزینه: $${res.totalCostUsd.toFixed(5)}`,
          tone: "success",
        });
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای داوری هوشمند ادغام",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsRunning(false);
    }
  };

  const handleActionChange = (candidateId: number, nextAction: DedupAIAction) => {
    setEditableItems((prev) =>
      prev.map((it) =>
        it.candidateId === candidateId ? { ...it, action: nextAction } : it
      )
    );
    if (nextAction === "uncertain") {
      setSelectedCandidateIds((prev) => prev.filter((id) => id !== candidateId));
    } else if (!selectedCandidateIds.includes(candidateId)) {
      setSelectedCandidateIds((prev) => [...prev, candidateId]);
    }
  };

  const handleKeepChange = (candidateId: number, keep: "A" | "B") => {
    setEditableItems((prev) =>
      prev.map((it) => {
        if (it.candidateId !== candidateId) return it;
        return {
          ...it,
          keep,
          primaryProductId: keep === "A" ? it.productAId : it.productBId,
          mergedProductId: keep === "A" ? it.productBId : it.productAId,
        };
      })
    );
  };

  const toggleSelect = (candidateId: number) => {
    setSelectedCandidateIds((prev) =>
      prev.includes(candidateId)
        ? prev.filter((id) => id !== candidateId)
        : [...prev, candidateId]
    );
  };

  const actionableSelectedItems: AIDedupApplyItem[] = editableItems
    .filter(
      (it) =>
        selectedCandidateIds.includes(it.candidateId) &&
        it.executionStatus === "preview" &&
        (it.action === "merge" || it.action === "reject")
    )
    .map((it) => ({
      candidateId: it.candidateId,
      action: it.action as "merge" | "reject",
      primaryProductId: it.primaryProductId,
      mergedProductId: it.mergedProductId,
      reason: it.reason,
    }));

  const selectedMergeCount = actionableSelectedItems.filter(
    (it) => it.action === "merge"
  ).length;
  const selectedRejectCount = actionableSelectedItems.filter(
    (it) => it.action === "reject"
  ).length;

  const handleConfirmApply = async () => {
    setConfirmApplyOpen(false);
    if (actionableSelectedItems.length === 0) return;

    setIsApplying(true);
    try {
      const res = await applyAIDedupDecisions(actionableSelectedItems);
      addToast({
        title: res.message,
        description:
          res.warnings.length > 0
            ? res.warnings[0]
            : "تمام ادغام‌ها با Snapshot کامل ثبت شدند و در تب تاریخچه قابل بازگردانی (Undo) هستند.",
        tone: res.failedCount > 0 ? "warning" : "success",
      });

      const appliedIds = new Set(actionableSelectedItems.map((x) => x.candidateId));
      setEditableItems((prev) =>
        prev.filter((it) => !appliedIds.has(it.candidateId))
      );
      setSelectedCandidateIds([]);
      onApplied();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اعمال گروهی تصمیم‌های ادغام",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsApplying(false);
    }
  };

  const previewItems = editableItems.filter((it) => it.executionStatus === "preview");
  const allPreviewSelected =
    previewItems.length > 0 &&
    previewItems.every((it) => selectedCandidateIds.includes(it.candidateId));

  return (
    <div className="space-y-4 text-xs">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h4 className="text-sm font-bold">
                داوری و تأیید/رد هوشمند صف ادغام با API هوش مصنوعی
              </h4>
              <StatusBadge label="حساس به مدل، سایز، گیج، تعداد و برند" tone="info" dot />
              <StatusBadge label="پشتیبانی کامل از Undo" tone="success" />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              پرامپت تخصصی تطبیق SKU تجهیزات پزشکی جفت‌های صف انتظار را بررسی می‌کند تا کالاهای
              کاملاً یکسان ادغام و موارد دارای تفاوت مدل، سایز، تعداد یا قطعه یدکی رد شوند.
            </p>
          </div>

          <StatusBadge
            label={`صف انتظار فعلی: ${formatNumber(pendingTotal, numeralStyle)} جفت`}
            tone={pendingTotal > 0 ? "warning" : "neutral"}
          />
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 pt-2 border-t border-slate-200 dark:border-slate-800">
          <label className="space-y-1">
            <span className="block text-slate-500">تعداد جفت‌های این اجرا</span>
            <select
              value={maxCandidates}
              onChange={(e) => setMaxCandidates(Number(e.target.value))}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value={20}>۲۰ جفت اول</option>
              <option value={50}>۵۰ جفت اول (پیشنهادی)</option>
              <option value={100}>۱۰۰ جفت اول</option>
              <option value={200}>۲۰۰ جفت اول</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="block text-slate-500">تعداد جفت در هر درخواست API</span>
            <select
              value={chunkSize}
              onChange={(e) => setChunkSize(Number(e.target.value))}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value={10}>۱۰ جفت (دقت حداکثری)</option>
              <option value={15}>۱۵ جفت (متعادل)</option>
              <option value={25}>۲۵ جفت (سریع‌تر)</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="block text-slate-500">حداقل اطمینان مجاز (٪)</span>
            <select
              value={minConfidence}
              onChange={(e) => setMinConfidence(Number(e.target.value))}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value={75}>۷۵٪+</option>
              <option value={85}>۸۵٪+ (پیشنهادی)</option>
              <option value={90}>۹۰٪+ (سخت‌گیرانه)</option>
              <option value={95}>۹۵٪+ (فقط موارد قطعی)</option>
            </select>
          </label>

          <label className="flex items-center gap-2 p-2.5 rounded-xl border border-amber-500/30 bg-amber-500/5 cursor-pointer self-end">
            <input
              type="checkbox"
              checked={autoExecute}
              onChange={(e) => setAutoExecute(e.target.checked)}
              className="rounded border-slate-300 text-amber-600"
            />
            <span className="text-[11px] font-semibold text-amber-800 dark:text-amber-300">
              اعمال خودکار بدون پیش‌نمایش
            </span>
          </label>

          <label
            className={`flex items-center gap-2 p-2.5 rounded-xl border border-slate-200 dark:border-slate-700 cursor-pointer self-end ${
              !autoExecute ? "opacity-50" : ""
            }`}
          >
            <input
              type="checkbox"
              disabled={!autoExecute}
              checked={executeRejects}
              onChange={(e) => setExecuteRejects(e.target.checked)}
              className="rounded border-slate-300 text-teal-600"
            />
            <span className="text-[11px] text-slate-600 dark:text-slate-300">
              رد کردن خودکار نامشابه‌ها
            </span>
          </label>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
          <div className="text-[11px] text-slate-500 leading-5">
            در حالت پیش‌نمایش (خاموش بودن اعمال خودکار)، هیچ تغییری در دیتابیس اعمال نمی‌شود تا
            شما جدول تصمیم‌ها را ببینید و با یک کلیک تأیید کنید.
          </div>
          <button
            type="button"
            disabled={isRunning || pendingTotal === 0}
            onClick={handleRunReview}
            className="px-5 py-2.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold shrink-0 disabled:opacity-40"
          >
            {isRunning
              ? "در حال بررسی جفت‌ها توسط هوش مصنوعی..."
              : "شروع داوری هوشمند صف ادغام با API"}
          </button>
        </div>
      </section>

      {result && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
          <div className="p-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h5 className="text-sm font-bold">
                  نتایج داوری هوش مصنوعی ({formatNumber(editableItems.length, numeralStyle)} جفت)
                </h5>
                <StatusBadge
                  label={`ادغام: ${formatNumber(result.suggestedMergeCount, numeralStyle)}`}
                  tone="success"
                />
                <StatusBadge
                  label={`رد: ${formatNumber(result.suggestedRejectCount, numeralStyle)}`}
                  tone="info"
                />
                <StatusBadge
                  label={`نامطمئن: ${formatNumber(result.uncertainCount, numeralStyle)}`}
                  tone="warning"
                />
                <StatusBadge
                  label={`${formatNumber(result.totalTokens, numeralStyle)} توکن • $${result.totalCostUsd.toFixed(5)}`}
                  tone="neutral"
                />
              </div>
              <p className="text-[11px] text-slate-500">
                می‌توانید تصمیم یا محصول اصلی (A یا B) هر ردیف را قبل از اعمال گروهی تغییر دهید.
              </p>
            </div>

            {previewItems.length > 0 && (
              <button
                type="button"
                disabled={isApplying || actionableSelectedItems.length === 0}
                onClick={() => setConfirmApplyOpen(true)}
                className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-bold disabled:opacity-40"
              >
                {isApplying
                  ? "در حال اعمال..."
                  : `اعمال گروهی (${formatNumber(selectedMergeCount, numeralStyle)} ادغام + ${formatNumber(selectedRejectCount, numeralStyle)} رد)`}
              </button>
            )}
          </div>

          {result.warnings.length > 0 && (
            <div className="px-4 py-3 bg-amber-500/10 border-b border-amber-500/20 text-amber-800 dark:text-amber-200 space-y-1">
              {result.warnings.map((w, idx) => (
                <div key={idx}>• {w}</div>
              ))}
            </div>
          )}

          <div className="overflow-x-auto">
            <table className="w-full text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  {previewItems.length > 0 && (
                    <th className="px-3 py-3 w-10">
                      <input
                        type="checkbox"
                        checked={allPreviewSelected}
                        onChange={() =>
                          setSelectedCandidateIds(
                            allPreviewSelected
                              ? []
                              : previewItems
                                  .filter((it) => it.action !== "uncertain")
                                  .map((it) => it.candidateId)
                          )
                        }
                        className="rounded border-slate-300 text-teal-600"
                      />
                    </th>
                  )}
                  <th className="px-3 py-3 font-semibold">محصول A و محصول B</th>
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">تصمیم AI</th>
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">محصول اصلی</th>
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">اطمینان</th>
                  <th className="px-4 py-3 font-semibold">تحلیل فنی SKU</th>
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">وضعیت</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {editableItems.length === 0 ? (
                  <tr>
                    <td
                      colSpan={previewItems.length > 0 ? 7 : 6}
                      className="px-6 py-10 text-center text-slate-500"
                    >
                      تمام موارد این بسته اعمال شدند.
                    </td>
                  </tr>
                ) : (
                  editableItems.map((it) => {
                    const isPreview = it.executionStatus === "preview";
                    const checked = selectedCandidateIds.includes(it.candidateId);
                    const execMeta = executionStatusBadge(it.executionStatus);

                    return (
                      <tr
                        key={it.candidateId}
                        className={`hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                          isPreview && !checked ? "opacity-55" : ""
                        }`}
                      >
                        {previewItems.length > 0 && (
                          <td className="px-3 py-3">
                            {isPreview && (
                              <input
                                type="checkbox"
                                disabled={it.action === "uncertain"}
                                checked={checked}
                                onChange={() => toggleSelect(it.candidateId)}
                                className="rounded border-slate-300 text-teal-600 disabled:opacity-40"
                              />
                            )}
                          </td>
                        )}
                        <td className="px-3 py-3 space-y-1.5 min-w-[260px]">
                          <div
                            className={`p-1.5 rounded-lg border ${
                              it.action === "merge" && it.keep === "A"
                                ? "border-teal-500/40 bg-teal-500/5"
                                : "border-slate-200 dark:border-slate-800"
                            }`}
                          >
                            <span className="font-mono text-[10px] text-teal-600 dark:text-teal-400 ml-1.5">
                              [A #{formatNumber(it.productAId, numeralStyle)}]
                            </span>
                            <span className="font-semibold">{it.productAName}</span>
                            {it.productABrand && (
                              <span className="text-[10px] text-slate-400 mr-1.5">
                                ({it.productABrand})
                              </span>
                            )}
                          </div>
                          <div
                            className={`p-1.5 rounded-lg border ${
                              it.action === "merge" && it.keep === "B"
                                ? "border-teal-500/40 bg-teal-500/5"
                                : "border-slate-200 dark:border-slate-800"
                            }`}
                          >
                            <span className="font-mono text-[10px] text-sky-600 dark:text-sky-400 ml-1.5">
                              [B #{formatNumber(it.productBId, numeralStyle)}]
                            </span>
                            <span className="font-semibold">{it.productBName}</span>
                            {it.productBBrand && (
                              <span className="text-[10px] text-slate-400 mr-1.5">
                                ({it.productBBrand})
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="px-3 py-3 whitespace-nowrap">
                          {isPreview ? (
                            <select
                              value={it.action}
                              onChange={(e) =>
                                handleActionChange(
                                  it.candidateId,
                                  e.target.value as DedupAIAction
                                )
                              }
                              className="px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-[11px] font-medium"
                            >
                              <option value="merge">ادغام (Merge)</option>
                              <option value="reject">رد ادغام (Reject)</option>
                              <option value="uncertain">رد کردن / بررسی دستی</option>
                            </select>
                          ) : (
                            <StatusBadge
                              label={
                                it.action === "merge"
                                  ? "ادغام"
                                  : it.action === "reject"
                                    ? "رد"
                                    : "نامطمئن"
                              }
                              tone={
                                it.action === "merge"
                                  ? "success"
                                  : it.action === "reject"
                                    ? "info"
                                    : "warning"
                              }
                            />
                          )}
                        </td>
                        <td className="px-3 py-3 whitespace-nowrap">
                          {it.action === "merge" ? (
                            isPreview ? (
                              <div className="inline-flex rounded-lg border border-slate-300 dark:border-slate-700 overflow-hidden text-[11px]">
                                <button
                                  type="button"
                                  onClick={() => handleKeepChange(it.candidateId, "A")}
                                  className={`px-2 py-1 font-semibold ${
                                    it.keep === "A"
                                      ? "bg-teal-600 text-white"
                                      : "bg-white dark:bg-slate-950 text-slate-500"
                                  }`}
                                >
                                  حفظ A
                                </button>
                                <button
                                  type="button"
                                  onClick={() => handleKeepChange(it.candidateId, "B")}
                                  className={`px-2 py-1 font-semibold ${
                                    it.keep === "B"
                                      ? "bg-teal-600 text-white"
                                      : "bg-white dark:bg-slate-950 text-slate-500"
                                  }`}
                                >
                                  حفظ B
                                </button>
                              </div>
                            ) : (
                              <span className="font-mono text-[11px]">
                                حفظ {it.keep} (#{formatNumber(it.primaryProductId, numeralStyle)})
                              </span>
                            )
                          ) : (
                            <span className="text-slate-400">—</span>
                          )}
                        </td>
                        <td className="px-3 py-3 whitespace-nowrap font-bold">
                          <span
                            className={
                              it.confidence >= 90
                                ? "text-emerald-600 dark:text-emerald-400"
                                : it.confidence >= 75
                                  ? "text-amber-600 dark:text-amber-400"
                                  : "text-rose-600 dark:text-rose-400"
                            }
                          >
                            {formatNumber(it.confidence, numeralStyle)}٪
                          </span>
                        </td>
                        <td className="px-4 py-3 text-slate-600 dark:text-slate-300 leading-5 max-w-xs">
                          <div>{it.reason}</div>
                          {it.executionError && (
                            <div className="text-rose-600 dark:text-rose-400 text-[11px] mt-1">
                              {it.executionError}
                            </div>
                          )}
                        </td>
                        <td className="px-3 py-3 whitespace-nowrap">
                          <StatusBadge label={execMeta.label} tone={execMeta.tone} dot />
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      <ConfirmDialog
        open={confirmApplyOpen}
        title="تأیید اعمال گروهی تصمیم‌های ادغام هوشمند"
        description={`تعداد ${formatNumber(selectedMergeCount, numeralStyle)} جفت ادغام و ${formatNumber(selectedRejectCount, numeralStyle)} جفت رد خواهند شد. برای تمام ادغام‌ها Snapshot کامل ذخیره می‌شود و در تب «تاریخچه ادغام‌ها» هر زمان قابل بازگشت (Undo) هستند. ادامه می‌دهید؟`}
        confirmLabel="اعمال گروهی تصمیم‌ها"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmApply}
        onCancel={() => setConfirmApplyOpen(false)}
      />
    </div>
  );
}