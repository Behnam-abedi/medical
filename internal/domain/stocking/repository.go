package stocking

import "context"

// Repository قرارداد مستقل ذخیره‌سازی و مدیریت «لیست محصولات جهت موجود کردن در سایت».
type Repository interface {
	List(ctx context.Context, query ListQuery) (ListResult, error)
	ListProductIDs(ctx context.Context) ([]int64, error)
	AddProducts(ctx context.Context, productIDs []int64, defaultNote string, priority string) (AddProductsResult, error)
	UpdateItem(ctx context.Context, req UpdateItemRequest) (StockingItem, error)
	RemoveProducts(ctx context.Context, productIDs []int64) (int64, error)
	ClearAll(ctx context.Context) (int64, error)
}
