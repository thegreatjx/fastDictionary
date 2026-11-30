package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

const (
	secretVaultPrefix  = "v2:"
	secretVaultService = "fastDictionary"
	secretVaultKeyName = "config-master-key-v1"
	secretMasterKeyLen = 32
)

type masterKeyBackend interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
}

type mygoMasterKeyBackend struct{}

func (mygoMasterKeyBackend) Get(key string) ([]byte, error) {
	return mygo.Secrets.Service(secretVaultService).Get(key)
}

func (mygoMasterKeyBackend) Set(key string, value []byte) error {
	return mygo.Secrets.Service(secretVaultService).Set(key, value)
}

type secretVault struct {
	mu      sync.Mutex
	backend masterKeyBackend
	cached  []byte
}

func newSecretVault(backend masterKeyBackend) *secretVault {
	return &secretVault{backend: backend}
}

var defaultSecretVault = newSecretVault(mygoMasterKeyBackend{})

func (v *secretVault) masterKey(create bool) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.cached) == secretMasterKeyLen {
		return append([]byte(nil), v.cached...), nil
	}
	raw, err := v.backend.Get(secretVaultKeyName)
	if err == nil {
		key, decErr := decodeMasterKey(raw)
		if decErr != nil {
			return nil, decErr
		}
		v.cached = key
		return append([]byte(nil), key...), nil
	}
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, fmt.Errorf("读取系统凭据库主密钥失败：%w", err)
	}
	if !create {
		return nil, fmt.Errorf("系统凭据库中找不到主密钥")
	}
	key := make([]byte, secretMasterKeyLen)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("生成主密钥失败：%w", err)
	}
	encoded := []byte(base64.StdEncoding.EncodeToString(key))
	if err := v.backend.Set(secretVaultKeyName, encoded); err != nil {
		return nil, fmt.Errorf("写入系统凭据库主密钥失败：%w", err)
	}
	v.cached = key
	return append([]byte(nil), key...), nil
}

func decodeMasterKey(raw []byte) ([]byte, error) {
	if len(raw) == secretMasterKeyLen {
		return append([]byte(nil), raw...), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(decoded) != secretMasterKeyLen {
		return nil, errors.New("系统凭据库中的主密钥格式无效")
	}
	return decoded, nil
}

func (v *secretVault) protect(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key, err := v.masterKey(true)
	if err != nil {
		return "", err
	}
	return sealSecretAESGCM(key, plain)
}

func (v *secretVault) unprotect(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	key, err := v.masterKey(false)
	if err != nil {
		return "", err
	}
	return unsealSecretAESGCM(key, encoded)
}

func sealSecretAESGCM(key []byte, plain string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plain), []byte(secretVaultPrefix))
	return secretVaultPrefix + base64.StdEncoding.EncodeToString(ciphertext), nil
}

func unsealSecretAESGCM(key []byte, encoded string) (string, error) {
	if !strings.HasPrefix(encoded, secretVaultPrefix) {
		return "", errors.New("密文格式不受支持或来自旧版平台加密")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, secretVaultPrefix))
	if err != nil {
		return "", fmt.Errorf("密钥数据不是有效的 base64：%w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("密文长度无效")
	}
	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(secretVaultPrefix))
	if err != nil {
		return "", fmt.Errorf("密钥解密校验失败：%w", err)
	}
	return string(plain), nil
}
