//go:build windows

package security

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         uint32 = 1
	credPersistLocalMachine uint32 = 2
	maxCredentialBlobBytes         = 2560
)

// winCredential دقیقاً منطبق بر ساختار رسمی CREDENTIALW در Win32 API (wincred.h) است.
type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW = advapi32.NewProc("CredWriteW")
	procCredReadW  = advapi32.NewProc("CredReadW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

// WindowsCredentialStore کلیدهای API را مستقیماً در Windows Credential Manager ذخیره می‌کند (بدون هیچ فایل متن ساده).
type WindowsCredentialStore struct {
	prefix string
}

// NewDefaultSecretStore روی ویندوز مستقیماً به Windows Credential Manager متصل می‌شود.
func NewDefaultSecretStore(_ string) (SecretStore, error) {
	return NewWindowsCredentialStore("MedMarketIntelligence:"), nil
}

// NewWindowsCredentialStore نمونه جدیدی با پیشوند مشخص می‌سازد (مناسب برای جداسازی محیط تست و اجرا).
func NewWindowsCredentialStore(prefix string) *WindowsCredentialStore {
	if strings.TrimSpace(prefix) == "" {
		prefix = "MedMarketIntelligence:"
	}
	return &WindowsCredentialStore{prefix: prefix}
}

func (w *WindowsCredentialStore) targetName(key string) string {
	return w.prefix + strings.TrimSpace(key)
}

func (w *WindowsCredentialStore) Set(key string, value string) error {
	trimmedKey := strings.TrimSpace(key)
	trimmedVal := strings.TrimSpace(value)
	if trimmedKey == "" {
		return fmt.Errorf("نام کلید امنیتی نمی‌تواند خالی باشد")
	}
	if trimmedVal == "" {
		return fmt.Errorf("مقدار کلید امنیتی نمی‌تواند خالی باشد")
	}

	blob := []byte(trimmedVal)
	if len(blob) > maxCredentialBlobBytes {
		return fmt.Errorf("طول مقدار کلید بیش از سقف مجاز Windows Credential Manager است")
	}

	targetPtr, err := windows.UTF16PtrFromString(w.targetName(trimmedKey))
	if err != nil {
		return fmt.Errorf("خطا در تبدیل نام کلید به UTF-16: %w", err)
	}
	userPtr, err := windows.UTF16PtrFromString("MedMarketIntelligence")
	if err != nil {
		return err
	}
	commentPtr, err := windows.UTF16PtrFromString("MedMarket Intelligence Secure API Credential")
	if err != nil {
		return err
	}

	cred := winCredential{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		Comment:            commentPtr,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     &blob[0],
		Persist:            credPersistLocalMachine,
		UserName:           userPtr,
	}

	r1, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r1 == 0 {
		return fmt.Errorf("خطا در ذخیره کلید در Windows Credential Manager: %w", callErr)
	}
	return nil
}

func (w *WindowsCredentialStore) Get(key string) (string, error) {
	trimmedKey := strings.TrimSpace(key)
	if trimmedKey == "" {
		return "", ErrSecretNotFound
	}

	targetPtr, err := windows.UTF16PtrFromString(w.targetName(trimmedKey))
	if err != nil {
		return "", err
	}

	var credPtr *winCredential
	r1, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	if r1 == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return "", ErrSecretNotFound
		}
		return "", fmt.Errorf("خطا در خواندن کلید از Windows Credential Manager: %w", callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

	if credPtr == nil || credPtr.CredentialBlob == nil || credPtr.CredentialBlobSize == 0 {
		return "", ErrSecretNotFound
	}

	raw := unsafe.Slice(credPtr.CredentialBlob, int(credPtr.CredentialBlobSize))
	out := make([]byte, len(raw))
	copy(out, raw)
	return string(out), nil
}

func (w *WindowsCredentialStore) Delete(key string) error {
	trimmedKey := strings.TrimSpace(key)
	if trimmedKey == "" {
		return nil
	}

	targetPtr, err := windows.UTF16PtrFromString(w.targetName(trimmedKey))
	if err != nil {
		return err
	}

	r1, _, callErr := procCredDelete.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
	)
	if r1 == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return nil
		}
		return fmt.Errorf("خطا در حذف کلید از Windows Credential Manager: %w", callErr)
	}
	return nil
}

func (w *WindowsCredentialStore) Has(key string) bool {
	val, err := w.Get(key)
	return err == nil && strings.TrimSpace(val) != ""
}

func (w *WindowsCredentialStore) BackendName() string {
	return "Windows Credential Manager (Win32 Generic Vault)"
}