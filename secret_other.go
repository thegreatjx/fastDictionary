//go:build !windows

package main

func protectSecret(plain string) (string, error) {
	return defaultSecretVault.protect(plain)
}

func unprotectSecret(encoded string) (string, error) {
	return defaultSecretVault.unprotect(encoded)
}
