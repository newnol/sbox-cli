package main

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestVaultEncryptionFramingRoundTripAndTamperDetection(t *testing.T) {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	// Multi-frame payload (5.2 MiB > 4 MiB frame boundary)
	plain := make([]byte, 5*1024*1024+200*1024)
	if _, err := rand.Read(plain); err != nil {
		t.Fatal(err)
	}

	var encrypted bytes.Buffer
	if err := encryptVaultStream(key[:], bytes.NewReader(plain), &encrypted); err != nil {
		t.Fatalf("encryptVaultStream: %v", err)
	}

	var decrypted bytes.Buffer
	if err := decryptVaultStream(key[:], bytes.NewReader(encrypted.Bytes()), &decrypted); err != nil {
		t.Fatalf("decryptVaultStream: %v", err)
	}
	if !bytes.Equal(plain, decrypted.Bytes()) {
		t.Fatalf("decrypted payload mismatch: got %d bytes, want %d", decrypted.Len(), len(plain))
	}

	// Tamper 1 byte inside ciphertext -> must fail GCM authentication
	corrupt := append([]byte(nil), encrypted.Bytes()...)
	corrupt[len(corrupt)-10] ^= 0xff
	var badOut bytes.Buffer
	if err := decryptVaultStream(key[:], bytes.NewReader(corrupt), &badOut); err == nil {
		t.Fatalf("expected AES-GCM tamper detection error, got nil")
	}
}

func TestParseVaultURI(t *testing.T) {
	ref, p, ok := parseVaultURI("vault://homelab-raw/backups/2026")
	if !ok || ref != "homelab-raw" || p != "/backups/2026" {
		t.Fatalf("unexpected parseVaultURI: ref=%q p=%q ok=%v", ref, p, ok)
	}
	ref2, p2, ok2 := parseVaultURI("vault://hubvol-abc")
	if !ok2 || ref2 != "hubvol-abc" || p2 != "/" {
		t.Fatalf("unexpected root parseVaultURI: ref=%q p=%q ok=%v", ref2, p2, ok2)
	}
}
