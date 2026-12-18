export type StockingPriority = "high" | "medium" | "low";
export type StockingStatus = "planned" | "ordered" | "stocked";

export interface StockingItem {
  id: number;
  productId: number;
  productName: string;
  brand: string;
  categoryName: string;
  externalCode: string;
  buyPrice: number | null;
  sellPrice: number | null;
  stockStatus: string;
  sourceSite: string;
  demandScore: number | null;
  businessOpportunityScore: number | null;
  dataConfidenceScore: number | null;
  avgMonthlySearches: number | null;
  qoqGrowthPct: number | null;
  trendDirection: string;
  competition: string;
  note: string;
  priority: StockingPriority;
  status: StockingStatus;
  targetQty: number | null;
  createdAt: string;
  updatedAt: string;
}

export interface StockingListQuery {
  search: string;
  status: string;
  priority: string;
}

export interface StockingListResult {
  totalCount: number;
  plannedCount: number;
  orderedCount: number;
  stockedCount: number;
  highCount: number;
  items: StockingItem[];
}

export interface AddStockingProductsRequest {
  productIds: number[];
  defaultNote: string;
  priority: StockingPriority;
}

export interface AddStockingProductsResult {
  addedCount: number;
  skippedCount: number;
  totalInList: number;
}

export interface UpdateStockingItemRequest {
  productId: number;
  note: string;
  priority: StockingPriority;
  status: StockingStatus;
  targetQty: number | null;
}

export interface ExportStockingRequest {
  format: "html" | "pdf";
  outputPath: string;
  title: string;
  calendarMode: string;
  filter: StockingListQuery;
}

export interface ExportStockingResult {
  format: string;
  filePath: string;
  itemCount: number;
  sizeBytes: number;
  durationMs: number;
  note: string;
}

interface StockingAppBinding {
  ListStockingItems: (query: StockingListQuery) => Promise<StockingListResult>;
  ListStockingProductIDs: () => Promise<number[]>;
  AddProductsToStockingList: (req: AddStockingProductsRequest) => Promise<AddStockingProductsResult>;
  UpdateStockingItem: (req: UpdateStockingItemRequest) => Promise<StockingItem>;
  RemoveProductsFromStockingList: (productIds: number[]) => Promise<number>;
  ClearStockingList: () => Promise<number>;
  SelectStockingExportPath: (format: "html" | "pdf") => Promise<string>;
  ExportStockingList: (req: ExportStockingRequest) => Promise<ExportStockingResult>;
}

function getStockingBinding(): StockingAppBinding {
  const win = window as unknown as {
    go?: { app?: { App?: StockingAppBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const listStockingItems = (query: StockingListQuery) =>
  getStockingBinding().ListStockingItems(query);
export const listStockingProductIds = () =>
  getStockingBinding().ListStockingProductIDs();
export const addProductsToStockingList = (req: AddStockingProductsRequest) =>
  getStockingBinding().AddProductsToStockingList(req);
export const updateStockingItem = (req: UpdateStockingItemRequest) =>
  getStockingBinding().UpdateStockingItem(req);
export const removeProductsFromStockingList = (productIds: number[]) =>
  getStockingBinding().RemoveProductsFromStockingList(productIds);
export const clearStockingList = () =>
  getStockingBinding().ClearStockingList();
export const selectStockingExportPath = (format: "html" | "pdf") =>
  getStockingBinding().SelectStockingExportPath(format);
export const exportStockingList = (req: ExportStockingRequest) =>
  getStockingBinding().ExportStockingList(req);
