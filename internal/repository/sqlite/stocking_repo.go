package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/stocking"
	"medmarket-intelligence/internal/utils/textutil"
)

// StockingRepository پیاده‌سازی SQLite برای مدیریت «لیست محصولات جهت موجود کردن در سایت».
type StockingRepository struct {
	db *Database
}

// NewStockingRepository نمونه جدید مخزن لیست موجودی می‌سازد.
func NewStockingRepository(db *Database) *StockingRepository {
	return &StockingRepository{db: db}
}

func (r *StockingRepository) List(ctx context.Context, query stocking.ListQuery) (stocking.ListResult, error) {
	whereParts := []string{"p.is_merged = 0"}
	args := make([]any, 0, 8)

	if s := strings.TrimSpace(query.Search); s != "" {
		likeRaw := "%" + s + "%"
		likeNorm := "%" + textutil.NormalizePersian(s) + "%"
		whereParts = append(whereParts, "(p.name LIKE ? OR p.normalized_name LIKE ? OR p.brand LIKE ? OR sli.note LIKE ?)")
		args = append(args, likeRaw, likeNorm, likeRaw, likeRaw)
	}
	if st := strings.TrimSpace(query.Status); st != "" && st != "all" {
		whereParts = append(whereParts, "sli.status = ?")
		args = append(args, st)
	}
	if pr := strings.TrimSpace(query.Priority); pr != "" && pr != "all" {
		whereParts = append(whereParts, "sli.priority = ?")
		args = append(args, pr)
	}

	sqlQuery := `
		SELECT
			sli.id,
			sli.product_id,
			p.name,
			p.brand,
			COALESCE(c.name, ''),
			p.external_code,
			ps.buy_price,
			ps.sell_price,
			COALESCE(ps.stock_status, 'unknown'),
			COALESCE(ps.source_site, ''),
			psh.demand_score,
			psh.business_opportunity_score,
			CASE WHEN psh.id IS NOT NULL THEN psh.data_confidence_score ELSE NULL END,
			psh.avg_monthly_searches,
			psh.qoq_growth_pct,
			COALESCE(psh.trend_direction, 'insufficient_data'),
			` + latestCompetitionSubquery + `,
			sli.note,
			sli.priority,
			sli.status,
			sli.target_qty,
			sli.created_at,
			sli.updated_at
		FROM stocking_list_items sli
		INNER JOIN products p ON p.id = sli.product_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN product_sources ps ON ps.id = (
			SELECT MIN(s1.id) FROM product_sources s1 WHERE s1.product_id = p.id
		)
		LEFT JOIN product_scores_history psh ON psh.id = (
			SELECT psh2.id
			FROM product_scores_history psh2
			WHERE psh2.product_id = p.id
			ORDER BY psh2.calculated_at DESC, psh2.id DESC
			LIMIT 1
		)
		WHERE ` + strings.Join(whereParts, " AND ") + `
		ORDER BY
			CASE sli.priority WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END ASC,
			sli.updated_at DESC,
			sli.id DESC;
	`

	rows, err := r.db.DB().QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return stocking.ListResult{}, fmt.Errorf("خطا در خواندن لیست موجودکردن در سایت: %w", err)
	}
	defer rows.Close()

	res := stocking.ListResult{
		Items: make([]stocking.StockingItem, 0),
	}

	for rows.Next() {
		item, scanErr := scanStockingItem(rows)
		if scanErr != nil {
			return stocking.ListResult{}, scanErr
		}
		res.Items = append(res.Items, item)
	}
	if err := rows.Err(); err != nil {
		return stocking.ListResult{}, err
	}

	// شمارش کل واقعی آمار وضعیت‌ها روی کل لیست فعال
	_ = r.db.DB().QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN sli.status = 'planned' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sli.status = 'ordered' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sli.status = 'stocked' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sli.priority = 'high' THEN 1 ELSE 0 END), 0)
		FROM stocking_list_items sli
		INNER JOIN products p ON p.id = sli.product_id AND p.is_merged = 0;
	`).Scan(&res.TotalCount, &res.PlannedCount, &res.OrderedCount, &res.StockedCount, &res.HighCount)

	return res, nil
}

func (r *StockingRepository) ListProductIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT sli.product_id
		FROM stocking_list_items sli
		INNER JOIN products p ON p.id = sli.product_id AND p.is_merged = 0
		ORDER BY sli.id DESC;
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *StockingRepository) AddProducts(
	ctx context.Context,
	productIDs []int64,
	defaultNote string,
	priority string,
) (stocking.AddProductsResult, error) {
	priority = normalizeStockingPriority(priority)
	note := strings.TrimSpace(defaultNote)
	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	var out stocking.AddProductsResult
	if len(productIDs) == 0 {
		return out, nil
	}

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT OR IGNORE INTO stocking_list_items (product_id, note, priority, status, created_at, updated_at)
			SELECT id, ?, ?, 'planned', ?, ?
			FROM products
			WHERE id = ? AND is_merged = 0;
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		seen := make(map[int64]struct{}, len(productIDs))
		for _, pid := range productIDs {
			if pid <= 0 {
				continue
			}
			if _, dup := seen[pid]; dup {
				continue
			}
			seen[pid] = struct{}{}

			res, execErr := stmt.ExecContext(ctx, note, priority, nowStr, nowStr, pid)
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				out.AddedCount++
			} else {
				out.SkippedCount++
			}
		}

		_ = tx.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM stocking_list_items sli
			INNER JOIN products p ON p.id = sli.product_id AND p.is_merged = 0;
		`).Scan(&out.TotalInList)
		return nil
	})
	return out, err
}

func (r *StockingRepository) UpdateItem(ctx context.Context, req stocking.UpdateItemRequest) (stocking.StockingItem, error) {
	if req.ProductID <= 0 {
		return stocking.StockingItem{}, fmt.Errorf("شناسه محصول معتبر نیست")
	}

	priority := normalizeStockingPriority(req.Priority)
	status := normalizeStockingStatus(req.Status)
	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	var qty any
	if req.TargetQty != nil && *req.TargetQty >= 0 {
		qty = *req.TargetQty
	}

	res, err := r.db.DB().ExecContext(ctx, `
		UPDATE stocking_list_items
		SET note = ?, priority = ?, status = ?, target_qty = ?, updated_at = ?
		WHERE product_id = ?;
	`, strings.TrimSpace(req.Note), priority, status, qty, nowStr, req.ProductID)
	if err != nil {
		return stocking.StockingItem{}, fmt.Errorf("خطا در ذخیره نوت و وضعیت محصول: %w", err)
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return stocking.StockingItem{}, fmt.Errorf("محصول موردنظر در لیست موجودکردن یافت نشد")
	}

	row := r.db.DB().QueryRowContext(ctx, `
		SELECT
			sli.id,
			sli.product_id,
			p.name,
			p.brand,
			COALESCE(c.name, ''),
			p.external_code,
			ps.buy_price,
			ps.sell_price,
			COALESCE(ps.stock_status, 'unknown'),
			COALESCE(ps.source_site, ''),
			psh.demand_score,
			psh.business_opportunity_score,
			CASE WHEN psh.id IS NOT NULL THEN psh.data_confidence_score ELSE NULL END,
			psh.avg_monthly_searches,
			psh.qoq_growth_pct,
			COALESCE(psh.trend_direction, 'insufficient_data'),
			`+latestCompetitionSubquery+`,
			sli.note,
			sli.priority,
			sli.status,
			sli.target_qty,
			sli.created_at,
			sli.updated_at
		FROM stocking_list_items sli
		INNER JOIN products p ON p.id = sli.product_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN product_sources ps ON ps.id = (
			SELECT MIN(s1.id) FROM product_sources s1 WHERE s1.product_id = p.id
		)
		LEFT JOIN product_scores_history psh ON psh.id = (
			SELECT psh2.id
			FROM product_scores_history psh2
			WHERE psh2.product_id = p.id
			ORDER BY psh2.calculated_at DESC, psh2.id DESC
			LIMIT 1
		)
		WHERE sli.product_id = ?;
	`, req.ProductID)

	return scanStockingItem(row)
}

func (r *StockingRepository) RemoveProducts(ctx context.Context, productIDs []int64) (int64, error) {
	if len(productIDs) == 0 {
		return 0, nil
	}
	placeholders := make([]string, 0, len(productIDs))
	args := make([]any, 0, len(productIDs))
	for _, id := range productIDs {
		if id > 0 {
			placeholders = append(placeholders, "?")
			args = append(args, id)
		}
	}
	if len(args) == 0 {
		return 0, nil
	}
	res, err := r.db.DB().ExecContext(ctx, fmt.Sprintf(
		"DELETE FROM stocking_list_items WHERE product_id IN (%s);",
		strings.Join(placeholders, ","),
	), args...)
	if err != nil {
		return 0, fmt.Errorf("خطا در حذف محصولات از لیست موجودی: %w", err)
	}
	aff, _ := res.RowsAffected()
	return aff, nil
}

func (r *StockingRepository) ClearAll(ctx context.Context) (int64, error) {
	res, err := r.db.DB().ExecContext(ctx, "DELETE FROM stocking_list_items;")
	if err != nil {
		return 0, fmt.Errorf("خطا در پاک‌سازی لیست موجودی: %w", err)
	}
	aff, _ := res.RowsAffected()
	return aff, nil
}

func normalizeStockingPriority(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "high", "low":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "medium"
	}
}

func normalizeStockingStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ordered", "stocked":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "planned"
	}
}

func scanStockingItem(s rowScanner) (stocking.StockingItem, error) {
	var (
		it            stocking.StockingItem
		buyPrice      sql.NullInt64
		sellPrice     sql.NullInt64
		demandScore   sql.NullFloat64
		businessScore sql.NullFloat64
		confidence    sql.NullFloat64
		avgVol        sql.NullInt64
		qoq           sql.NullFloat64
		targetQty     sql.NullInt64
	)
	if err := s.Scan(
		&it.ID,
		&it.ProductID,
		&it.ProductName,
		&it.Brand,
		&it.CategoryName,
		&it.ExternalCode,
		&buyPrice,
		&sellPrice,
		&it.StockStatus,
		&it.SourceSite,
		&demandScore,
		&businessScore,
		&confidence,
		&avgVol,
		&qoq,
		&it.TrendDirection,
		&it.Competition,
		&it.Note,
		&it.Priority,
		&it.Status,
		&targetQty,
		&it.CreatedAt,
		&it.UpdatedAt,
	); err != nil {
		return stocking.StockingItem{}, err
	}
	if buyPrice.Valid {
		v := buyPrice.Int64
		it.BuyPrice = &v
	}
	if sellPrice.Valid {
		v := sellPrice.Int64
		it.SellPrice = &v
	}
	if demandScore.Valid {
		v := demandScore.Float64
		it.DemandScore = &v
	}
	if businessScore.Valid {
		v := businessScore.Float64
		it.BusinessOpportunityScore = &v
	}
	if confidence.Valid {
		v := confidence.Float64
		it.DataConfidenceScore = &v
	}
	if avgVol.Valid {
		v := avgVol.Int64
		it.AvgMonthlySearches = &v
	}
	if qoq.Valid {
		v := qoq.Float64
		it.QoQGrowthPct = &v
	}
	if targetQty.Valid {
		v := int(targetQty.Int64)
		it.TargetQty = &v
	}
	return it, nil
}
