import { useCallback, useEffect, useState } from "react";
import {
  listProducts,
  type CategoryWithCount,
  type ProductListItem,
  type ProductListQuery,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber, formatToman } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { ProductIntelligenceModal } from "./ProductIntelligenceModal";

interface CategoryProductsModalProps {
  category: CategoryWithCount | null;
  onClose: () => void;
  onProductsChanged?: () => void;
}

const PAGE_SIZE = 25;

export function CategoryProductsModal({
  category,
  onClose,
  onProductsChanged,
}: CategoryProductsModalProps) {
  const { numeralStyle, addToast } = useUI();

  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [items, setItems] = useState<ProductListItem[]>([]);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(1);
  const [isLoading, setIsLoading] = useState(false);
  const [inspectProductId, setInspectProductId] = useState<number | null>(null);

  const loadProducts = useCallback(async () => {
    if (!category) return;
    setIsLoading(true);
    try {
      const query: ProductListQuery = {
        search: search.trim(),
        brand: "all",
        categoryId: category.id,
        importBatchId: null,
        uncategorizedOnly: false,
        processingStatus: "all",
        stockStatus: "all",
        priceFilter: "all",
        trendDirection: "all",
        competition: "all",
        minDemandScore: null,
        maxDemandScore: null,
        minBusinessScore: null,
        maxBusinessScore: null,
        minConfidence: null,
        maxConfidence: null,
        minSearchVolume: null,
        maxSearchVolume: null,
        minQoqGrowth: null,
        maxQoqGrowth: null,
        minYoyGrowth: null,
        maxYoyGrowth: null,
        onlyIncompleteData: false,
        onlyWithErrors: false,
        sortBy: "name",
        sortDir: "asc",
        page,
        pageSize: PAGE_SIZE,
      };
      const res = await listProducts(query);
      setItems(res.items);
      setTotal(res.total);
      setTotalPages(Math.max(1, res.totalPages));
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری محصولات دسته‌بندی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast, category, page, search]);

  useEffect(() => {
    setSearch("");
    setPage(1);
    setInspectProductId(null);
  }, [category?.id]);

  useEffect(() => {
    if (category) {
      loadProducts();
    }
  }, [category, loadProducts]);

  if (!category) {
    return null;
  }

  return (
    <>
      <div
        className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
        role="dialog"
        aria-modal="true"
      >
        <div className="w-full max-w-5xl max-h-[88vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
          <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
            <div>
              <div className="flex items-center gap-2 flex-wrap">
                <h2 className="text-base font-bold">محصولات دسته‌بندی «{category.name}»</h2>
                <StatusBadge
                  label={`${formatNumber(total, numeralStyle)} محصول فعال`}
                  tone="info"
                />
              </div>
              <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
                شامل تمام محصولاتی که این دسته‌بندی به‌عنوان دسته اصلی یا دسته فرعی آن‌ها ثبت شده است
              </p>
            </div>
            <button
              type="button"
              onClick={onClose}
              className="p-2 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
            >
              <Icon name="close" className="w-4 h-4" />
            </button>
          </div>

          <div className="px-5 py-3 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/50 flex flex-wrap items-center justify-between gap-3 text-xs">
            <input
              type="text"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPage(1);
              }}
              placeholder="جستجو در محصولات این دسته‌بندی (نام، برند، کد)..."
              className="w-full sm:w-80 px-3 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 focus:outline-none focus:ring-2 focus:ring-teal-500"
            />
            <div className="text-slate-500">
              صفحه {formatNumber(page, numeralStyle)} از {formatNumber(totalPages, numeralStyle)}
            </div>
          </div>

          <div className="flex-1 overflow-y-auto">
            <table className="w-full text-xs text-right border-collapse">
              <thead className="sticky top-0 bg-slate-50 dark:bg-slate-950 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-4 py-3 font-semibold">نام محصول</th>
                  <th className="px-4 py-3 font-semibold">برند</th>
                  <th className="px-4 py-3 font-semibold">دسته اصلی</th>
                  <th className="px-4 py-3 font-semibold">قیمت فروش</th>
                  <th className="px-4 py-3 font-semibold">امتیاز تقاضا</th>
                  <th className="px-4 py-3 font-semibold">پرونده</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {isLoading ? (
                  <tr>
                    <td colSpan={6} className="px-6 py-12 text-center text-slate-500">
                      در حال بارگذاری محصولات...
                    </td>
                  </tr>
                ) : items.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-6 py-12 text-center text-slate-500">
                      هیچ محصول فعالی در این دسته‌بندی یافت نشد.
                    </td>
                  </tr>
                ) : (
                  items.map((item) => (
                    <tr key={item.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-4 py-2.5 font-medium">
                        <div>{item.name}</div>
                        {item.externalCode && (
                          <div className="text-[10px] font-mono text-slate-400" dir="ltr">
                            {item.externalCode}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-2.5 text-slate-600 dark:text-slate-300">
                        {item.brand || "—"}
                      </td>
                      <td className="px-4 py-2.5">
                        {item.categoryId === category.id ? (
                          <StatusBadge label="دسته اصلی" tone="success" />
                        ) : (
                          <StatusBadge
                            label={item.categoryName ? `فرعی (اصلی: ${item.categoryName})` : "دسته فرعی"}
                            tone="info"
                          />
                        )}
                      </td>
                      <td className="px-4 py-2.5">{formatToman(item.sellPrice, numeralStyle)}</td>
                      <td className="px-4 py-2.5 font-semibold">
                        {item.demandScore !== null
                          ? formatNumber(item.demandScore, numeralStyle)
                          : "—"}
                      </td>
                      <td className="px-4 py-2.5 whitespace-nowrap">
                        <button
                          type="button"
                          onClick={() => setInspectProductId(item.id)}
                          className="px-2.5 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10 text-[11px]"
                        >
                          مشاهده پرونده
                        </button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          <div className="px-5 py-3 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs">
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={page <= 1 || isLoading}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 disabled:opacity-40"
              >
                صفحه قبل
              </button>
              <button
                type="button"
                disabled={page >= totalPages || isLoading}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 disabled:opacity-40"
              >
                صفحه بعد
              </button>
            </div>
            <button
              type="button"
              onClick={onClose}
              className="px-4 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 font-medium"
            >
              بستن
            </button>
          </div>
        </div>
      </div>

      <ProductIntelligenceModal
        productId={inspectProductId}
        initialTab="overview"
        onClose={() => setInspectProductId(null)}
        onUpdated={() => {
          loadProducts();
          onProductsChanged?.();
        }}
      />
    </>
  );
}
