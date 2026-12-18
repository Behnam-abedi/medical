package service

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"medmarket-intelligence/internal/repository/sqlite"
)

const (
	DeleteScopeExternalData         = "external_data"
	DeleteScopeProductsAndAnalytics = "products_and_analytics"
	DeleteScopeFactoryReset         = "factory_reset"
)

// ConfirmPhrasesByScope عبارت تأیید صریح الزامی برای هر سطح حذف را مشخص می‌کند.
var ConfirmPhrasesByScope = map[string]string{
	DeleteScopeExternalData:         "DELETE EXTERNAL DATA",
	DeleteScopeProductsAndAnalytics: "DELETE PRODUCTS",
	DeleteScopeFactoryReset:         "FACTORY RESET",
}

// BackupManifest متادیتای رسمی فایل بکاپ کامل (.zip) همراه با هش SHA-256 است.
type BackupManifest struct {
	AppName          string           `json:"appName"`
	AppVersion       string           `json:"appVersion"`
	BackupType       string           `json:"backupType"`
	CreatedAt        string           `json:"createdAt"`
	SchemaVersion    int64            `json:"schemaVersion"`
	DBFilename       string           `json:"dbFilename"`
	DBSha256         string           `json:"dbSha256"`
	SettingsFilename string           `json:"settingsFilename"`
	Counts           map[string]int64 `json:"counts"`
}

// SettingsExportPayload ساختار استاندارد Export/Import تنظیمات غیرحساس و نسخه‌های امتیازدهی.
type SettingsExportPayload struct {
	AppName         string                   `json:"appName"`
	ExportedAt      string                   `json:"exportedAt"`
	Note            string                   `json:"note"`
	AppSettings     []ExportedAppSetting     `json:"appSettings"`
	ScoringVersions []ExportedScoringVersion `json:"scoringVersions"`
}

// ExportedAppSetting یک رکورد تنظیم غیرحساس.
type ExportedAppSetting struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Category string `json:"category"`
}

// ExportedScoringVersion یک نسخه الگوریتم امتیازدهی و وزن‌های آن.
type ExportedScoringVersion struct {
	VersionTag     string `json:"versionTag"`
	FormulaSemver  string `json:"formulaSemver"`
	WeightsJSON    string `json:"weightsJson"`
	ThresholdsJSON string `json:"thresholdsJson"`
	Description    string `json:"description"`
	IsActive       bool   `json:"isActive"`
}

// BackupFileInfo مشخصات هر فایل بکاپ ذخیره‌شده در پوشه BackupsDir.
type BackupFileInfo struct {
	FileName   string `json:"fileName"`
	FilePath   string `json:"filePath"`
	BackupKind string `json:"backupKind"` // "full_zip" | "database" | "settings"
	SizeBytes  int64  `json:"sizeBytes"`
	ModifiedAt string `json:"modifiedAt"`
}

// BackupOperationResult خروجی شفاف عملیات بکاپ، بازیابی و تنظیمات.
type BackupOperationResult struct {
	Operation       string `json:"operation"`
	FilePath        string `json:"filePath"`
	SafetyBackup    string `json:"safetyBackup"`
	SizeBytes       int64  `json:"sizeBytes"`
	ImportedRecords int    `json:"importedRecords"`
	Message         string `json:"message"`
	DurationMs      int64  `json:"durationMs"`
}

// DeleteDataRequest درخواست صریح کاربر برای عملیات DELETE ALL DATA.
type DeleteDataRequest struct {
	Scope                    string `json:"scope"`
	ConfirmPhrase            string `json:"confirmPhrase"`
	CreateBackupBeforeDelete bool   `json:"createBackupBeforeDelete"`
}

// DeleteDataResult گزارش دقیق عملیات حذف ایمن شامل مسیر بکاپ قبل از حذف و تعداد ردیف‌های پاک‌شده.
type DeleteDataResult struct {
	Scope            string           `json:"scope"`
	SafetyBackupPath string           `json:"safetyBackupPath"`
	DeletedCounts    map[string]int64 `json:"deletedCounts"`
	Message          string           `json:"message"`
	ExecutedAt       string           `json:"executedAt"`
}

// BackupService مدیریت بکاپ کامل، بکاپ دیتابیس، تنظیمات و حذف ایمن اطلاعات را بر عهده دارد.
type BackupService struct {
	db         *sqlite.Database
	backupsDir string
	tempDir    string
	appVersion string
}

// NewBackupService نمونه جدید سرویس بکاپ و بازیابی می‌سازد.
func NewBackupService(db *sqlite.Database, backupsDir string, tempDir string, appVersion string) *BackupService {
	return &BackupService{
		db:         db,
		backupsDir: backupsDir,
		tempDir:    tempDir,
		appVersion: appVersion,
	}
}

// ListLocalBackups فهرست فایل‌های بکاپ موجود در پوشه BackupsDir را به ترتیب جدیدترین برمی‌گرداند.
func (s *BackupService) ListLocalBackups() ([]BackupFileInfo, error) {
	if err := os.MkdirAll(s.backupsDir, 0o750); err != nil {
		return nil, fmt.Errorf("خطا در دسترسی به پوشه بکاپ‌ها: %w", err)
	}

	entries, err := os.ReadDir(s.backupsDir)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن پوشه بکاپ‌ها: %w", err)
	}

	items := make([]BackupFileInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		var kind string
		switch ext {
		case ".zip":
			kind = "full_zip"
		case ".db":
			kind = "database"
		case ".json":
			kind = "settings"
		default:
			continue
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}

		items = append(items, BackupFileInfo{
			FileName:   name,
			FilePath:   filepath.Join(s.backupsDir, name),
			BackupKind: kind,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].ModifiedAt > items[j].ModifiedAt
	})

	return items, nil
}

// BackupDatabase یک فایل SQLite کامل و یکپارچه (با VACUUM INTO) در مسیر مشخص‌شده ذخیره می‌کند.
func (s *BackupService) BackupDatabase(ctx context.Context, outputPath string) (BackupOperationResult, error) {
	started := time.Now()
	target := strings.TrimSpace(outputPath)
	if target == "" {
		ts := time.Now().Format("20060102_150405")
		target = filepath.Join(s.backupsDir, fmt.Sprintf("medmarket_db_%s.db", ts))
	}
	if !strings.HasSuffix(strings.ToLower(target), ".db") {
		target += ".db"
	}

	if err := s.db.SnapshotTo(ctx, target); err != nil {
		return BackupOperationResult{}, err
	}

	info, err := os.Stat(target)
	if err != nil {
		return BackupOperationResult{}, err
	}

	s.recordAdminLog(ctx, "INFO", "backup_database", "پشتیبان‌گیری از دیتابیس با موفقیت انجام شد", map[string]any{
		"filePath":  target,
		"sizeBytes": info.Size(),
	})

	return BackupOperationResult{
		Operation:  "backup_database",
		FilePath:   target,
		SizeBytes:  info.Size(),
		Message:    "بکاپ یکپارچه دیتابیس با موفقیت ذخیره شد.",
		DurationMs: time.Since(started).Milliseconds(),
	}, nil
}

// RestoreDatabase فایل دیتابیس انتخاب‌شده را اعتبارسنجی کرده، ابتدا بکاپ ایمنی می‌گیرد و سپس بازیابی می‌کند.
func (s *BackupService) RestoreDatabase(ctx context.Context, sourcePath string) (BackupOperationResult, error) {
	started := time.Now()
	cleaned := strings.TrimSpace(sourcePath)
	if cleaned == "" {
		return BackupOperationResult{}, fmt.Errorf("مسیر فایل دیتابیس برای بازیابی مشخص نشده است")
	}

	if err := sqlite.ValidateSQLiteFile(ctx, cleaned); err != nil {
		return BackupOperationResult{}, err
	}

	safetyPath := filepath.Join(
		s.backupsDir,
		fmt.Sprintf("auto_pre_restore_%s.db", time.Now().Format("20060102_150405")),
	)
	if err := s.db.SnapshotTo(ctx, safetyPath); err != nil {
		return BackupOperationResult{}, fmt.Errorf("عملیات بازیابی متوقف شد؛ خطا در تهیه بکاپ ایمنی قبل از بازیابی: %w", err)
	}

	if err := s.db.ReplaceDatabaseFile(ctx, cleaned); err != nil {
		return BackupOperationResult{}, err
	}

	info, _ := os.Stat(cleaned)
	var size int64
	if info != nil {
		size = info.Size()
	}

	s.recordAdminLog(ctx, "WARN", "restore_database", "بازیابی دیتابیس انجام شد", map[string]any{
		"sourcePath":   cleaned,
		"safetyBackup": safetyPath,
	})

	return BackupOperationResult{
		Operation:    "restore_database",
		FilePath:     cleaned,
		SafetyBackup: safetyPath,
		SizeBytes:    size,
		Message:      "دیتابیس با موفقیت بازیابی شد و بکاپ ایمنی از نسخه قبلی نگهداری گردید.",
		DurationMs:   time.Since(started).Milliseconds(),
	}, nil
}

// ExportFullBackup بکاپ کامل ZIP شامل دیتابیس یکپارچه، تنظیمات JSON و Manifest دارای هش SHA-256 می‌سازد.
func (s *BackupService) ExportFullBackup(ctx context.Context, outputPath string) (BackupOperationResult, error) {
	started := time.Now()
	target := strings.TrimSpace(outputPath)
	if target == "" {
		ts := time.Now().Format("20060102_150405")
		target = filepath.Join(s.backupsDir, fmt.Sprintf("medmarket_full_backup_%s.zip", ts))
	}
	if !strings.HasSuffix(strings.ToLower(target), ".zip") {
		target += ".zip"
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در ایجاد پوشه بکاپ کامل: %w", err)
	}
	if err := os.MkdirAll(s.tempDir, 0o750); err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در ایجاد پوشه موقت: %w", err)
	}

	tempDBPath := filepath.Join(s.tempDir, fmt.Sprintf("full_snap_%d.db", time.Now().UnixNano()))
	defer os.Remove(tempDBPath)

	if err := s.db.SnapshotTo(ctx, tempDBPath); err != nil {
		return BackupOperationResult{}, err
	}

	dbHash, err := fileSHA256(tempDBPath)
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در محاسبه هش SHA-256 دیتابیس: %w", err)
	}

	settingsPayload, err := s.buildSettingsPayload(ctx)
	if err != nil {
		return BackupOperationResult{}, err
	}
	settingsBytes, err := json.MarshalIndent(settingsPayload, "", "  ")
	if err != nil {
		return BackupOperationResult{}, err
	}

	dbStatus, err := s.db.Status(ctx)
	if err != nil {
		return BackupOperationResult{}, err
	}

	manifest := BackupManifest{
		AppName:          "MedMarket Intelligence",
		AppVersion:       s.appVersion,
		BackupType:       "full_backup",
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
		SchemaVersion:    dbStatus.SchemaVersion,
		DBFilename:       "medmarket.db",
		DBSha256:         dbHash,
		SettingsFilename: "settings.json",
		Counts:           s.collectTableCounts(ctx),
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return BackupOperationResult{}, err
	}

	tempZip := target + ".tmp"
	_ = os.Remove(tempZip)

	zipFile, err := os.Create(tempZip)
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در ساخت فایل ZIP بکاپ: %w", err)
	}

	zw := zip.NewWriter(zipFile)

	if err := addBytesToZip(zw, "manifest.json", manifestBytes); err != nil {
		_ = zw.Close()
		_ = zipFile.Close()
		_ = os.Remove(tempZip)
		return BackupOperationResult{}, err
	}
	if err := addBytesToZip(zw, "settings.json", settingsBytes); err != nil {
		_ = zw.Close()
		_ = zipFile.Close()
		_ = os.Remove(tempZip)
		return BackupOperationResult{}, err
	}
	if err := addFileToZip(zw, "medmarket.db", tempDBPath); err != nil {
		_ = zw.Close()
		_ = zipFile.Close()
		_ = os.Remove(tempZip)
		return BackupOperationResult{}, err
	}

	if err := zw.Close(); err != nil {
		_ = zipFile.Close()
		_ = os.Remove(tempZip)
		return BackupOperationResult{}, err
	}
	if err := zipFile.Close(); err != nil {
		_ = os.Remove(tempZip)
		return BackupOperationResult{}, err
	}

	_ = os.Remove(target)
	if err := os.Rename(tempZip, target); err != nil {
		_ = os.Remove(tempZip)
		return BackupOperationResult{}, fmt.Errorf("خطا در ذخیره نهایی فایل بکاپ کامل: %w", err)
	}

	info, err := os.Stat(target)
	if err != nil {
		return BackupOperationResult{}, err
	}

	s.recordAdminLog(ctx, "INFO", "export_full_backup", "بکاپ کامل سامانه (ZIP) ایجاد شد", map[string]any{
		"filePath":  target,
		"sizeBytes": info.Size(),
		"sha256":    dbHash,
	})

	return BackupOperationResult{
		Operation:  "export_full_backup",
		FilePath:   target,
		SizeBytes:  info.Size(),
		Message:    "بکاپ کامل شامل تمام محصولات، تاریخچه، تنظیمات و وضعیت پردازش‌ها با موفقیت ذخیره شد.",
		DurationMs: time.Since(started).Milliseconds(),
	}, nil
}

// ImportFullBackup فایل بکاپ کامل ZIP را راستی‌آزمایی (Manifest + SHA-256) کرده و پس از بکاپ ایمنی، بازیابی می‌کند.
func (s *BackupService) ImportFullBackup(ctx context.Context, zipPath string) (BackupOperationResult, error) {
	started := time.Now()
	cleaned := strings.TrimSpace(zipPath)
	if cleaned == "" {
		return BackupOperationResult{}, fmt.Errorf("مسیر فایل بکاپ کامل انتخاب نشده است")
	}

	zr, err := zip.OpenReader(cleaned)
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("فایل انتخاب‌شده یک آرشیو ZIP معتبر نیست: %w", err)
	}
	defer zr.Close()

	var (
		manifestFile *zip.File
		dbFile       *zip.File
	)
	for _, f := range zr.File {
		base := filepath.Base(f.Name)
		if base != f.Name || strings.Contains(f.Name, "..") {
			continue
		}
		switch base {
		case "manifest.json":
			manifestFile = f
		case "medmarket.db":
			dbFile = f
		}
	}

	if manifestFile == nil || dbFile == nil {
		return BackupOperationResult{}, fmt.Errorf("ساختار بکاپ کامل نامعتبر است (فایل manifest.json یا medmarket.db وجود ندارد)")
	}

	manifestReader, err := manifestFile.Open()
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در خواندن manifest.json: %w", err)
	}
	manifestRaw, err := io.ReadAll(io.LimitReader(manifestReader, 2*1024*1024))
	_ = manifestReader.Close()
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در خواندن محتوای manifest.json: %w", err)
	}

	var manifest BackupManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return BackupOperationResult{}, fmt.Errorf("ساختار manifest.json خراب است: %w", err)
	}
	if manifest.BackupType != "full_backup" {
		return BackupOperationResult{}, fmt.Errorf("نوع فایل بکاپ نامعتبر است: %q", manifest.BackupType)
	}

	if err := os.MkdirAll(s.tempDir, 0o750); err != nil {
		return BackupOperationResult{}, err
	}
	extractedDB := filepath.Join(s.tempDir, fmt.Sprintf("restore_full_%d.db", time.Now().UnixNano()))
	defer os.Remove(extractedDB)

	dbReader, err := dbFile.Open()
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در استخراج دیتابیس از بکاپ: %w", err)
	}
	outDB, err := os.OpenFile(extractedDB, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		_ = dbReader.Close()
		return BackupOperationResult{}, err
	}
	if _, err := io.Copy(outDB, dbReader); err != nil {
		_ = outDB.Close()
		_ = dbReader.Close()
		return BackupOperationResult{}, fmt.Errorf("خطا در استخراج فایل دیتابیس: %w", err)
	}
	_ = outDB.Close()
	_ = dbReader.Close()

	if manifest.DBSha256 != "" {
		actualHash, hashErr := fileSHA256(extractedDB)
		if hashErr != nil {
			return BackupOperationResult{}, hashErr
		}
		if !strings.EqualFold(actualHash, manifest.DBSha256) {
			return BackupOperationResult{}, fmt.Errorf("عدم تطابق هش SHA-256؛ فایل بکاپ آسیب دیده یا دستکاری شده است")
		}
	}

	if err := sqlite.ValidateSQLiteFile(ctx, extractedDB); err != nil {
		return BackupOperationResult{}, err
	}

	safetyPath := filepath.Join(
		s.backupsDir,
		fmt.Sprintf("auto_pre_full_restore_%s.zip", time.Now().Format("20060102_150405")),
	)
	if _, err := s.ExportFullBackup(ctx, safetyPath); err != nil {
		return BackupOperationResult{}, fmt.Errorf("بازیابی متوقف شد؛ خطا در تهیه بکاپ ایمنی پیش از بازیابی: %w", err)
	}

	if err := s.db.ReplaceDatabaseFile(ctx, extractedDB); err != nil {
		return BackupOperationResult{}, err
	}

	info, _ := os.Stat(cleaned)
	var size int64
	if info != nil {
		size = info.Size()
	}

	s.recordAdminLog(ctx, "WARN", "import_full_backup", "بکاپ کامل سامانه با موفقیت بازیابی شد", map[string]any{
		"sourceZip":    cleaned,
		"safetyBackup": safetyPath,
		"backupDate":   manifest.CreatedAt,
	})

	return BackupOperationResult{
		Operation:    "import_full_backup",
		FilePath:     cleaned,
		SafetyBackup: safetyPath,
		SizeBytes:    size,
		Message:      "بکاپ کامل با موفقیت بازیابی شد و یک بکاپ ایمنی از وضعیت قبلی ذخیره گردید.",
		DurationMs:   time.Since(started).Milliseconds(),
	}, nil
}

// ExportSettings تنظیمات غیرحساس و نسخه‌های الگوریتم امتیازدهی را در قالب JSON ذخیره می‌کند.
func (s *BackupService) ExportSettings(ctx context.Context, outputPath string) (BackupOperationResult, error) {
	started := time.Now()
	target := strings.TrimSpace(outputPath)
	if target == "" {
		ts := time.Now().Format("20060102_150405")
		target = filepath.Join(s.backupsDir, fmt.Sprintf("medmarket_settings_%s.json", ts))
	}
	if !strings.HasSuffix(strings.ToLower(target), ".json") {
		target += ".json"
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return BackupOperationResult{}, err
	}

	payload, err := s.buildSettingsPayload(ctx)
	if err != nil {
		return BackupOperationResult{}, err
	}

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return BackupOperationResult{}, err
	}

	if err := os.WriteFile(target, data, 0o640); err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در نوشتن فایل تنظیمات: %w", err)
	}

	s.recordAdminLog(ctx, "INFO", "export_settings", "خروجی تنظیمات غیرحساس ذخیره شد", map[string]any{
		"filePath":        target,
		"settingsCount":   len(payload.AppSettings),
		"scoringVersions": len(payload.ScoringVersions),
	})

	return BackupOperationResult{
		Operation:       "export_settings",
		FilePath:        target,
		SizeBytes:       int64(len(data)),
		ImportedRecords: len(payload.AppSettings) + len(payload.ScoringVersions),
		Message:         "فایل تنظیمات غیرحساس و وزن‌های امتیازدهی با موفقیت ذخیره شد.",
		DurationMs:      time.Since(started).Milliseconds(),
	}, nil
}

// ImportSettings فایل تنظیمات JSON را اعتبارسنجی و درون یک تراکنش اتمیک اعمال می‌کند.
func (s *BackupService) ImportSettings(ctx context.Context, sourcePath string) (BackupOperationResult, error) {
	started := time.Now()
	cleaned := strings.TrimSpace(sourcePath)
	if cleaned == "" {
		return BackupOperationResult{}, fmt.Errorf("مسیر فایل تنظیمات مشخص نشده است")
	}

	raw, err := os.ReadFile(cleaned)
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در خواندن فایل تنظیمات: %w", err)
	}

	var payload SettingsExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return BackupOperationResult{}, fmt.Errorf("فرمت فایل تنظیمات JSON نامعتبر است: %w", err)
	}
	if len(payload.AppSettings) == 0 && len(payload.ScoringVersions) == 0 {
		return BackupOperationResult{}, fmt.Errorf("فایل انتخاب‌شده فاقد هرگونه تنظیمات معتبر است")
	}

	applied := 0
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		for _, item := range payload.AppSettings {
			key := strings.TrimSpace(item.Key)
			if key == "" || isSensitiveKeyName(key) {
				continue
			}
			cat := strings.TrimSpace(item.Category)
			if cat == "" {
				cat = "general"
			}
			if _, execErr := tx.ExecContext(ctx, `
				INSERT INTO app_settings (key, value, category, updated_at)
				VALUES (?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
				ON CONFLICT(key) DO UPDATE SET
					value = excluded.value,
					category = excluded.category,
					updated_at = excluded.updated_at
			`, key, item.Value, cat); execErr != nil {
				return execErr
			}
			applied++
		}

		hasActive := false
		for _, sv := range payload.ScoringVersions {
			if sv.IsActive {
				hasActive = true
				break
			}
		}
		if hasActive {
			if _, execErr := tx.ExecContext(ctx, "UPDATE scoring_versions SET is_active = 0;"); execErr != nil {
				return execErr
			}
		}

		for _, sv := range payload.ScoringVersions {
			tag := strings.TrimSpace(sv.VersionTag)
			if tag == "" {
				continue
			}
			activeInt := 0
			if sv.IsActive {
				activeInt = 1
			}
			if _, execErr := tx.ExecContext(ctx, `
				INSERT INTO scoring_versions (version_tag, formula_semver, weights_json, thresholds_json, description, is_active)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT(version_tag) DO UPDATE SET
					formula_semver = excluded.formula_semver,
					weights_json = excluded.weights_json,
					thresholds_json = excluded.thresholds_json,
					description = excluded.description,
					is_active = excluded.is_active
			`, tag, sv.FormulaSemver, sv.WeightsJSON, sv.ThresholdsJSON, sv.Description, activeInt); execErr != nil {
				return execErr
			}
			applied++
		}

		return nil
	})
	if err != nil {
		return BackupOperationResult{}, fmt.Errorf("خطا در اعمال تنظیمات واردشده: %w", err)
	}

	s.recordAdminLog(ctx, "INFO", "import_settings", "تنظیمات از فایل JSON وارد و اعمال شد", map[string]any{
		"sourcePath":     cleaned,
		"appliedRecords": applied,
	})

	return BackupOperationResult{
		Operation:       "import_settings",
		FilePath:        cleaned,
		SizeBytes:       int64(len(raw)),
		ImportedRecords: applied,
		Message:         "تنظیمات با موفقیت وارد و اعمال شدند.",
		DurationMs:      time.Since(started).Milliseconds(),
	}, nil
}

// DeleteAllData عملیات DELETE ALL DATA را در ۳ سطح کاملاً مجزا با تأیید صریح، بکاپ اختیاری قبل از حذف و ثبت لاگ اجرا می‌کند.
func (s *BackupService) DeleteAllData(ctx context.Context, req DeleteDataRequest) (DeleteDataResult, error) {
	expectedPhrase, ok := ConfirmPhrasesByScope[req.Scope]
	if !ok {
		return DeleteDataResult{}, fmt.Errorf("سطح حذف انتخاب‌شده (%q) نامعتبر است", req.Scope)
	}

	if strings.TrimSpace(req.ConfirmPhrase) != expectedPhrase {
		return DeleteDataResult{}, fmt.Errorf("عبارت تأیید نادرست است؛ برای اجرای این عملیات باید دقیقاً «%s» وارد شود", expectedPhrase)
	}

	var safetyBackupPath string
	if req.CreateBackupBeforeDelete {
		safetyBackupPath = filepath.Join(
			s.backupsDir,
			fmt.Sprintf("auto_pre_delete_%s_%s.zip", req.Scope, time.Now().Format("20060102_150405")),
		)
		if _, err := s.ExportFullBackup(ctx, safetyBackupPath); err != nil {
			return DeleteDataResult{}, fmt.Errorf("عملیات حذف متوقف شد؛ تهیه بکاپ ایمنی پیش از حذف ناموفق بود: %w", err)
		}
	}

	deletedCounts := make(map[string]int64)
	deleteFrom := func(tx *sql.Tx, table string) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM "+table+";")
		if err != nil {
			return fmt.Errorf("خطا در پاک‌سازی جدول %s: %w", table, err)
		}
		if aff, _ := res.RowsAffected(); aff > 0 {
			deletedCounts[table] = aff
		}
		return nil
	}

	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		externalTables := []string{
			"keyword_monthly_volumes",
			"keyword_metrics_history",
			"trends_series_history",
			"brand_metrics_history",
			"product_scores_history",
			"category_seo_snapshots",
			"serp_results",
			"ai_recommendations",
			"error_records",
			"job_items",
			"jobs",
			"data_snapshots",
		}

		for _, tbl := range externalTables {
			if err := deleteFrom(tx, tbl); err != nil {
				return err
			}
		}

		if req.Scope == DeleteScopeExternalData {
			res, err := tx.ExecContext(ctx, `
				UPDATE products
				SET processing_status = 'pending',
				    last_processed_at = NULL,
				    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			`)
			if err != nil {
				return fmt.Errorf("خطا در بازنشانی وضعیت پردازش محصولات: %w", err)
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				deletedCounts["products_reset_to_pending"] = aff
			}
			return nil
		}

		preProductTables := []string{
			"cleaner_batch_assignments",
			"category_content_briefs",
			"category_keywords",
			"store_site_urls",
			"ai_cat_brand_proposals",
			"categorization_change_history",
			"product_categories",
			"product_keywords",
			"keywords",
			"product_merge_history",
			"product_merge_candidates",
			"product_sources",
		}
		for _, tbl := range preProductTables {
			if err := deleteFrom(tx, tbl); err != nil {
				return err
			}
		}

		// پاک‌سازی ارجاعات خودارجاع پیش از حذف انبوه برای جلوگیری از Trigger اضافی ON DELETE SET NULL
		if _, err := tx.ExecContext(ctx, "UPDATE products SET merged_into_id = NULL WHERE merged_into_id IS NOT NULL;"); err != nil {
			return fmt.Errorf("خطا در پاک‌سازی ارجاع ادغام محصولات: %w", err)
		}
		if err := deleteFrom(tx, "products"); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, "UPDATE categories SET parent_id = NULL WHERE parent_id IS NOT NULL;"); err != nil {
			return fmt.Errorf("خطا در پاک‌سازی ارجاع والد دسته‌بندی‌ها: %w", err)
		}
		if err := deleteFrom(tx, "categories"); err != nil {
			return err
		}
		if err := deleteFrom(tx, "brands"); err != nil {
			return err
		}
		if err := deleteFrom(tx, "import_batches"); err != nil {
			return err
		}

		if req.Scope == DeleteScopeFactoryReset {
			if err := deleteFrom(tx, "app_settings"); err != nil {
				return err
			}
			if err := deleteFrom(tx, "scoring_versions"); err != nil {
				return err
			}
			if err := deleteFrom(tx, "system_logs"); err != nil {
				return err
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT INTO scoring_versions (
					version_tag, formula_semver, weights_json, thresholds_json, description, is_active
				) VALUES (
					'v1.0.0',
					'1.0.0',
					'{"monthly_search_volume":22,"qoq_growth":16,"yoy_growth":15,"demand_stability":13,"seasonality":8,"ad_competition":8,"related_keywords_count":7,"brand_demand":6,"purchase_intent":5}',
					'{"min_confidence_for_score":40,"min_base_volume_for_full_growth":200,"volume_damping_log_base":10}',
					'نسخه پایه الگوریتم امتیازدهی MedMarket Intelligence با رشد تعدیل‌شده بر پایه حجم و حذف وزن داده‌های ناموجود',
					1
				);
			`); err != nil {
				return fmt.Errorf("خطا در بازگردانی نسخه پایه امتیازدهی: %w", err)
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT INTO app_settings (key, value, category) VALUES
					('worker_count', '4', 'processing'),
					('request_timeout_sec', '30', 'processing'),
					('max_retries', '3', 'processing'),
					('target_country', 'IR', 'market'),
					('primary_language', 'fa', 'market'),
					('currency_unit', 'toman', 'display');
			`); err != nil {
				return fmt.Errorf("خطا در بازگردانی تنظیمات پیش‌فرض: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return DeleteDataResult{}, err
	}

	var msg string
	switch req.Scope {
	case DeleteScopeExternalData:
		msg = "تمام اطلاعات جمع‌آوری‌شده از منابع خارجی حذف شد و بانک اصلی محصولات و تنظیمات شما دست‌نخورده باقی ماند."
	case DeleteScopeProductsAndAnalytics:
		msg = "تمام محصولات و داده‌های تحلیلی حذف شدند؛ تنظیمات سامانه و کلیدهای امنیتی حفظ شدند."
	case DeleteScopeFactoryReset:
		msg = "نرم‌افزار با موفقیت به حالت اولیه بازگردانده شد."
	}

	executedAt := time.Now().UTC().Format(time.RFC3339)

	s.recordAdminLog(ctx, "WARN", "delete_all_data", msg, map[string]any{
		"scope":            req.Scope,
		"safetyBackupPath": safetyBackupPath,
		"deletedCounts":    deletedCounts,
	})

	return DeleteDataResult{
		Scope:            req.Scope,
		SafetyBackupPath: safetyBackupPath,
		DeletedCounts:    deletedCounts,
		Message:          msg,
		ExecutedAt:       executedAt,
	}, nil
}

func (s *BackupService) buildSettingsPayload(ctx context.Context) (SettingsExportPayload, error) {
	payload := SettingsExportPayload{
		AppName:         "MedMarket Intelligence",
		ExportedAt:      time.Now().UTC().Format(time.RFC3339),
		Note:            "این فایل صرفاً شامل تنظیمات غیرحساس و وزن‌های امتیازدهی است و هیچ کلید API یا رمز عبوری ندارد.",
		AppSettings:     make([]ExportedAppSetting, 0),
		ScoringVersions: make([]ExportedScoringVersion, 0),
	}

	rows, err := s.db.DB().QueryContext(ctx, "SELECT key, value, category FROM app_settings ORDER BY key ASC;")
	if err != nil {
		return payload, fmt.Errorf("خطا در خواندن تنظیمات: %w", err)
	}
	for rows.Next() {
		var item ExportedAppSetting
		if scanErr := rows.Scan(&item.Key, &item.Value, &item.Category); scanErr != nil {
			_ = rows.Close()
			return payload, scanErr
		}
		if isSensitiveKeyName(item.Key) {
			continue
		}
		payload.AppSettings = append(payload.AppSettings, item)
	}
	if closeErr := rows.Close(); closeErr != nil {
		return payload, closeErr
	}

	svRows, err := s.db.DB().QueryContext(ctx, `
		SELECT version_tag, formula_semver, weights_json, thresholds_json, description, is_active
		FROM scoring_versions
		ORDER BY id ASC;
	`)
	if err != nil {
		return payload, fmt.Errorf("خطا در خواندن نسخه‌های امتیازدهی: %w", err)
	}
	for svRows.Next() {
		var (
			sv        ExportedScoringVersion
			activeInt int
		)
		if scanErr := svRows.Scan(
			&sv.VersionTag,
			&sv.FormulaSemver,
			&sv.WeightsJSON,
			&sv.ThresholdsJSON,
			&sv.Description,
			&activeInt,
		); scanErr != nil {
			_ = svRows.Close()
			return payload, scanErr
		}
		sv.IsActive = activeInt == 1
		payload.ScoringVersions = append(payload.ScoringVersions, sv)
	}
	if closeErr := svRows.Close(); closeErr != nil {
		return payload, closeErr
	}

	return payload, nil
}

func (s *BackupService) collectTableCounts(ctx context.Context) map[string]int64 {
	tables := []string{
		"products",
		"product_sources",
		"categories",
		"keywords",
		"keyword_metrics_history",
		"trends_series_history",
		"product_scores_history",
		"brand_metrics_history",
		"ai_recommendations",
		"jobs",
		"job_items",
	}
	counts := make(map[string]int64, len(tables))
	for _, tbl := range tables {
		var c int64
		if err := s.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM "+tbl+";").Scan(&c); err == nil {
			counts[tbl] = c
		}
	}
	return counts
}

func (s *BackupService) recordAdminLog(ctx context.Context, level string, operation string, message string, details map[string]any) {
	detailsBytes, _ := json.Marshal(details)
	opID := fmt.Sprintf("%s-%d", operation, time.Now().UnixNano())
	_, _ = s.db.DB().ExecContext(ctx, `
		INSERT INTO system_logs (level, operation_id, module, request_type, request_status, message, details_json)
		VALUES (?, ?, 'backup_restore', ?, 'success', ?, ?)
	`, level, opID, operation, message, string(detailsBytes))
}

func isSensitiveKeyName(key string) bool {
	lower := strings.ToLower(key)
	for _, token := range []string{"api_key", "apikey", "secret", "password", "token", "credential"} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func addBytesToZip(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func addFileToZip(zw *zip.Writer, zipName string, filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	w, err := zw.Create(zipName)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}