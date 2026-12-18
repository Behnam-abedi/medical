package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/engine/scoring_engine"
)

// ScoringRepository پیاده‌سازی SQLite برای نسخه‌های امتیازدهی و ذخیره Append-Only تاریخچه Demand و Business Opportunity.
type ScoringRepository struct {
	db         *Database
	colsMu     sync.Mutex
	histCols   map[string]bool
	colsLoaded bool
}

// NewScoringRepository نمونه جدید مخزن امتیازدهی می‌سازد.
func NewScoringRepository(db *Database) *ScoringRepository {
	return &ScoringRepository{db: db}
}

func (r *ScoringRepository) GetActiveScoringVersion(ctx context.Context) (analytics.ScoringVersionConfig, error) {
	row := r.db.DB().QueryRowContext(ctx, `
		SELECT id, version_tag, formula_semver, weights_json, thresholds_json, description, is_active, COALESCE(created_at, '')
		FROM scoring_versions
		WHERE is_active = 1
		ORDER BY id DESC
		LIMIT 1;
	`)
	cfg, err := scanScoringVersionRow(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return scoring_engine.DefaultVersionConfig(), nil
		}
		return analytics.ScoringVersionConfig{}, fmt.Errorf("خطا در خواندن نسخه فعال امتیازدهی: %w", err)
	}
	return cfg, nil
}

func (r *ScoringRepository) GetScoringVersionByID(ctx context.Context, versionID int64) (analytics.ScoringVersionConfig, error) {
	row := r.db.DB().QueryRowContext(ctx, `
		SELECT id, version_tag, formula_semver, weights_json, thresholds_json, description, is_active, COALESCE(created_at, '')
		FROM scoring_versions
		WHERE id = ?;
	`, versionID)
	cfg, err := scanScoringVersionRow(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return analytics.ScoringVersionConfig{}, fmt.Errorf("نسخه امتیازدهی با شناسه %d یافت نشد", versionID)
		}
		return analytics.ScoringVersionConfig{}, err
	}
	return cfg, nil
}

func (r *ScoringRepository) ListScoringVersions(ctx context.Context) ([]analytics.ScoringVersionConfig, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, version_tag, formula_semver, weights_json, thresholds_json, description, is_active, COALESCE(created_at, '')
		FROM scoring_versions
		ORDER BY is_active DESC, id DESC;
	`)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن فهرست نسخه‌های امتیازدهی: %w", err)
	}
	defer rows.Close()

	list := make([]analytics.ScoringVersionConfig, 0)
	for rows.Next() {
		cfg, sErr := scanScoringVersionRows(rows)
		if sErr != nil {
			return nil, sErr
		}
		list = append(list, cfg)
	}
	return list, rows.Err()
}

func (r *ScoringRepository) CreateScoringVersion(ctx context.Context, req analytics.CreateScoringVersionRequest) (analytics.ScoringVersionConfig, error) {
	tag := strings.TrimSpace(req.VersionTag)
	if tag == "" {
		return analytics.ScoringVersionConfig{}, fmt.Errorf("برچسب نسخه امتیازدهی (Version Tag) الزامی است")
	}
	semver := strings.TrimSpace(req.FormulaSemver)
	if semver == "" {
		semver = "1.1.0"
	}

	demandW := req.Weights
	if len(demandW) == 0 {
		demandW = scoring_engine.DefaultDemandWeights()
	}
	bizW := req.BusinessWeights
	if len(bizW) == 0 {
		bizW = scoring_engine.DefaultBusinessWeights()
	}

	// اعتبارسنجی مثبت بودن مجموع وزن‌ها
	demandSum := 0.0
	for _, v := range demandW {
		if v < 0 {
			return analytics.ScoringVersionConfig{}, fmt.Errorf("وزن معیارهای امتیازدهی نمی‌تواند منفی باشد")
		}
		demandSum += v
	}
	if demandSum <= 0 {
		return analytics.ScoringVersionConfig{}, fmt.Errorf("مجموع وزن‌های Demand Score باید بزرگ‌تر از صفر باشد")
	}

	bizSum := 0.0
	for _, v := range bizW {
		if v < 0 {
			return analytics.ScoringVersionConfig{}, fmt.Errorf("وزن معیارهای فرصت تجاری نمی‌تواند منفی باشد")
		}
		bizSum += v
	}
	if bizSum <= 0 {
		return analytics.ScoringVersionConfig{}, fmt.Errorf("مجموع وزن‌های Business Opportunity Score باید بزرگ‌تر از صفر باشد")
	}

	thresholds := req.Thresholds
	if thresholds.MinConfidenceForScore <= 0 || thresholds.MinConfidenceForScore > 95 {
		thresholds.MinConfidenceForScore = 40
	}
	if thresholds.MinBaseVolumeForFullGrow <= 0 {
		thresholds.MinBaseVolumeForFullGrow = 200
	}
	if thresholds.VolumeDampingLogBase <= 1 {
		thresholds.VolumeDampingLogBase = 10
	}

	// ترکیب وزن‌های Demand و Business Opportunity (با پیشوند biz_) درون weights_json با حفظ کامل سازگاری
	combinedWeights := make(map[string]float64, len(demandW)+len(bizW))
	for k, v := range demandW {
		if !strings.HasPrefix(k, "biz_") {
			combinedWeights[k] = v
		}
	}
	for k, v := range bizW {
		key := k
		if !strings.HasPrefix(key, "biz_") {
			key = "biz_" + key
		}
		combinedWeights[key] = v
	}

	wBytes, _ := json.Marshal(combinedWeights)
	tBytes, _ := json.Marshal(thresholds)

	var createdID int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if req.Activate {
			if _, err := tx.ExecContext(ctx, "UPDATE scoring_versions SET is_active = 0;"); err != nil {
				return err
			}
		}
		activeInt := 0
		if req.Activate {
			activeInt = 1
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO scoring_versions (version_tag, formula_semver, weights_json, thresholds_json, description, is_active)
			VALUES (?, ?, ?, ?, ?, ?);
		`, tag, semver, string(wBytes), string(tBytes), strings.TrimSpace(req.Description), activeInt)
		if err != nil {
			return fmt.Errorf("خطا در ثبت نسخه جدید امتیازدهی (ممکن است نام نسخه تکراری باشد): %w", err)
		}
		createdID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return analytics.ScoringVersionConfig{}, err
	}

	return r.GetScoringVersionByID(ctx, createdID)
}

func (r *ScoringRepository) ActivateScoringVersion(ctx context.Context, versionID int64) (analytics.ScoringVersionConfig, error) {
	if _, err := r.GetScoringVersionByID(ctx, versionID); err != nil {
		return analytics.ScoringVersionConfig{}, err
	}

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE scoring_versions SET is_active = 0;"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE scoring_versions SET is_active = 1 WHERE id = ?;", versionID)
		return err
	})
	if err != nil {
		return analytics.ScoringVersionConfig{}, fmt.Errorf("خطا در فعال‌سازی نسخه #%d: %w", versionID, err)
	}

	return r.GetScoringVersionByID(ctx, versionID)
}

// LoadProductCommercialSnapshot آخرین قیمت خرید/فروش، وضعیت موجودی و تعداد منابع واقعی محصول را می‌خواند.
func (r *ScoringRepository) LoadProductCommercialSnapshot(ctx context.Context, productID int64) (analytics.ProductCommercialSnapshot, error) {
	var snap analytics.ProductCommercialSnapshot

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT buy_price, sell_price, stock_status
		FROM product_sources
		WHERE product_id = ?
		ORDER BY updated_at DESC, id DESC;
	`, productID)
	if err != nil {
		return snap, err
	}
	defer rows.Close()

	hasInStock := false
	hasOutOfStock := false
	for rows.Next() {
		var (
			buy, sell sql.NullInt64
			st        string
		)
		if scanErr := rows.Scan(&buy, &sell, &st); scanErr != nil {
			return snap, scanErr
		}
		snap.SourcesCount++
		if snap.BuyPrice == nil && buy.Valid && buy.Int64 > 0 {
			v := buy.Int64
			snap.BuyPrice = &v
		}
		if snap.SellPrice == nil && sell.Valid && sell.Int64 > 0 {
			v := sell.Int64
			snap.SellPrice = &v
		}
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "in_stock":
			hasInStock = true
		case "out_of_stock":
			hasOutOfStock = true
		}
	}
	if err := rows.Err(); err != nil {
		return snap, err
	}

	switch {
	case hasInStock:
		snap.StockStatus = "in_stock"
	case hasOutOfStock:
		snap.StockStatus = "out_of_stock"
	default:
		snap.StockStatus = "unknown"
	}

	return snap, nil
}

func (r *ScoringRepository) ListProductIDsForScoring(ctx context.Context, onlyWithMarketData bool, limit int) ([]int64, error) {
	if limit <= 0 || limit > 20000 {
		limit = 2000
	}

	var querySQL string
	if onlyWithMarketData {
		querySQL = `
			WITH eligible_products AS (
				SELECT DISTINCT pk.product_id
				FROM product_keywords pk
				INNER JOIN keyword_metrics_history kmh ON kmh.keyword_id = pk.keyword_id
				WHERE pk.is_excluded = 0 AND kmh.data_status = 'data_available'
				UNION
				SELECT DISTINCT t.product_id
				FROM trends_series_history t
				WHERE t.product_id IS NOT NULL AND t.data_status = 'data_available'
			)
			SELECT p.id
			FROM products p
			INNER JOIN eligible_products ep ON ep.product_id = p.id
			WHERE p.is_merged = 0
			ORDER BY p.id ASC
			LIMIT ?;
		`
	} else {
		querySQL = `
			SELECT p.id
			FROM products p
			WHERE p.is_merged = 0
			ORDER BY p.id ASC
			LIMIT ?;
		`
	}

	rows, err := r.db.DB().QueryContext(ctx, querySQL, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int64, 0, minInt(limit, 512))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SaveProductScore امتیازهای Demand و Business Opportunity را به‌صورت Append-Only ذخیره می‌کند.
func (r *ScoringRepository) SaveProductScore(ctx context.Context, res analytics.ProductScoreResult) (analytics.ProductScoreResult, error) {
	cols, err := r.loadHistoryColumns(ctx)
	if err != nil {
		return res, err
	}

	calcAt := res.CalculatedAt
	if calcAt.IsZero() {
		calcAt = time.Now().UTC()
		res.CalculatedAt = calcAt
	}

	excludedJSON, _ := json.Marshal(res.ExcludedFactors)
	factorsJSON, _ := json.Marshal(res.Factors)
	posJSON, _ := json.Marshal(res.PositiveReasons)
	negJSON, _ := json.Marshal(res.NegativeReasons)

	var scoreHistID int64
	tsStr := calcAt.UTC().Format("2006-01-02T15:04:05.000Z")

	err = r.db.WithTx(ctx, func(tx *sql.Tx) error {
		colNames := make([]string, 0, 15)
		placeholders := make([]string, 0, 15)
		args := make([]any, 0, 15)

		addCol := func(name string, val any) {
			if cols[name] {
				colNames = append(colNames, name)
				placeholders = append(placeholders, "?")
				args = append(args, val)
			}
		}

		addCol("product_id", res.ProductID)
		if res.SnapshotID != nil && *res.SnapshotID > 0 {
			addCol("snapshot_id", *res.SnapshotID)
		}
		versionID := res.ScoringVersionID
		if versionID <= 0 {
			versionID = 1
		}
		addCol("scoring_version_id", versionID)
		if res.DemandScore != nil {
			addCol("demand_score", *res.DemandScore)
		} else {
			addCol("demand_score", nil)
		}
		if res.BusinessOpportunityScore != nil {
			addCol("business_opportunity_score", *res.BusinessOpportunityScore)
		} else {
			addCol("business_opportunity_score", nil)
		}
		addCol("data_confidence_score", res.DataConfidence)
		addCol("trend_direction", res.TrendDirection)
		addCol("seasonality_status", res.SeasonalityStatus)

		if res.AvgMonthlySearches != nil {
			addCol("avg_monthly_searches", *res.AvgMonthlySearches)
		}
		if res.QoQGrowthPct != nil {
			addCol("qoq_growth_pct", *res.QoQGrowthPct)
		}
		if res.YoYGrowthPct != nil {
			addCol("yoy_growth_pct", *res.YoYGrowthPct)
		}
		if res.StabilityScore != nil {
			addCol("stability_score", *res.StabilityScore)
		}
		if res.PeakMonth != "" {
			addCol("peak_month", res.PeakMonth)
		}
		if res.Competition != "" {
			addCol("competition", res.Competition)
		}
		addCol("calculated_at", tsStr)

		insertSQL := fmt.Sprintf(
			"INSERT INTO product_scores_history (%s) VALUES (%s);",
			strings.Join(colNames, ", "),
			strings.Join(placeholders, ", "),
		)

		hRes, execErr := tx.ExecContext(ctx, insertSQL, args...)
		if execErr != nil {
			return fmt.Errorf("خطا در ثبت تاریخچه امتیاز محصول #%d: %w", res.ProductID, execErr)
		}
		scoreHistID, execErr = hRes.LastInsertId()
		if execErr != nil {
			return execErr
		}

		if _, detErr := tx.ExecContext(ctx, `
			INSERT INTO product_score_details (
				score_history_id, product_id, score_status, provider_name, geo_scope,
				available_weight_pct, excluded_factors_json, factors_breakdown_json,
				positive_reasons_json, negative_reasons_json, summary_text, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			scoreHistID,
			res.ProductID,
			res.ScoreStatus,
			res.ProviderName,
			res.GeoScope,
			res.AvailableWeightPct,
			string(excludedJSON),
			string(factorsJSON),
			string(posJSON),
			string(negJSON),
			res.SummaryText,
			tsStr,
		); detErr != nil {
			return fmt.Errorf("خطا در ثبت جزئیات ریزمعیارهای امتیاز تقاضا: %w", detErr)
		}

		if res.BusinessOpportunity != nil {
			biz := res.BusinessOpportunity
			bizExclJSON, _ := json.Marshal(biz.ExcludedFactors)
			bizFactJSON, _ := json.Marshal(biz.Factors)
			bizPosJSON, _ := json.Marshal(biz.PositiveReasons)
			bizNegJSON, _ := json.Marshal(biz.NegativeReasons)

			var marginNull sql.NullFloat64
			if biz.ProfitMarginPct != nil {
				marginNull = sql.NullFloat64{Float64: *biz.ProfitMarginPct, Valid: true}
			}

			if _, bizErr := tx.ExecContext(ctx, `
				INSERT INTO business_opportunity_details (
					score_history_id, product_id, opportunity_status, opportunity_tier,
					profit_margin_pct, available_weight_pct, excluded_factors_json,
					factors_breakdown_json, positive_reasons_json, negative_reasons_json,
					summary_text, created_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			`,
				scoreHistID,
				res.ProductID,
				biz.Status,
				biz.Tier,
				marginNull,
				biz.AvailableWeightPct,
				string(bizExclJSON),
				string(bizFactJSON),
				string(bizPosJSON),
				string(bizNegJSON),
				biz.SummaryText,
				tsStr,
			); bizErr != nil {
				return fmt.Errorf("خطا در ثبت جزئیات امتیاز فرصت تجاری: %w", bizErr)
			}
		}

		return nil
	})
	if err != nil {
		return res, err
	}

	res.ScoreHistoryID = scoreHistID
	return res, nil
}

func (r *ScoringRepository) GetLatestProductScore(ctx context.Context, productID int64) (*analytics.ProductScoreResult, error) {
	list, err := r.ListProductScoreHistory(ctx, productID, 1)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return &list[0], nil
}

func (r *ScoringRepository) ListProductScoreHistory(ctx context.Context, productID int64, limit int) ([]analytics.ProductScoreResult, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	cols, err := r.loadHistoryColumns(ctx)
	if err != nil {
		return nil, err
	}
	bizScoreSelect := "NULL"
	if cols["business_opportunity_score"] {
		bizScoreSelect = "psh.business_opportunity_score"
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			psh.id,
			psh.product_id,
			COALESCE(p.name, ''),
			psh.snapshot_id,
			psh.scoring_version_id,
			COALESCE(sv.version_tag, 'v1.0.0'),
			psh.demand_score,
			`+bizScoreSelect+`,
			psh.data_confidence_score,
			COALESCE(psh.trend_direction, 'insufficient_data'),
			COALESCE(psh.seasonality_status, 'insufficient_data'),
			COALESCE(psd.score_status, CASE WHEN psh.demand_score IS NOT NULL THEN 'scored' ELSE 'insufficient_data' END),
			COALESCE(psd.provider_name, ''),
			COALESCE(psd.geo_scope, ''),
			COALESCE(psd.available_weight_pct, 0),
			COALESCE(psd.excluded_factors_json, '[]'),
			COALESCE(psd.factors_breakdown_json, '[]'),
			COALESCE(psd.positive_reasons_json, '[]'),
			COALESCE(psd.negative_reasons_json, '[]'),
			COALESCE(psd.summary_text, ''),
			COALESCE(psd.created_at, ''),
			bod.opportunity_status,
			bod.opportunity_tier,
			bod.profit_margin_pct,
			bod.available_weight_pct,
			bod.excluded_factors_json,
			bod.factors_breakdown_json,
			bod.positive_reasons_json,
			bod.negative_reasons_json,
			bod.summary_text
		FROM product_scores_history psh
		LEFT JOIN products p ON p.id = psh.product_id
		LEFT JOIN scoring_versions sv ON sv.id = psh.scoring_version_id
		LEFT JOIN product_score_details psd ON psd.score_history_id = psh.id
		LEFT JOIN business_opportunity_details bod ON bod.score_history_id = psh.id
		WHERE psh.product_id = ?
		ORDER BY psh.id DESC
		LIMIT ?;
	`, productID, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن تاریخچه امتیاز محصول #%d: %w", productID, err)
	}
	defer rows.Close()

	out := make([]analytics.ProductScoreResult, 0)
	for rows.Next() {
		var (
			item         analytics.ProductScoreResult
			snapID       sql.NullInt64
			demandVal    sql.NullFloat64
			bizScoreVal  sql.NullFloat64
			excludedJSON string
			factorsJSON  string
			posJSON      string
			negJSON      string
			createdStr   string

			bodStatus  sql.NullString
			bodTier    sql.NullString
			bodMargin  sql.NullFloat64
			bodWeight  sql.NullFloat64
			bodExcl    sql.NullString
			bodFactors sql.NullString
			bodPos     sql.NullString
			bodNeg     sql.NullString
			bodSummary sql.NullString
		)
		if err := rows.Scan(
			&item.ScoreHistoryID,
			&item.ProductID,
			&item.ProductName,
			&snapID,
			&item.ScoringVersionID,
			&item.ScoringVersionTag,
			&demandVal,
			&bizScoreVal,
			&item.DataConfidence,
			&item.TrendDirection,
			&item.SeasonalityStatus,
			&item.ScoreStatus,
			&item.ProviderName,
			&item.GeoScope,
			&item.AvailableWeightPct,
			&excludedJSON,
			&factorsJSON,
			&posJSON,
			&negJSON,
			&item.SummaryText,
			&createdStr,
			&bodStatus,
			&bodTier,
			&bodMargin,
			&bodWeight,
			&bodExcl,
			&bodFactors,
			&bodPos,
			&bodNeg,
			&bodSummary,
		); err != nil {
			return nil, err
		}
		if snapID.Valid {
			v := snapID.Int64
			item.SnapshotID = &v
		}
		if demandVal.Valid {
			v := demandVal.Float64
			item.DemandScore = &v
		}
		if bizScoreVal.Valid {
			v := bizScoreVal.Float64
			item.BusinessOpportunityScore = &v
		}

		item.ExcludedFactors = make([]string, 0)
		item.Factors = make([]analytics.ScoreFactorBreakdown, 0)
		item.PositiveReasons = make([]string, 0)
		item.NegativeReasons = make([]string, 0)
		_ = json.Unmarshal([]byte(excludedJSON), &item.ExcludedFactors)
		_ = json.Unmarshal([]byte(factorsJSON), &item.Factors)
		_ = json.Unmarshal([]byte(posJSON), &item.PositiveReasons)
		_ = json.Unmarshal([]byte(negJSON), &item.NegativeReasons)

		if bodStatus.Valid {
			biz := &analytics.BusinessOpportunityBreakdown{
				Score:              item.BusinessOpportunityScore,
				Status:             bodStatus.String,
				Tier:               bodTier.String,
				AvailableWeightPct: bodWeight.Float64,
				ExcludedFactors:    make([]string, 0),
				Factors:            make([]analytics.ScoreFactorBreakdown, 0),
				PositiveReasons:    make([]string, 0),
				NegativeReasons:    make([]string, 0),
				SummaryText:        bodSummary.String,
			}
			if bodMargin.Valid {
				v := bodMargin.Float64
				biz.ProfitMarginPct = &v
			}
			if bodExcl.Valid {
				_ = json.Unmarshal([]byte(bodExcl.String), &biz.ExcludedFactors)
			}
			if bodFactors.Valid {
				_ = json.Unmarshal([]byte(bodFactors.String), &biz.Factors)
			}
			if bodPos.Valid {
				_ = json.Unmarshal([]byte(bodPos.String), &biz.PositiveReasons)
			}
			if bodNeg.Valid {
				_ = json.Unmarshal([]byte(bodNeg.String), &biz.NegativeReasons)
			}
			item.BusinessOpportunity = biz
		}

		if createdStr != "" {
			item.CalculatedAt = parseSQLiteTime(createdStr)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *ScoringRepository) loadHistoryColumns(ctx context.Context) (map[string]bool, error) {
	r.colsMu.Lock()
	defer r.colsMu.Unlock()
	if r.colsLoaded && len(r.histCols) > 0 {
		return r.histCols, nil
	}

	rows, err := r.db.DB().QueryContext(ctx, "PRAGMA table_info(product_scores_history);")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			dfltVal    sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltVal, &primaryKey); err != nil {
			return nil, err
		}
		cols[strings.ToLower(strings.TrimSpace(name))] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	r.histCols = cols
	r.colsLoaded = true
	return cols, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanScoringVersionRow(row *sql.Row) (analytics.ScoringVersionConfig, error) {
	return decodeScoringVersion(row)
}

func scanScoringVersionRows(rows *sql.Rows) (analytics.ScoringVersionConfig, error) {
	return decodeScoringVersion(rows)
}

func decodeScoringVersion(sc rowScanner) (analytics.ScoringVersionConfig, error) {
	var (
		cfg            analytics.ScoringVersionConfig
		weightsJSON    string
		thresholdsJSON string
		activeInt      int
	)
	if err := sc.Scan(
		&cfg.ID,
		&cfg.VersionTag,
		&cfg.FormulaSemver,
		&weightsJSON,
		&thresholdsJSON,
		&cfg.Description,
		&activeInt,
		&cfg.CreatedAt,
	); err != nil {
		return cfg, err
	}

	cfg.IsActive = activeInt == 1

	rawWeights := make(map[string]float64)
	_ = json.Unmarshal([]byte(weightsJSON), &rawWeights)

	cfg.Weights = make(map[string]float64)
	cfg.BusinessWeights = make(map[string]float64)
	for k, v := range rawWeights {
		if strings.HasPrefix(k, "biz_") {
			cfg.BusinessWeights[k] = v
		} else {
			cfg.Weights[k] = v
		}
	}
	if len(cfg.Weights) == 0 {
		cfg.Weights = scoring_engine.DefaultDemandWeights()
	}
	if len(cfg.BusinessWeights) == 0 {
		cfg.BusinessWeights = scoring_engine.DefaultBusinessWeights()
	}

	_ = json.Unmarshal([]byte(thresholdsJSON), &cfg.Thresholds)
	if cfg.Thresholds.MinConfidenceForScore <= 0 {
		cfg.Thresholds.MinConfidenceForScore = 40
	}
	if cfg.Thresholds.MinBaseVolumeForFullGrow <= 0 {
		cfg.Thresholds.MinBaseVolumeForFullGrow = 200
	}
	if cfg.Thresholds.VolumeDampingLogBase <= 1 {
		cfg.Thresholds.VolumeDampingLogBase = 10
	}
	return cfg, nil
}