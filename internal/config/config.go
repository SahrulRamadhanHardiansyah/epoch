// Package config owns on-disk locations and the local secret-encryption key.
package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// EnvDataDir overrides the application data directory (used by tests).
	EnvDataDir = "EPOCH_DATA_DIR"

	dirMode  = 0o755
	fileMode = 0o600
)

var (
	once    sync.Once
	rootDir string
	initErr error
)

// RootDir returns ~/.epoch (or $EPOCH_DATA_DIR) creating it if needed.
func RootDir() (string, error) {
	once.Do(func() {
		rootDir, initErr = resolveRoot()
	})
	return rootDir, initErr
}

func resolveRoot() (string, error) {
	dir := strings.TrimSpace(os.Getenv(EnvDataDir))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate home directory: %w", err)
		}
		dir = filepath.Join(home, ".epoch")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve data directory: %w", err)
	}
	if err := os.MkdirAll(abs, dirMode); err != nil {
		return "", fmt.Errorf("create data directory %s: %w", abs, err)
	}
	return abs, nil
}

// SnapshotsDir returns <root>/snapshots, creating it if needed.
func SnapshotsDir() (string, error) {
	root, err := RootDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "snapshots")
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return "", fmt.Errorf("create snapshots directory: %w", err)
	}
	return dir, nil
}

// ConnectionSnapshotDir returns <root>/snapshots/<connectionID>.
func ConnectionSnapshotDir(connectionID string) (string, error) {
	if err := ValidateSegment(connectionID); err != nil {
		return "", err
	}
	base, err := SnapshotsDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, connectionID)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return "", fmt.Errorf("create snapshot directory: %w", err)
	}
	return dir, nil
}

// DBPath returns the path of the internal metadata database.
func DBPath() (string, error) {
	root, err := RootDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "epoch.db"), nil
}

// LogPath returns the diagnostic log file path.
func LogPath() (string, error) {
	root, err := RootDir()
	if err != nil {
		return "", err
	}
	logs := filepath.Join(root, "logs")
	if err := os.MkdirAll(logs, dirMode); err != nil {
		return "", fmt.Errorf("create log directory: %w", err)
	}
	return filepath.Join(logs, "epoch.log"), nil
}

// TempDir returns a scratch directory that lives inside the data dir so large
// dumps never land in the system temp folder.
func TempDir() (string, error) {
	root, err := RootDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "tmp")
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return "", fmt.Errorf("create temp directory: %w", err)
	}
	return dir, nil
}

// ValidateSegment rejects path traversal in identifiers that become directory
// names on disk.
func ValidateSegment(segment string) error {
	if segment == "" {
		return errors.New("empty identifier")
	}
	if strings.ContainsAny(segment, `/\:*?"<>|`) || segment == "." || segment == ".." {
		return fmt.Errorf("invalid identifier %q", segment)
	}
	return nil
}

// ---------- secret storage ----------

var keyOnce sync.Once
var secretKey []byte
var keyErr error

// SecretKey loads (or creates) the 32-byte AES key used to encrypt passwords.
func SecretKey() ([]byte, error) {
	keyOnce.Do(func() {
		secretKey, keyErr = loadOrCreateKey()
	})
	return secretKey, keyErr
}

func loadOrCreateKey() ([]byte, error) {
	root, err := RootDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, "secret.key")
	data, err := os.ReadFile(path)
	if err == nil {
		if len(data) != 32 {
			return nil, fmt.Errorf("secret key %s is corrupted (expected 32 bytes, got %d)", path, len(data))
		}
		return data, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read secret key: %w", err)
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("generate secret key: %w", err)
	}
	if err := os.WriteFile(path, key, fileMode); err != nil {
		return nil, fmt.Errorf("persist secret key: %w", err)
	}
	return key, nil
}

// Encrypt seals plaintext with AES-256-GCM and returns "v1:<base64>".
// An empty plaintext yields an empty string so "no password" stays obvious.
func Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key, err := SecretKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("init gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return "v1:" + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt opens a value produced by Encrypt. Empty input yields empty output.
func Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if !strings.HasPrefix(encoded, "v1:") {
		return "", errors.New("unsupported secret format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, "v1:"))
	if err != nil {
		return "", fmt.Errorf("decode secret: %w", err)
	}
	key, err := SecretKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("init gcm: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("secret payload too short")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("secret could not be decrypted with this machine key")
	}
	return string(plain), nil
}
