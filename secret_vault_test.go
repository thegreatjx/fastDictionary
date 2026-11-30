package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo"
)

type memoryMasterKeyBackend struct {
	mu   sync.Mutex
	data map[string][]byte
	gets int
	sets int
}

func (m *memoryMasterKeyBackend) Get(key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gets++
	v, ok := m.data[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return append([]byte(nil), v...), nil
}

func (m *memoryMasterKeyBackend) Set(key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sets++
	if m.data == nil {
		m.data = map[string][]byte{}
	}
	m.data[key] = append([]byte(nil), value...)
	return nil
}

func TestSecretVaultRoundTripAndPersistence(t *testing.T) {
	backend := &memoryMasterKeyBackend{}
	v1 := newSecretVault(backend)

	const plain = "sk-cross-platform-密钥-12345"
	c1, err := v1.protect(plain)
	if err != nil {
		t.Fatalf("protect: %v", err)
	}
	if !strings.HasPrefix(c1, secretVaultPrefix) || strings.Contains(c1, plain) {
		t.Fatalf("unexpected sealed format: %q", c1)
	}
	c2, err := v1.protect(plain)
	if err != nil {
		t.Fatalf("protect second time: %v", err)
	}
	if c1 == c2 {
		t.Fatal("encrypting identical plaintext produced identical ciphertext (nonce reuse)")
	}
	if backend.sets != 1 {
		t.Fatalf("master key should be persisted once, got %d writes", backend.sets)
	}

	// Simulate app restart with a fresh vault instance backed by the same keychain store.
	v2 := newSecretVault(backend)
	got, err := v2.unprotect(c1)
	if err != nil {
		t.Fatalf("unprotect after restart: %v", err)
	}
	if got != plain {
		t.Fatalf("unprotect = %q, want %q", got, plain)
	}
}

func TestSecretVaultRejectsTamperedAndCorruptBlobs(t *testing.T) {
	backend := &memoryMasterKeyBackend{}
	v := newSecretVault(backend)

	if got, err := v.protect(""); err != nil || got != "" {
		t.Fatalf("protect(empty) = %q, %v", got, err)
	}
	if got, err := v.unprotect(""); err != nil || got != "" {
		t.Fatalf("unprotect(empty) = %q, %v", got, err)
	}
	if _, err := v.unprotect("v2:AAAA"); err == nil {
		t.Fatal("unprotect without master key should fail")
	}

	sealed, err := v.protect("sk-live-secret")
	if err != nil {
		t.Fatalf("protect: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, secretVaultPrefix))
	if err != nil {
		t.Fatalf("decode sealed: %v", err)
	}
	raw[len(raw)-1] ^= 0xFF
	tampered := secretVaultPrefix + base64.StdEncoding.EncodeToString(raw)
	if _, err := v.unprotect(tampered); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
	if _, err := v.unprotect("legacy-non-v2-blob"); err == nil {
		t.Fatal("blob without v2 prefix was accepted")
	}
}

func TestPlayMP3RejectsInvalidAndMissingFilesCleanly(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.mp3")
	if err := playMP3(missing); err == nil {
		t.Fatal("playMP3 on missing file returned nil error")
	}

	bad := filepath.Join(t.TempDir(), "corrupt.mp3")
	if err := os.WriteFile(bad, []byte("not-an-mp3-payload"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	if err := playMP3(bad); err == nil {
		t.Fatal("playMP3 on corrupt file returned nil error")
	}
	// Verify file handle was closed on decode failure by deleting it immediately (Windows enforces this).
	if err := os.Remove(bad); err != nil {
		t.Fatalf("playMP3 leaked open file handle on decode error: %v", err)
	}
}
