package logger

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
)

const (
	DefaultMaxFileBytes int64 = 10 * 1024 * 1024 // 10 MB
	DefaultMaxBackups   int   = 5
)

// Entry ساختار ورودی برای ثبت یک رویداد لاگ ساختاریافته.
type Entry struct {
	Level         common.LogLevel
	OperationID   string
	ProductID     *int64
	ProductName   string
	Module        string
	APIName       string
	RequestType   string
	DurationMs    int64
	RequestStatus string
	RetryCount    int
	ErrorCode     string
	Message       string
	Details       map[string]any
}

// Store قرارداد حداقلی ذخیره لاگ در دیتابیس (جداسازی کامل از پیاده‌سازی SQLite).
type Store interface {
	Insert(ctx context.Context, entry ops.SystemLog) (int64, error)
}

// LiveEmitter تابع ارسال زنده رویداد لاگ به رابط کاربری (مانند Wails EventsEmit).
type LiveEmitter func(entry ops.SystemLog)

// Options تنظیمات سیستم لاگ‌گیری چندمقصدی.
type Options struct {
	LogsDir      string
	FileName     string
	MaxFileBytes int64
	MaxBackups   int
	Store        Store
}

// Logger موتور لاگ‌گیری ساختاریافته (فایل JSONL چرخشی + دیتابیس + استریم زنده UI) با Secret Redaction.
type Logger struct {
	mu           sync.Mutex
	logsDir      string
	filePath     string
	maxFileBytes int64
	maxBackups   int
	file         *os.File
	currentSize  int64
	store        Store
	emitter      LiveEmitter
	closed       bool
}

// New نمونه جدیدی از Logger را با چرخش خودکار فایل ایجاد می‌کند.
func New(opts Options) (*Logger, error) {
	if opts.LogsDir == "" {
		return nil, fmt.Errorf("مسیر پوشه لاگ نمی‌تواند خالی باشد")
	}
	if err := os.MkdirAll(opts.LogsDir, 0o750); err != nil {
		return nil, fmt.Errorf("خطا در ایجاد پوشه لاگ: %w", err)
	}

	fileName := opts.FileName
	if fileName == "" {
		fileName = "medmarket.jsonl"
	}
	maxBytes := opts.MaxFileBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxFileBytes
	}
	maxBackups := opts.MaxBackups
	if maxBackups <= 0 {
		maxBackups = DefaultMaxBackups
	}

	l := &Logger{
		logsDir:      opts.LogsDir,
		filePath:     filepath.Join(opts.LogsDir, fileName),
		maxFileBytes: maxBytes,
		maxBackups:   maxBackups,
		store:        opts.Store,
	}

	if err := l.openFileLocked(); err != nil {
		return nil, err
	}

	return l, nil
}

// SetLiveEmitter ارسال زنده رویدادها به UI را پس از آماده شدن پنجره Wails متصل می‌کند.
func (l *Logger) SetLiveEmitter(emitter LiveEmitter) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.emitter = emitter
}

// Log یک رویداد را پالایش (Redact) کرده و در فایل JSONL، دیتابیس و استریم زنده ثبت می‌کند.
func (l *Logger) Log(ctx context.Context, in Entry) ops.SystemLog {
	now := time.Now().UTC()

	level := in.Level
	if level == "" {
		level = common.LogLevelInfo
	}
	module := in.Module
	if module == "" {
		module = "core"
	}

	safeDetails := RedactMap(in.Details)
	detailsBytes, err := json.Marshal(safeDetails)
	if err != nil {
		detailsBytes = []byte("{}")
	}

	record := ops.SystemLog{
		CreatedAt:     now,
		Level:         level,
		OperationID:   RedactText(in.OperationID),
		ProductID:     in.ProductID,
		ProductName:   RedactText(in.ProductName),
		Module:        RedactText(module),
		APIName:       RedactText(in.APIName),
		RequestType:   RedactText(in.RequestType),
		DurationMs:    in.DurationMs,
		RequestStatus: RedactText(in.RequestStatus),
		RetryCount:    in.RetryCount,
		ErrorCode:     RedactText(in.ErrorCode),
		Message:       RedactText(in.Message),
		DetailsJSON:   string(detailsBytes),
	}

	if l == nil {
		return record
	}

	// ۱. ذخیره در دیتابیس در صورت اتصال Store
	if l.store != nil {
		dbCtx := ctx
		if dbCtx == nil {
			dbCtx = context.Background()
		}
		if id, insertErr := l.store.Insert(dbCtx, record); insertErr == nil {
			record.ID = id
		}
	}

	// ۲. نوشتن ایمن در فایل چرخشی JSONL
	l.mu.Lock()
	if !l.closed {
		_ = l.writeRecordToFileLocked(record)
	}
	emitter := l.emitter
	l.mu.Unlock()

	// ۳. ارسال زنده به UI (خارج از قفل برای جلوگیری از Deadlock)
	if emitter != nil {
		emitter(record)
	}

	return record
}

// Info میانبر ثبت لاگ در سطح INFO.
func (l *Logger) Info(ctx context.Context, module, message string, details map[string]any) ops.SystemLog {
	return l.Log(ctx, Entry{
		Level:         common.LogLevelInfo,
		Module:        module,
		RequestStatus: "success",
		Message:       message,
		Details:       details,
	})
}

// Warn میانبر ثبت لاگ در سطح WARN.
func (l *Logger) Warn(ctx context.Context, module, message string, details map[string]any) ops.SystemLog {
	return l.Log(ctx, Entry{
		Level:         common.LogLevelWarn,
		Module:        module,
		RequestStatus: "warning",
		Message:       message,
		Details:       details,
	})
}

// Error میانبر ثبت لاگ در سطح ERROR.
func (l *Logger) Error(ctx context.Context, module, errorCode, message string, details map[string]any) ops.SystemLog {
	return l.Log(ctx, Entry{
		Level:         common.LogLevelError,
		Module:        module,
		RequestStatus: "failed",
		ErrorCode:     errorCode,
		Message:       message,
		Details:       details,
	})
}

// Close فایل لاگ را Flush کرده و به‌صورت ایمن می‌بندد.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if l.file != nil {
		_ = l.file.Sync()
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}

// FilePath مسیر فایل لاگ فعال را برمی‌گرداند.
func (l *Logger) FilePath() string {
	return l.filePath
}

func (l *Logger) openFileLocked() error {
	f, err := os.OpenFile(l.filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return fmt.Errorf("خطا در باز کردن فایل لاگ: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	l.file = f
	l.currentSize = info.Size()
	return nil
}

func (l *Logger) writeRecordToFileLocked(record ops.SystemLog) error {
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	if l.file == nil {
		if err := l.openFileLocked(); err != nil {
			return err
		}
	}

	if l.currentSize+int64(len(line)) > l.maxFileBytes {
		if err := l.rotateLocked(); err != nil {
			return err
		}
	}

	n, err := l.file.Write(line)
	if err != nil {
		return err
	}
	l.currentSize += int64(n)
	return nil
}

func (l *Logger) rotateLocked() error {
	if l.file != nil {
		_ = l.file.Sync()
		_ = l.file.Close()
		l.file = nil
	}

	oldest := fmt.Sprintf("%s.%d", l.filePath, l.maxBackups)
	_ = os.Remove(oldest)

	for i := l.maxBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", l.filePath, i)
		dst := fmt.Sprintf("%s.%d", l.filePath, i+1)
		if _, err := os.Stat(src); err == nil {
			_ = os.Rename(src, dst)
		}
	}

	if _, err := os.Stat(l.filePath); err == nil {
		_ = os.Rename(l.filePath, l.filePath+".1")
	}

	return l.openFileLocked()
}