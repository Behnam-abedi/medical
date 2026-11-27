package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/utils/textutil"
)

// HistoryRepository پیاده‌سازی SQLite برای ذخیره‌سازی Append-Only تاریخچه متریک‌ها، Trends و اسنپ‌شات‌ها.
type HistoryRepository struct {
	db *Database
}

// NewHistoryRepository نمونه جدید مخزن تاریخچه داده‌ها را می‌سازد.
func NewHistoryRepository(db *Database) *HistoryRepository {
	return &HistoryRepository{db: db}
}

func (r *HistoryRepository) CreateSnapshot(ctx context.Context, input analytics.CreateSnapshotInput) (analytics.DataSnapshot, error) {
	runType := strings.TrimSpace(input.RunType)
	if runType == "" {
		runType = "manual_update"
	}

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO data_snapshots (run_type, scope_summary, target_count, status)
		VALUES (?, ?, ?, 'running')
	`, runType, strings.TrimSpace(input.ScopeSummary), input.TargetCount)
	if err != nil {
		return analytics.DataSnapshot{}, fmt.Errorf("خطا در ایجاد Snapshot جدید: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return analytics.DataSnapshot{}, err
	}
	return r.GetSnapshot(ctx, id)
}

func (r *HistoryRepository) FinishSnapshot(ctx context.Context, input analytics.FinishSnapshotInput) (analytics.DataSnapshot, error) {
	status := input.Status
	if status == "" {
		status = common.StatusCompleted
	}

	_, err := r.db.DB().ExecContext(ctx, `
		UPDATE data_snapshots
		SET completed_count = ?,
		    no_data_count = ?,
		    failed_count = ?,
		    status = ?,
		    finished_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?
	`, input.CompletedCount, input.NoDataCount, input.FailedCount, string(status), input.SnapshotID)
	if err != nil {
		return analytics.DataSnapshot{}, fmt.Errorf("خطا در تکمیل Snapshot #%d: %w", input.SnapshotID, err)
	}
	return r.GetSnapshot(ctx, input.SnapshotID)
}

func (r *HistoryRepository) GetSnapshot(ctx context.Context, snapshotID int64) (analytics.DataSnapshot, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, run_type, scope_summary, target_count, completed_count,
		       no_data_count, failed_count, status, started_at, finished_at
		FROM data_snapshots
		WHERE id = ?;
	`, snapshotID)
	if err != nil {
		return analytics.DataSnapshot{}, err
	}
	defer rows.Close()

	list, err := scanSnapshots(rows)
	if err != nil {
		return analytics.DataSnapshot{}, err
	}
	if len(list) == 0 {
		return analytics.DataSnapshot{}, fmt.Errorf("اسنپ‌شات با شناسه %d یافت نشد", snapshotID)
	}
	return list[0], nil
}

func (r *HistoryRepository) ListSnapshots(ctx context.Context, limit int) ([]analytics.DataSnapshot, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, run_type, scope_summary, target_count, completed_count,
		       no_data_count, failed_count, status, started_at, finished_at
		FROM data_snapshots
		ORDER BY id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن لیست اسنپ‌شات‌ها: %w", err)
	}
	defer rows.Close()

	return scanSnapshots(rows)
}

// FindFreshKeywordMetricStatuses کلیدواژه‌هایی را که در همین Snapshot یا بازه CacheTTLHours قبلاً با موفقیت یا No Data دریافت شده‌اند برمی‌گرداند.
func (r *HistoryRepository) FindFreshKeywordMetricStatuses(
	ctx context.Context,
	keywordIDs []int64,
	providerName string,
	geoScope string,
	maxAgeHours int,
	snapshotID int64,
) (map[int64]common.DataStatus, error) {
	out := make(map[int64]common.DataStatus)
	if len(keywordIDs) == 0 || strings.TrimSpace(providerName) == "" {
		return out, nil
	}
	if maxAgeHours <= 0 && snapshotID <= 0 {
		return out, nil
	}

	placeholders := make([]string, len(keywordIDs))
	args := make([]any, 0, len(keywordIDs)+6)
	args = append(args, strings.TrimSpace(providerName), strings.TrimSpace(geoScope))
	for i, id := range keywordIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}

	freshConditions := make([]string, 0, 2)
	if snapshotID > 0 {
		freshConditions = append(freshConditions, "snapshot_id = ?")
		args = append(args, snapshotID)
	}
	if maxAgeHours > 0 {
		cutoff := time.Now().UTC().Add(-time.Duration(maxAgeHours) * time.Hour).Format("2006-01-02T15:04:05.000Z")
		freshConditions = append(freshConditions, "fetched_at >= ?")
		args = append(args, cutoff)
	}

	query := fmt.Sprintf(`
		SELECT kmh.keyword_id, kmh.data_status
		FROM keyword_metrics_history kmh
		INNER JOIN (
			SELECT keyword_id, MAX(id) AS max_id
			FROM keyword_metrics_history
			WHERE provider_name = ?
			  AND geo_scope = ?
			  AND data_status IN ('data_available', 'no_data')
			  AND keyword_id IN (%s)
			  AND (%s)
			GROUP BY keyword_id
		) latest ON latest.max_id = kmh.id;
	`, strings.Join(placeholders, ","), strings.Join(freshConditions, " OR "))

	rows, err := r.db.DB().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در بررسی کش کلمات کلیدی مشترک: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var kwID int64
		var statusStr string
		if err := rows.Scan(&kwID, &statusStr); err != nil {
			return nil, err
		}
		out[kwID] = common.DataStatus(statusStr)
	}
	return out, rows.Err()
}

func (r *HistoryRepository) SaveKeywordMetricsBatch(ctx context.Context, items []analytics.SaveKeywordMetricInput) (analytics.SaveMetricsBatchResult, error) {
	var result analytics.SaveMetricsBatchResult
	if len(items) == 0 {
		return result, nil
	}

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		findKwStmt, err := tx.PrepareContext(ctx, `
			SELECT id FROM keywords WHERE normalized_term = ? AND language = ?;
		`)
		if err != nil {
			return err
		}
		defer findKwStmt.Close()

		insertKwStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keywords (term, normalized_term, language, keyword_type, intent_type, is_brand_keyword)
			VALUES (?, ?, ?, 'imported_metric', 'unknown', 0)
		`)
		if err != nil {
			return err
		}
		defer insertKwStmt.Close()

		insertMetricStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keyword_metrics_history (
				keyword_id, snapshot_id, provider_name, provider_request_id, fetched_at,
				period_start, period_end, geo_scope, data_type, unit,
				data_nature, data_status, validity_status,
				avg_monthly_searches, competition, competition_index,
				top_bid_low, top_bid_high, raw_meta_json
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer insertMetricStmt.Close()

		insertMonthlyStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keyword_monthly_volumes (
				metric_history_id, keyword_id, year_month, search_volume, data_status
			) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(metric_history_id, year_month) DO NOTHING
		`)
		if err != nil {
			return err
		}
		defer insertMonthlyStmt.Close()

		for _, in := range items {
			provider := strings.TrimSpace(in.ProviderName)
			if provider == "" {
				return fmt.Errorf("نام منبع اطلاعات (provider_name) برای ذخیره تاریخچه الزامی است")
			}

			kwID := in.KeywordID
			if kwID <= 0 {
				term := strings.TrimSpace(in.Term)
				if term == "" {
					continue
				}
				norm := textutil.NormalizePersian(term)
				if norm == "" {
					continue
				}
				lang := strings.ToLower(strings.TrimSpace(in.Language))
				if lang == "" {
					if isASCIIKeyword(norm) {
						lang = "en"
					} else {
						lang = "fa"
					}
				}

				if scanErr := findKwStmt.QueryRowContext(ctx, norm, lang).Scan(&kwID); scanErr == nil {
					result.MatchedExistingKeywords++
				} else if scanErr == sql.ErrNoRows {
					kwRes, insErr := insertKwStmt.ExecContext(ctx, term, norm, lang)
					if insErr != nil {
						return fmt.Errorf("خطا در ایجاد کلیدواژه %q: %w", term, insErr)
					}
					kwID, insErr = kwRes.LastInsertId()
					if insErr != nil {
						return insErr
					}
					result.CreatedNewKeywords++
				} else {
					return scanErr
				}
			} else {
				result.MatchedExistingKeywords++
			}

			status := in.DataStatus
			if status == "" {
				if in.AvgMonthlySearches != nil {
					status = common.DataStatusAvailable
				} else {
					status = common.DataStatusNoData
				}
			}

			nature := in.DataNature
			if nature == "" {
				nature = common.DataNatureSourceEstimated
			}

			geoScope := strings.TrimSpace(in.GeoScope)
			if geoScope == "" {
				geoScope = "IR"
			}
			dataType := strings.TrimSpace(in.DataType)
			if dataType == "" {
				dataType = "search_volume"
			}
			unit := strings.TrimSpace(in.Unit)
			if unit == "" {
				unit = "searches_per_month"
			}
			validity := strings.TrimSpace(in.ValidityStatus)
			if validity == "" {
				if status == common.DataStatusFetchError {
					validity = "invalid"
				} else {
					validity = "valid"
				}
			}

			fetchedAt := in.FetchedAt
			if fetchedAt.IsZero() {
				fetchedAt = time.Now().UTC()
			}

			var (
				snapID  sql.NullInt64
				avgVol  sql.NullInt64
				compIdx sql.NullFloat64
				bidLow  sql.NullInt64
				bidHigh sql.NullInt64
				compStr string
			)
			if in.SnapshotID != nil && *in.SnapshotID > 0 {
				snapID = sql.NullInt64{Int64: *in.SnapshotID, Valid: true}
			}
			if status == common.DataStatusAvailable {
				result.DataAvailableCount++
				if in.AvgMonthlySearches != nil {
					avgVol = sql.NullInt64{Int64: *in.AvgMonthlySearches, Valid: true}
				}
				compStr = strings.ToLower(strings.TrimSpace(in.Competition))
				if in.CompetitionIndex != nil {
					compIdx = sql.NullFloat64{Float64: *in.CompetitionIndex, Valid: true}
				}
				if in.TopBidLow != nil {
					bidLow = sql.NullInt64{Int64: *in.TopBidLow, Valid: true}
				}
				if in.TopBidHigh != nil {
					bidHigh = sql.NullInt64{Int64: *in.TopBidHigh, Valid: true}
				}
			} else if status == common.DataStatusNoData {
				result.NoDataCount++
			} else {
				result.FetchErrorCount++
			}

			rawMeta := strings.TrimSpace(in.RawMetaJSON)
			if rawMeta == "" {
				rawMeta = "{}"
			}

			mRes, execErr := insertMetricStmt.ExecContext(
				ctx,
				kwID,
				snapID,
				provider,
				strings.TrimSpace(in.ProviderRequestID),
				fetchedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
				strings.TrimSpace(in.PeriodStart),
				strings.TrimSpace(in.PeriodEnd),
				geoScope,
				dataType,
				unit,
				string(nature),
				string(status),
				validity,
				avgVol,
				compStr,
				compIdx,
				bidLow,
				bidHigh,
				rawMeta,
			)
			if execErr != nil {
				return fmt.Errorf("خطا در ثبت تاریخچه متریک کلیدواژه #%d: %w", kwID, execErr)
			}

			metricHistoryID, idErr := mRes.LastInsertId()
			if idErr != nil {
				return idErr
			}
			result.SavedRecords++

			for _, mv := range in.MonthlyVolumes {
				ym := strings.TrimSpace(mv.YearMonth)
				if ym == "" {
					continue
				}
				mvStatus := mv.DataStatus
				if mvStatus == "" {
					if mv.SearchVolume != nil {
						mvStatus = common.DataStatusAvailable
					} else {
						mvStatus = common.DataStatusNoData
					}
				}
				var mvVol sql.NullInt64
				if mvStatus == common.DataStatusAvailable && mv.SearchVolume != nil {
					mvVol = sql.NullInt64{Int64: *mv.SearchVolume, Valid: true}
				}
				if _, mvErr := insertMonthlyStmt.ExecContext(ctx, metricHistoryID, kwID, ym, mvVol, string(mvStatus)); mvErr != nil {
					return fmt.Errorf("خطا در ثبت حجم ماهانه %s: %w", ym, mvErr)
				}
				result.SavedMonthlyPoints++
			}
		}

		return nil
	})

	return result, err
}

func (r *HistoryRepository) ListKeywordMetricHistory(ctx context.Context, keywordID int64, limit int) ([]analytics.KeywordMetricHistoryView, error) {
	if limit <= 0 || limit > 100 {
		limit = 24
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			kmh.id, kmh.keyword_id, COALESCE(k.term, ''), kmh.snapshot_id,
			kmh.provider_name, kmh.provider_request_id, kmh.fetched_at,
			kmh.period_start, kmh.period_end, kmh.geo_scope, kmh.data_type, kmh.unit,
			kmh.data_nature, kmh.data_status, kmh.validity_status,
			kmh.avg_monthly_searches, kmh.competition, kmh.competition_index,
			kmh.top_bid_low, kmh.top_bid_high, kmh.raw_meta_json
		FROM keyword_metrics_history kmh
		LEFT JOIN keywords k ON k.id = kmh.keyword_id
		WHERE kmh.keyword_id = ?
		ORDER BY kmh.fetched_at DESC, kmh.id DESC
		LIMIT ?;
	`, keywordID, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن تاریخچه متریک کلیدواژه: %w", err)
	}
	defer rows.Close()

	list := make([]analytics.KeywordMetricHistoryView, 0)
	for rows.Next() {
		var (
			v          analytics.KeywordMetricHistoryView
			snapID     sql.NullInt64
			fetchedStr string
			natureStr  string
			statusStr  string
			avgVol     sql.NullInt64
			compIdx    sql.NullFloat64
			bidLow     sql.NullInt64
			bidHigh    sql.NullInt64
		)
		if err := rows.Scan(
			&v.ID,
			&v.KeywordID,
			&v.Term,
			&snapID,
			&v.ProviderName,
			&v.ProviderRequestID,
			&fetchedStr,
			&v.PeriodStart,
			&v.PeriodEnd,
			&v.GeoScope,
			&v.DataType,
			&v.Unit,
			&natureStr,
			&statusStr,
			&v.ValidityStatus,
			&avgVol,
			&v.Competition,
			&compIdx,
			&bidLow,
			&bidHigh,
			&v.RawMetaJSON,
		); err != nil {
			return nil, err
		}
		if snapID.Valid {
			val := snapID.Int64
			v.SnapshotID = &val
		}
		v.FetchedAt = parseSQLiteTime(fetchedStr)
		v.DataNature = common.DataNature(natureStr)
		v.DataStatus = common.DataStatus(statusStr)
		if avgVol.Valid {
			val := avgVol.Int64
			v.AvgMonthlySearches = &val
		}
		if compIdx.Valid {
			val := compIdx.Float64
			v.CompetitionIndex = &val
		}
		if bidLow.Valid {
			val := bidLow.Int64
			v.TopBidLow = &val
		}
		if bidHigh.Valid {
			val := bidHigh.Int64
			v.TopBidHigh = &val
		}
		v.MonthlyVolumes = make([]analytics.KeywordMonthlyVolume, 0)
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range list {
		mvRows, mvErr := r.db.DB().QueryContext(ctx, `
			SELECT id, metric_history_id, keyword_id, year_month, search_volume, data_status
			FROM keyword_monthly_volumes
			WHERE metric_history_id = ?
			ORDER BY year_month ASC;
		`, list[i].ID)
		if mvErr != nil {
			return nil, mvErr
		}
		for mvRows.Next() {
			var (
				mv    analytics.KeywordMonthlyVolume
				vol   sql.NullInt64
				stStr string
			)
			if scanErr := mvRows.Scan(&mv.ID, &mv.MetricHistoryID, &mv.KeywordID, &mv.YearMonth, &vol, &stStr); scanErr != nil {
				_ = mvRows.Close()
				return nil, scanErr
			}
			if vol.Valid {
				val := vol.Int64
				mv.SearchVolume = &val
			}
			mv.DataStatus = common.DataStatus(stStr)
			list[i].MonthlyVolumes = append(list[i].MonthlyVolumes, mv)
		}
		if closeErr := mvRows.Close(); closeErr != nil {
			return nil, closeErr
		}
	}

	return list, nil
}

func (r *HistoryRepository) SaveTrendsSeriesBatch(ctx context.Context, items []analytics.SaveTrendsSeriesInput) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}

	saved := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		findKwStmt, err := tx.PrepareContext(ctx, `
			SELECT id FROM keywords WHERE normalized_term = ? AND language = ?;
		`)
		if err != nil {
			return err
		}
		defer findKwStmt.Close()

		insertKwStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keywords (term, normalized_term, language, keyword_type, intent_type, is_brand_keyword)
			VALUES (?, ?, ?, 'imported_trend', 'unknown', 0)
		`)
		if err != nil {
			return err
		}
		defer insertKwStmt.Close()

		insertTrendStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO trends_series_history (
				product_id, keyword_id, snapshot_id, provider_name,
				comparison_group_id, anchor_term, geo_scope,
				period_start, period_end, data_nature, data_status,
				points_json, fetched_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer insertTrendStmt.Close()

		for _, in := range items {
			groupID := strings.TrimSpace(in.ComparisonGroupID)
			if groupID == "" {
				return fmt.Errorf("ثبت داده Google Trends بدون شناسه گروه نرمال‌سازی (comparison_group_id) مجاز نیست")
			}
			provider := strings.TrimSpace(in.ProviderName)
			if provider == "" {
				return fmt.Errorf("نام منبع Google Trends الزامی است")
			}

			var prodID, kwID, snapID sql.NullInt64
			if in.ProductID != nil && *in.ProductID > 0 {
				prodID = sql.NullInt64{Int64: *in.ProductID, Valid: true}
			}
			if in.KeywordID != nil && *in.KeywordID > 0 {
				kwID = sql.NullInt64{Int64: *in.KeywordID, Valid: true}
			} else if strings.TrimSpace(in.Term) != "" {
				term := strings.TrimSpace(in.Term)
				norm := textutil.NormalizePersian(term)
				if norm != "" {
					lang := strings.ToLower(strings.TrimSpace(in.Language))
					if lang == "" {
						if isASCIIKeyword(norm) {
							lang = "en"
						} else {
							lang = "fa"
						}
					}
					var foundID int64
					if scanErr := findKwStmt.QueryRowContext(ctx, norm, lang).Scan(&foundID); scanErr == nil {
						kwID = sql.NullInt64{Int64: foundID, Valid: true}
					} else if scanErr == sql.ErrNoRows {
						res, insErr := insertKwStmt.ExecContext(ctx, term, norm, lang)
						if insErr != nil {
							return insErr
						}
						newID, _ := res.LastInsertId()
						kwID = sql.NullInt64{Int64: newID, Valid: true}
					} else {
						return scanErr
					}
				}
			}
			if in.SnapshotID != nil && *in.SnapshotID > 0 {
				snapID = sql.NullInt64{Int64: *in.SnapshotID, Valid: true}
			}

			geoScope := strings.TrimSpace(in.GeoScope)
			if geoScope == "" {
				geoScope = "IR"
			}
			nature := in.DataNature
			if nature == "" {
				nature = common.DataNatureRelativeIndex
			}
			status := in.DataStatus
			if status == "" {
				if len(in.Points) > 0 {
					status = common.DataStatusAvailable
				} else {
					status = common.DataStatusNoData
				}
			}

			pointsToSave := in.Points
			if status != common.DataStatusAvailable {
				pointsToSave = []analytics.TrendsPointValue{}
			}
			pointsBytes, mErr := json.Marshal(pointsToSave)
			if mErr != nil {
				return mErr
			}

			fetchedAt := in.FetchedAt
			if fetchedAt.IsZero() {
				fetchedAt = time.Now().UTC()
			}

			if _, execErr := insertTrendStmt.ExecContext(
				ctx,
				prodID,
				kwID,
				snapID,
				provider,
				groupID,
				strings.TrimSpace(in.AnchorTerm),
				geoScope,
				strings.TrimSpace(in.PeriodStart),
				strings.TrimSpace(in.PeriodEnd),
				string(nature),
				string(status),
				string(pointsBytes),
				fetchedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
			); execErr != nil {
				return fmt.Errorf("خطا در ثبت تاریخچه Trends: %w", execErr)
			}
			saved++
		}

		return nil
	})

	return saved, err
}

func (r *HistoryRepository) ListTrendsHistory(ctx context.Context, productID *int64, keywordID *int64, limit int) ([]analytics.TrendsSeriesView, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	whereParts := []string{"1 = 1"}
	args := make([]any, 0, 4)

	if productID != nil && *productID > 0 {
		whereParts = append(whereParts, `(
			t.product_id = ?
			OR t.keyword_id IN (SELECT pk.keyword_id FROM product_keywords pk WHERE pk.product_id = ? AND pk.is_excluded = 0)
		)`)
		args = append(args, *productID, *productID)
	}
	if keywordID != nil && *keywordID > 0 {
		whereParts = append(whereParts, "t.keyword_id = ?")
		args = append(args, *keywordID)
	}

	args = append(args, limit)
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			t.id, t.product_id, t.keyword_id, COALESCE(k.term, ''), t.snapshot_id,
			t.provider_name, t.comparison_group_id, t.anchor_term, t.geo_scope,
			t.period_start, t.period_end, t.data_nature, t.data_status,
			t.points_json, t.fetched_at
		FROM trends_series_history t
		LEFT JOIN keywords k ON k.id = t.keyword_id
		WHERE `+strings.Join(whereParts, " AND ")+`
		ORDER BY t.fetched_at DESC, t.id DESC
		LIMIT ?;
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن تاریخچه Trends: %w", err)
	}
	defer rows.Close()

	out := make([]analytics.TrendsSeriesView, 0)
	for rows.Next() {
		var (
			v          analytics.TrendsSeriesView
			prodID     sql.NullInt64
			kwID       sql.NullInt64
			snapID     sql.NullInt64
			natureStr  string
			statusStr  string
			pointsJSON string
			fetchedStr string
		)
		if err := rows.Scan(
			&v.ID,
			&prodID,
			&kwID,
			&v.Term,
			&snapID,
			&v.ProviderName,
			&v.ComparisonGroupID,
			&v.AnchorTerm,
			&v.GeoScope,
			&v.PeriodStart,
			&v.PeriodEnd,
			&natureStr,
			&statusStr,
			&pointsJSON,
			&fetchedStr,
		); err != nil {
			return nil, err
		}
		if prodID.Valid {
			val := prodID.Int64
			v.ProductID = &val
		}
		if kwID.Valid {
			val := kwID.Int64
			v.KeywordID = &val
		}
		if snapID.Valid {
			val := snapID.Int64
			v.SnapshotID = &val
		}
		v.DataNature = common.DataNature(natureStr)
		v.DataStatus = common.DataStatus(statusStr)
		v.FetchedAt = parseSQLiteTime(fetchedStr)
		v.Points = make([]analytics.TrendsPointValue, 0)
		_ = json.Unmarshal([]byte(pointsJSON), &v.Points)
		out = append(out, v)
	}

	return out, rows.Err()
}

func (r *HistoryRepository) CompareSnapshots(ctx context.Context, oldSnapshotID int64, newSnapshotID int64, limit int) (analytics.SnapshotComparisonResult, error) {
	if oldSnapshotID <= 0 || newSnapshotID <= 0 {
		return analytics.SnapshotComparisonResult{}, fmt.Errorf("شناسه‌های هر دو اسنپ‌شات برای مقایسه الزامی هستند")
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}

	oldSnap, err := r.GetSnapshot(ctx, oldSnapshotID)
	if err != nil {
		return analytics.SnapshotComparisonResult{}, err
	}
	newSnap, err := r.GetSnapshot(ctx, newSnapshotID)
	if err != nil {
		return analytics.SnapshotComparisonResult{}, err
	}

	type snapMetricRow struct {
		keywordID int64
		term      string
		provider  string
		geoScope  string
		status    string
		volume    *int64
	}

	loadSnapMetrics := func(snapID int64) (map[int64]snapMetricRow, error) {
		rows, qErr := r.db.DB().QueryContext(ctx, `
			SELECT kmh.keyword_id, COALESCE(k.term, ''), kmh.provider_name, kmh.geo_scope, kmh.data_status, kmh.avg_monthly_searches
			FROM keyword_metrics_history kmh
			LEFT JOIN keywords k ON k.id = kmh.keyword_id
			WHERE kmh.snapshot_id = ?
			ORDER BY kmh.id ASC;
		`, snapID)
		if qErr != nil {
			return nil, qErr
		}
		defer rows.Close()

		m := make(map[int64]snapMetricRow)
		for rows.Next() {
			var (
				row snapMetricRow
				vol sql.NullInt64
			)
			if sErr := rows.Scan(&row.keywordID, &row.term, &row.provider, &row.geoScope, &row.status, &vol); sErr != nil {
				return nil, sErr
			}
			if vol.Valid {
				val := vol.Int64
				row.volume = &val
			}
			m[row.keywordID] = row
		}
		return m, rows.Err()
	}

	oldMap, err := loadSnapMetrics(oldSnapshotID)
	if err != nil {
		return analytics.SnapshotComparisonResult{}, err
	}
	newMap, err := loadSnapMetrics(newSnapshotID)
	if err != nil {
		return analytics.SnapshotComparisonResult{}, err
	}

	res := analytics.SnapshotComparisonResult{
		OldSnapshot: oldSnap,
		NewSnapshot: newSnap,
		Items:       make([]analytics.SnapshotCompareItem, 0),
	}

	for kwID, oldRec := range oldMap {
		newRec, existsInNew := newMap[kwID]
		if !existsInNew {
			continue
		}

		item := analytics.SnapshotCompareItem{
			KeywordID:    kwID,
			Term:         newRec.term,
			ProviderName: newRec.provider,
			GeoScope:     newRec.geoScope,
			OldStatus:    oldRec.status,
			NewStatus:    newRec.status,
			OldVolume:    oldRec.volume,
			NewVolume:    newRec.volume,
		}

		if oldRec.provider != newRec.provider || oldRec.geoScope != newRec.geoScope {
			item.ChangeType = "incomparable"
		} else if oldRec.volume != nil && newRec.volume != nil {
			diff := *newRec.volume - *oldRec.volume
			item.DeltaAbs = &diff
			if *oldRec.volume > 0 {
				pct := math.Round((float64(diff)/float64(*oldRec.volume))*1000) / 10
				item.DeltaPct = &pct
			}
			switch {
			case diff > 0:
				item.ChangeType = "improved"
				res.ImprovedCount++
			case diff < 0:
				item.ChangeType = "declined"
				res.DeclinedCount++
			default:
				item.ChangeType = "unchanged"
				res.UnchangedCount++
			}
		} else {
			item.ChangeType = "status_changed"
		}

		res.Items = append(res.Items, item)
	}

	sort.Slice(res.Items, func(i, j int) bool {
		var absI, absJ int64
		if res.Items[i].DeltaAbs != nil {
			absI = *res.Items[i].DeltaAbs
			if absI < 0 {
				absI = -absI
			}
		}
		if res.Items[j].DeltaAbs != nil {
			absJ = *res.Items[j].DeltaAbs
			if absJ < 0 {
				absJ = -absJ
			}
		}
		if absI == absJ {
			return res.Items[i].KeywordID < res.Items[j].KeywordID
		}
		return absI > absJ
	})

	res.TotalCompared = len(res.Items)
	if len(res.Items) > limit {
		res.Items = res.Items[:limit]
	}

	return res, nil
}

func scanSnapshots(rows *sql.Rows) ([]analytics.DataSnapshot, error) {
	list := make([]analytics.DataSnapshot, 0)
	for rows.Next() {
		var (
			s           analytics.DataSnapshot
			statusStr   string
			startedStr  string
			finishedStr sql.NullString
		)
		if err := rows.Scan(
			&s.ID,
			&s.RunType,
			&s.ScopeSummary,
			&s.TargetCount,
			&s.CompletedCount,
			&s.NoDataCount,
			&s.FailedCount,
			&statusStr,
			&startedStr,
			&finishedStr,
		); err != nil {
			return nil, err
		}
		s.Status = common.ProcessingStatus(statusStr)
		s.StartedAt = parseSQLiteTime(startedStr)
		if finishedStr.Valid && finishedStr.String != "" {
			t := parseSQLiteTime(finishedStr.String)
			s.FinishedAt = &t
		}
		list = append(list, s)
	}
	return list, rows.Err()
}