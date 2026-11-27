package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/utils/textutil"
)

// ErrNoData نشان می‌دهد منبع خارجی داده‌ای برای این محصول نداشته است (هرگز خطا یا Failed نیست).
var ErrNoData = errors.New("no_data")

// StageError خطای ساختاریافته برای طبقه‌بندی دقیق در مرکز خطاها و تصمیم‌گیری Retry.
type StageError struct {
	Category  common.ErrorCategory
	Code      string
	Message   string
	Technical string
	Retryable bool
}

func (e *StageError) Error() string {
	return e.Message
}

// StageHandler قرارداد استاندارد هر مرحله مستقل در خط لوله پردازش (قابل توسعه در مرحله ۲ و ۳).
type StageHandler interface {
	Name() string
	Execute(ctx context.Context, item ops.JobItemView) error
}

// CatalogValidationStage مرحله محلی اعتبارسنجی نام، نرمال‌سازی و آماده بودن رکورد محصول.
type CatalogValidationStage struct {
	db *sqlite.Database
}

// NewCatalogValidationStage نمونه مرحله اعتبارسنجی کاتالوگ محلی را می‌سازد.
func NewCatalogValidationStage(db *sqlite.Database) *CatalogValidationStage {
	return &CatalogValidationStage{db: db}
}

func (s *CatalogValidationStage) Name() string {
	return "catalog_validate"
}

func (s *CatalogValidationStage) Execute(ctx context.Context, item ops.JobItemView) error {
	var name, normName string
	err := s.db.DB().QueryRowContext(ctx, `
		SELECT name, normalized_name FROM products WHERE id = ? AND is_merged = 0;
	`, item.ProductID).Scan(&name, &normName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &StageError{
				Category:  common.ErrCategoryDatabase,
				Code:      "PRODUCT_NOT_FOUND",
				Message:   "محصول موردنظر در دیتابیس یافت نشد یا ادغام شده است.",
				Retryable: false,
			}
		}
		return &StageError{
			Category:  common.ErrCategoryDatabase,
			Code:      "DB_READ_ERROR",
			Message:   "خطا در خواندن اطلاعات محصول از دیتابیس.",
			Technical: err.Error(),
			Retryable: true,
		}
	}

	expectedNorm := textutil.NormalizePersian(name)
	if expectedNorm == "" {
		return &StageError{
			Category:  common.ErrCategoryParsing,
			Code:      "EMPTY_PRODUCT_NAME",
			Message:   "نام محصول پس از نرمال‌سازی خالی است.",
			Retryable: false,
		}
	}

	if normName != expectedNorm {
		if _, err := s.db.DB().ExecContext(ctx, `
			UPDATE products
			SET normalized_name = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, expectedNorm, item.ProductID); err != nil {
			return &StageError{
				Category:  common.ErrCategoryDatabase,
				Code:      "DB_WRITE_ERROR",
				Message:   "خطا در به‌روزرسانی نام نرمال‌شده محصول.",
				Technical: err.Error(),
				Retryable: true,
			}
		}
	}

	return nil
}

// LocalKeywordSeedStage مرحله محلی ثبت نام اصلی محصول و کلمات اولیه واردشده در جدول keywords بدون تولید داده جعلی گوگل.
type LocalKeywordSeedStage struct {
	db *sqlite.Database
}

// NewLocalKeywordSeedStage نمونه مرحله آماده‌سازی کلمات کلیدی پایه را می‌سازد.
func NewLocalKeywordSeedStage(db *sqlite.Database) *LocalKeywordSeedStage {
	return &LocalKeywordSeedStage{db: db}
}

func (s *LocalKeywordSeedStage) Name() string {
	return "local_keyword_seed"
}

func (s *LocalKeywordSeedStage) Execute(ctx context.Context, item ops.JobItemView) error {
	var name, brand string
	if err := s.db.DB().QueryRowContext(ctx, `
		SELECT name, brand FROM products WHERE id = ? AND is_merged = 0;
	`, item.ProductID).Scan(&name, &brand); err != nil {
		return &StageError{
			Category:  common.ErrCategoryDatabase,
			Code:      "DB_READ_ERROR",
			Message:   "خطا در خواندن نام و برند محصول.",
			Technical: err.Error(),
			Retryable: true,
		}
	}

	var rawKeywords sql.NullString
	_ = s.db.DB().QueryRowContext(ctx, `
		SELECT GROUP_CONCAT(raw_keywords, ',')
		FROM product_sources
		WHERE product_id = ? AND TRIM(raw_keywords) <> '';
	`, item.ProductID).Scan(&rawKeywords)

	type seedCandidate struct {
		term    string
		kwType  string
		isBrand bool
		rel     float64
	}

	candidates := make([]seedCandidate, 0, 6)
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		candidates = append(candidates, seedCandidate{
			term:   trimmed,
			kwType: "primary",
			rel:    1.0,
		})
	}
	if b := strings.TrimSpace(brand); b != "" && strings.TrimSpace(name) != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(b)) {
		candidates = append(candidates, seedCandidate{
			term:    strings.TrimSpace(name) + " " + b,
			kwType:  "brand_combined",
			isBrand: true,
			rel:     0.9,
		})
	}

	if rawKeywords.Valid && strings.TrimSpace(rawKeywords.String) != "" {
		parts := strings.FieldsFunc(rawKeywords.String, func(r rune) bool {
			return r == ',' || r == '،' || r == ';' || r == '|' || r == '\n'
		})
		for _, p := range parts {
			term := strings.TrimSpace(p)
			if len([]rune(term)) < 2 {
				continue
			}
			candidates = append(candidates, seedCandidate{
				term:   term,
				kwType: "imported_seed",
				rel:    0.75,
			})
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		for _, cand := range candidates {
			norm := textutil.NormalizePersian(cand.term)
			if norm == "" {
				continue
			}

			lang := "fa"
			if isMostlyASCII(norm) {
				lang = "en"
			}
			brandInt := 0
			if cand.isBrand {
				brandInt = 1
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO keywords (term, normalized_term, language, keyword_type, is_brand_keyword)
				VALUES (?, ?, ?, ?, ?)
			`, cand.term, norm, lang, cand.kwType, brandInt); err != nil {
				return fmt.Errorf("خطا در درج کلیدواژه %q: %w", cand.term, err)
			}

			var kwID int64
			if err := tx.QueryRowContext(ctx, `
				SELECT id FROM keywords WHERE normalized_term = ? AND language = ?;
			`, norm, lang).Scan(&kwID); err != nil {
				return err
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO product_keywords (product_id, keyword_id, relevance_score, source_type)
				VALUES (?, ?, ?, 'local_prep')
			`, item.ProductID, kwID, cand.rel); err != nil {
				return err
			}
		}
		return nil
	})
}

func isMostlyASCII(s string) bool {
	asciiLetters := 0
	nonASCII := 0
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			asciiLetters++
		} else if r > 127 {
			nonASCII++
		}
	}
	return asciiLetters > 0 && nonASCII == 0
}