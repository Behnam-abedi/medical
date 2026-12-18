package app

import (
	"fmt"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/product"
)

// StoreSiteURLsResponse فهرست URLهای ثبت‌شده فروشگاه به همراه تعداد کل آن‌ها.
type StoreSiteURLsResponse struct {
	Total int64                          `json:"total"`
	Items []analytics.StoreSiteURLRecord `json:"items"`
}

func (a *App) AnalyzeCategorySEO(categoryID int64) (analytics.CategorySEOAnalysisResult, error) {
	return a.categorySEOService.SyncAndAnalyzeCategory(a.runtimeCtx(), categoryID)
}

func (a *App) AnalyzeCategorySEOWithOptions(categoryID int64, opts analytics.CategorySEOFetchOptions) (analytics.CategorySEOAnalysisResult, error) {
	return a.categorySEOService.SyncAndAnalyzeCategoryWithOptions(a.runtimeCtx(), categoryID, opts)
}

func (a *App) AnalyzeAllCategoriesSEO(opts analytics.CategorySEOFetchOptions) (analytics.AllCategoriesSEOResult, error) {
	return a.categorySEOService.AnalyzeAllCategories(a.runtimeCtx(), opts)
}

func (a *App) GetCachedAllCategoriesSEO() (analytics.AllCategoriesSEOResult, error) {
	return a.categorySEOService.GetCachedAllCategoriesRanking(a.runtimeCtx())
}

func (a *App) GetCategorySEOWeights() (analytics.CategorySEOWeightsConfig, error) {
	return a.categorySEOService.GetCategorySEOWeights(a.runtimeCtx())
}

func (a *App) SaveCategorySEOWeights(cfg analytics.CategorySEOWeightsConfig) error {
	return a.categorySEOService.SaveCategorySEOWeights(a.runtimeCtx(), cfg)
}

func (a *App) MergeCategoryInto(req product.MergeCategoriesRequest) (product.MergeCategoriesResult, error) {
	res, err := a.categoryRepo.MergeCategoryInto(a.runtimeCtx(), req)
	if a.logger != nil && err == nil {
		a.logger.Warn(a.runtimeCtx(), "categories", res.Message, map[string]any{
			"sourceCategoryId": req.SourceCategoryID,
			"targetCategoryId": req.TargetCategoryID,
			"movedProducts":    res.MovedProductsCount,
		})
	}
	return res, err
}

func (a *App) BuildAITaxonomyAdvisorPrompt() (string, error) {
	return a.categorySEOService.BuildAITaxonomyAdvisorPrompt(a.runtimeCtx())
}

func (a *App) ParseAITaxonomyAdvisorResponse(rawText string) (analytics.AITaxonomyPlanResult, error) {
	return a.categorySEOService.ParseAITaxonomyAdvisorResponse(a.runtimeCtx(), rawText)
}

func (a *App) RunAITaxonomyAdvisor() (analytics.AITaxonomyPlanResult, error) {
	return a.categorySEOService.RunAITaxonomyAdvisor(a.runtimeCtx())
}

func (a *App) GetLatestAITaxonomyPlan() (*analytics.AITaxonomyPlanResult, error) {
	return a.categorySEOService.GetLatestAITaxonomyPlan(a.runtimeCtx())
}

func (a *App) ClearAITaxonomyPlan() error {
	return a.categorySEOService.ClearAITaxonomyPlan(a.runtimeCtx())
}

func (a *App) ApplyAITaxonomyActions(actions []analytics.AITaxonomyApplyAction) (analytics.AITaxonomyApplyResult, error) {
	res, err := a.categorySEOService.ApplyAITaxonomyActions(a.runtimeCtx(), actions)
	if a.logger != nil && err == nil {
		a.logger.Info(a.runtimeCtx(), "categories", res.Message, map[string]any{
			"mergedCount":         res.MergedCount,
			"subcategorizedCount": res.SubcategorizedCnt,
			"confirmedMainCount":  res.ConfirmedMainCnt,
			"movedProductsCount":  res.MovedProductsCnt,
		})
	}
	return res, err
}

func (a *App) GetLatestCategorySEO(categoryID int64) (*analytics.CategorySEOAnalysisResult, error) {
	return a.categorySEOService.GetLatestCategorySEO(a.runtimeCtx(), categoryID)
}

func (a *App) AddManualCategoryKeyword(categoryID int64, term string, role string) error {
	return a.categorySEOService.AddManualCategoryKeyword(a.runtimeCtx(), categoryID, term, role)
}

func (a *App) SetCategoryKeywordExcluded(categoryID int64, keywordID int64, excluded bool) error {
	return a.categorySEOService.SetCategoryKeywordExcluded(a.runtimeCtx(), categoryID, keywordID, excluded)
}

func (a *App) SelectStoreURLsFile() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "انتخاب فایل URLهای فعلی سایت (CSV / Excel / Sitemap XML)",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "CSV / Excel / Sitemap XML (*.csv;*.xlsx;*.xml)", Pattern: "*.csv;*.xlsx;*.xml"},
			{DisplayName: "Sitemap XML (*.xml)", Pattern: "*.xml"},
			{DisplayName: "CSV / Excel (*.csv;*.xlsx)", Pattern: "*.csv;*.xlsx"},
		},
	})
}

func (a *App) ImportStoreURLsFile(filePath string, replaceAll bool) (analytics.StoreURLImportResult, error) {
	return a.categorySEOService.ImportStoreURLsFile(a.runtimeCtx(), filePath, replaceAll)
}

func (a *App) ListStoreSiteURLs(limit int) (StoreSiteURLsResponse, error) {
	items, total, err := a.categorySEOService.ListStoreSiteURLs(a.runtimeCtx(), limit)
	if err != nil {
		return StoreSiteURLsResponse{}, err
	}
	return StoreSiteURLsResponse{Total: total, Items: items}, nil
}

func (a *App) ClearStoreSiteURLs() (int64, error) {
	return a.categorySEOService.ClearStoreSiteURLs(a.runtimeCtx())
}

func (a *App) SelectSERPFile() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "انتخاب فایل دستی نتایج SERP گوگل (CSV یا JSON)",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "فایل‌های CSV و JSON (*.csv;*.json)", Pattern: "*.csv;*.json"},
		},
	})
}

func (a *App) ImportSERPFile(filePath string) (analytics.SERPImportResult, error) {
	return a.categorySEOService.ImportSERPFile(a.runtimeCtx(), filePath)
}

func (a *App) FetchCategorySERPFromAPI(categoryID int64, maxKeywords int) (analytics.SERPImportResult, error) {
	return a.categorySEOService.FetchSERPFromAPI(a.runtimeCtx(), categoryID, maxKeywords)
}

func (a *App) GenerateCategoryContentBrief(categoryID int64, clusterName string, useAI bool) (analytics.CategoryContentBrief, error) {
	return a.categorySEOService.GenerateContentBrief(a.runtimeCtx(), categoryID, clusterName, useAI)
}

func (a *App) ListCategoryContentBriefs(categoryID int64, limit int) ([]analytics.CategoryContentBrief, error) {
	return a.categorySEOService.ListContentBriefs(a.runtimeCtx(), categoryID, limit)
}
