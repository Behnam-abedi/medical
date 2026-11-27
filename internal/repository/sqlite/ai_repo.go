package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	domainai "medmarket-intelligence/internal/domain/ai"
)

// AIRepository پیاده‌سازی SQLite برای تنظیمات AI، تاریخچه Append-Only تحلیل‌ها و دفتر کل مصرف بودجه.
type AIRepository struct {
	db *Database
}

// NewAIRepository نمونه جدید مخزن هوش مصنوعی را می‌سازد.
func NewAIRepository(db *Database) *AIRepository {
	return &AIRepository{db: db}
}

func (r *AIRepository) GetSettings(ctx context.Context) (domainai.Settings, error) {
	var (
		cfg        domainai.Settings
		enabledInt int
	)

	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			enabled, active_provider, model_name, custom_base_url,
			temperature, max_output_tokens, timeout_sec,
			monthly_budget_usd, max_run_cost_usd,
			input_price_per_1m, output_price_per_1m, COALESCE(updated_at, '')
		FROM ai_settings
		WHERE id = 1;
	`).Scan(
		&enabledInt,
		&cfg.ActiveProvider,
		&cfg.ModelName,
		&cfg.CustomBaseURL,
		&cfg.Temperature,
		&cfg.MaxOutputTokens,
		&cfg.TimeoutSec,
		&cfg.MonthlyBudgetUSD,
		&cfg.MaxRunCostUSD,
		&cfg.InputPricePer1M,
		&cfg.OutputPricePer1M,
		&cfg.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return domainai.DefaultSettings(), nil
		}
		return domainai.Settings{}, fmt.Errorf("خطا در خواندن تنظیمات هوش مصنوعی: %w", err)
	}

	cfg.Enabled = enabledInt == 1
	return cfg, nil
}

func (r *AIRepository) SaveSettings(ctx context.Context, cfg domainai.Settings) (domainai.Settings, error) {
	prov := strings.ToLower(strings.TrimSpace(cfg.ActiveProvider))
	switch prov {
	case domainai.ProviderOpenAI, domainai.ProviderGemini, domainai.ProviderOpenAICompatible:
	default:
		return domainai.Settings{}, fmt.Errorf("ارائه‌دهنده %q نامعتبر است", cfg.ActiveProvider)
	}

	model := strings.TrimSpace(cfg.ModelName)
	if model == "" {
		return domainai.Settings{}, fmt.Errorf("نام مدل هوش مصنوعی نمی‌تواند خالی باشد")
	}

	if cfg.Temperature < 0 {
		cfg.Temperature = 0
	}
	if cfg.Temperature > 1 {
		cfg.Temperature = 1
	}
	if cfg.MaxOutputTokens < 150 {
		cfg.MaxOutputTokens = 150
	}
	if cfg.MaxOutputTokens > 4096 {
		cfg.MaxOutputTokens = 4096
	}
	if cfg.TimeoutSec < 10 {
		cfg.TimeoutSec = 10
	}
	if cfg.TimeoutSec > 180 {
		cfg.TimeoutSec = 180
	}
	if cfg.MonthlyBudgetUSD < 0 {
		cfg.MonthlyBudgetUSD = 0
	}
	if cfg.MaxRunCostUSD < 0 {
		cfg.MaxRunCostUSD = 0
	}
	if cfg.InputPricePer1M < 0 {
		cfg.InputPricePer1M = 0
	}
	if cfg.OutputPricePer1M < 0 {
		cfg.OutputPricePer1M = 0
	}

	enabledInt := 0
	if cfg.Enabled {
		enabledInt = 1
	}
	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	_, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO ai_settings (
			id, enabled, active_provider, model_name, custom_base_url,
			temperature, max_output_tokens, timeout_sec,
			monthly_budget_usd, max_run_cost_usd,
			input_price_per_1m, output_price_per_1m, updated_at
		) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			enabled = excluded.enabled,
			active_provider = excluded.active_provider,
			model_name = excluded.model_name,
			custom_base_url = excluded.custom_base_url,
			temperature = excluded.temperature,
			max_output_tokens = excluded.max_output_tokens,
			timeout_sec = excluded.timeout_sec,
			monthly_budget_usd = excluded.monthly_budget_usd,
			max_run_cost_usd = excluded.max_run_cost_usd,
			input_price_per_1m = excluded.input_price_per_1m,
			output_price_per_1m = excluded.output_price_per_1m,
			updated_at = excluded.updated_at;
	`,
		enabledInt,
		prov,
		model,
		strings.TrimSpace(cfg.CustomBaseURL),
		cfg.Temperature,
		cfg.MaxOutputTokens,
		cfg.TimeoutSec,
		cfg.MonthlyBudgetUSD,
		cfg.MaxRunCostUSD,
		cfg.InputPricePer1M,
		cfg.OutputPricePer1M,
		nowStr,
	)
	if err != nil {
		return domainai.Settings{}, fmt.Errorf("خطا در ذخیره تنظیمات هوش مصنوعی: %w", err)
	}

	return r.GetSettings(ctx)
}

func (r *AIRepository) SaveAnalysis(ctx context.Context, rec domainai.AnalysisRecord) (domainai.AnalysisRecord, error) {
	status := strings.ToLower(strings.TrimSpace(rec.Status))
	if status != "completed" && status != "failed" {
		status = "failed"
	}
	verdict := normalizeDBVerdict(rec.MarketVerdict)
	promptVer := strings.TrimSpace(rec.PromptVersion)
	if promptVer == "" {
		promptVer = domainai.PromptVersionV1
	}
	snapJSON := strings.TrimSpace(rec.InputSnapshotJSON)
	if snapJSON == "" {
		snapJSON = "{}"
	}

	nowStr := strings.TrimSpace(rec.CreatedAt)
	if nowStr == "" {
		nowStr = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}

	buyersJSON := marshalStringSlice(rec.TargetBuyers)
	strengthsJSON := marshalStringSlice(rec.Strengths)
	risksJSON := marshalStringSlice(rec.Risks)
	actionsJSON := marshalStringSlice(rec.RecommendedActions)
	missingJSON := marshalStringSlice(rec.MissingDataNotes)

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO ai_analysis_history (
			product_id, provider, model_name, prompt_version, data_confidence_at_run,
			input_snapshot_json, status, market_verdict, executive_summary,
			target_buyers_json, strengths_json, risks_json, recommended_actions_json,
			missing_data_notes_json, prompt_tokens, completion_tokens, total_tokens,
			estimated_cost_usd, duration_ms, error_message, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`,
		rec.ProductID,
		rec.Provider,
		rec.ModelName,
		promptVer,
		rec.DataConfidenceAtRun,
		snapJSON,
		status,
		verdict,
		rec.ExecutiveSummary,
		buyersJSON,
		strengthsJSON,
		risksJSON,
		actionsJSON,
		missingJSON,
		rec.PromptTokens,
		rec.CompletionTokens,
		rec.TotalTokens,
		rec.EstimatedCostUSD,
		rec.DurationMs,
		rec.ErrorMessage,
		nowStr,
	)
	if err != nil {
		return rec, fmt.Errorf("خطا در ثبت تاریخچه تحلیل هوش مصنوعی محصول #%d: %w", rec.ProductID, err)
	}

	id, _ := res.LastInsertId()
	rec.ID = id
	rec.Status = status
	rec.MarketVerdict = verdict
	rec.PromptVersion = promptVer
	rec.CreatedAt = nowStr
	return rec, nil
}

func (r *AIRepository) RecordUsage(ctx context.Context, entry domainai.UsageLedgerEntry) error {
	status := "success"
	if strings.ToLower(strings.TrimSpace(entry.Status)) == "failed" {
		status = "failed"
	}

	var prodID sql.NullInt64
	if entry.ProductID != nil && *entry.ProductID > 0 {
		prodID = sql.NullInt64{Int64: *entry.ProductID, Valid: true}
	}

	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	_, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO ai_usage_ledger (
			product_id, batch_id, provider, model_name,
			prompt_tokens, completion_tokens, total_tokens,
			estimated_cost_usd, status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`,
		prodID,
		strings.TrimSpace(entry.BatchID),
		entry.Provider,
		entry.ModelName,
		entry.PromptTokens,
		entry.CompletionTokens,
		entry.TotalTokens,
		entry.EstimatedCostUSD,
		status,
		nowStr,
	)
	if err != nil {
		return fmt.Errorf("خطا در ثبت دفتر کل مصرف هوش مصنوعی: %w", err)
	}
	return nil
}

func (r *AIRepository) GetLatestAnalysis(ctx context.Context, productID int64) (*domainai.AnalysisRecord, error) {
	list, err := r.ListProductAnalyses(ctx, productID, 1)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return &list[0], nil
}

func (r *AIRepository) ListProductAnalyses(ctx context.Context, productID int64, limit int) ([]domainai.AnalysisRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			h.id, h.product_id, COALESCE(p.name, ''), h.provider, h.model_name,
			h.prompt_version, h.data_confidence_at_run, h.input_snapshot_json,
			h.status, h.market_verdict, h.executive_summary,
			h.target_buyers_json, h.strengths_json, h.risks_json,
			h.recommended_actions_json, h.missing_data_notes_json,
			h.prompt_tokens, h.completion_tokens, h.total_tokens,
			h.estimated_cost_usd, h.duration_ms, h.error_message, h.created_at
		FROM ai_analysis_history h
		LEFT JOIN products p ON p.id = h.product_id
		WHERE h.product_id = ?
		ORDER BY h.id DESC
		LIMIT ?;
	`, productID, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن تاریخچه تحلیل AI محصول #%d: %w", productID, err)
	}
	defer rows.Close()

	return scanAIAnalysisRows(rows)
}

func (r *AIRepository) ListRecentAnalyses(ctx context.Context, limit int) ([]domainai.AnalysisRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 40
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			h.id, h.product_id, COALESCE(p.name, ''), h.provider, h.model_name,
			h.prompt_version, h.data_confidence_at_run, h.input_snapshot_json,
			h.status, h.market_verdict, h.executive_summary,
			h.target_buyers_json, h.strengths_json, h.risks_json,
			h.recommended_actions_json, h.missing_data_notes_json,
			h.prompt_tokens, h.completion_tokens, h.total_tokens,
			h.estimated_cost_usd, h.duration_ms, h.error_message, h.created_at
		FROM ai_analysis_history h
		LEFT JOIN products p ON p.id = h.product_id
		ORDER BY h.id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن آخرین تحلیل‌های AI: %w", err)
	}
	defer rows.Close()

	return scanAIAnalysisRows(rows)
}

func (r *AIRepository) GetUsageSince(ctx context.Context, since time.Time) (float64, int, int, int64, int, error) {
	sinceStr := since.UTC().Format("2006-01-02T15:04:05.000Z")

	var (
		spentUSD float64
		calls    int
		failed   int
		tokens   int64
		allTime  int
	)

	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(estimated_cost_usd), 0),
			COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(total_tokens), 0)
		FROM ai_usage_ledger
		WHERE created_at >= ?;
	`, sinceStr).Scan(&spentUSD, &calls, &failed, &tokens)
	if err != nil {
		return 0, 0, 0, 0, 0, fmt.Errorf("خطا در محاسبه آمار مصرف ماهانه AI: %w", err)
	}

	_ = r.db.DB().QueryRowContext(ctx, `
		SELECT COUNT(*) FROM ai_analysis_history WHERE status = 'completed';
	`).Scan(&allTime)

	return spentUSD, calls, failed, tokens, allTime, nil
}

func scanAIAnalysisRows(rows *sql.Rows) ([]domainai.AnalysisRecord, error) {
	out := make([]domainai.AnalysisRecord, 0)
	for rows.Next() {
		var (
			rec           domainai.AnalysisRecord
			buyersJSON    string
			strengthsJSON string
			risksJSON     string
			actionsJSON   string
			missingJSON   string
		)
		if err := rows.Scan(
			&rec.ID,
			&rec.ProductID,
			&rec.ProductName,
			&rec.Provider,
			&rec.ModelName,
			&rec.PromptVersion,
			&rec.DataConfidenceAtRun,
			&rec.InputSnapshotJSON,
			&rec.Status,
			&rec.MarketVerdict,
			&rec.ExecutiveSummary,
			&buyersJSON,
			&strengthsJSON,
			&risksJSON,
			&actionsJSON,
			&missingJSON,
			&rec.PromptTokens,
			&rec.CompletionTokens,
			&rec.TotalTokens,
			&rec.EstimatedCostUSD,
			&rec.DurationMs,
			&rec.ErrorMessage,
			&rec.CreatedAt,
		); err != nil {
			return nil, err
		}

		rec.TargetBuyers = unmarshalStringSlice(buyersJSON)
		rec.Strengths = unmarshalStringSlice(strengthsJSON)
		rec.Risks = unmarshalStringSlice(risksJSON)
		rec.RecommendedActions = unmarshalStringSlice(actionsJSON)
		rec.MissingDataNotes = unmarshalStringSlice(missingJSON)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func marshalStringSlice(in []string) string {
	if len(in) == 0 {
		return "[]"
	}
	b, err := json.Marshal(in)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func unmarshalStringSlice(raw string) []string {
	out := make([]string, 0)
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func normalizeDBVerdict(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case domainai.VerdictStrongBuy,
		domainai.VerdictSelectiveBuy,
		domainai.VerdictMonitor,
		domainai.VerdictAvoid,
		domainai.VerdictInsufficientData:
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return domainai.VerdictInsufficientData
	}
}