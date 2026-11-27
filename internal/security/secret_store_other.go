//go:build !windows

package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// EncryptedFileSecretStore پیاده‌سازی کراس‌پلتفرم (لینوکس/مک) با رمزنگاری AES-256-GCM و مجوز 0600 است.
type EncryptedFileSecretStore struct {
	mu       sync.RWMutex
	filePath string
	keyPath  string
}

// NewDefaultSecretStore در سیستم‌عامل‌های غیر از ویندوز (مثل سرور لینوکس) مخزن رمزنگاری‌شده محلی می‌سازد.
func NewDefaultSecretStore(dataDir string) (SecretStore, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("مسیر ذخیره مخزن امن نمی‌تواند خالی باشد")
	}
	secDir := filepath.Join(dataDir, "vault")
	if err := os.MkdirAll(secDir, 0o700); err != nil {
		return nil, err
	}
	store := &EncryptedFileSecretStore{
		filePath: filepath.Join(secDir, "secrets.enc"),
		keyPath:  filepath.Join(secDir, ".master.key"),
	}
	if _, err := store.loadOrCreateMasterKey(); err != nil {
		return nil, err
	}
	return store, nil
}

func (e *EncryptedFileSecretStore) loadOrCreateMasterKey() ([]byte, error) {
	if raw, err := os.ReadFile(e.keyPath); err == nil && len(raw) == 32 {
		return raw, nil
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(e.keyPath, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func (e *EncryptedFileSecretStore) readMapLocked() (map[string]string, error) {
	raw, err := os.ReadFile(e.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	masterKey, err := e.loadOrCreateMasterKey()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(masterKey)
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, fmt.Errorf("فایل مخزن امن خراب است")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}
	var out map[string]string
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]string{}
	}
	return out, nil
}

func (e *EncryptedFileSecretStore) writeMapLocked(data map[string]string) error {
	plain, err := json.Marshal(data)
	if err != nil {
		return err
	}
	masterKey, err := e.loadOrCreateMasterKey()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(masterKey)
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	sealed := gcm.Seal(nonce, nonce, plain, nil)
	return os.WriteFile(e.filePath, sealed, 0o600)
}

func (e *EncryptedFileSecretStore) Set(key string, value string) error {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
		return fmt.Errorf("نام و مقدار کلید نمی‌توانند خالی باشند")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	m, err := e.readMapLocked()
	if err != nil {
		return err
	}
	m[strings.TrimSpace(key)] = strings.TrimSpace(value)
	return e.writeMapLocked(m)
}

func (e *EncryptedFileSecretStore) Get(key string) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	m, err := e.readMapLocked()
	if err != nil {
		return "", err
	}
	v, ok := m[strings.TrimSpace(key)]
	if !ok {
		return "", ErrSecretNotFound
	}
	return v, nil
}

func (e *EncryptedFileSecretStore) Delete(key string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, err := e.readMapLocked()
	if err != nil {
		return err
	}
	delete(m, strings.TrimSpace(key))
	return e.writeMapLocked(m)
}

func (e *EncryptedFileSecretStore) Has(key string) bool {
	v, err := e.Get(key)
	return err == nil && strings.TrimSpace(v) != ""
}

func (e *EncryptedFileSecretStore) BackendName() string {
	return "Encrypted Local Vault (AES-256-GCM)"
}