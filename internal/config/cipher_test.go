package config

import "testing"

func TestEncryptDecryptSecret(t *testing.T) {
	key, err := NewMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("P@ssw0rd-2026")
	enc, err := EncryptSecret(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecryptSecret(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(plain) {
		t.Fatalf("roundtrip mismatch: got %q want %q", got, plain)
	}
	if string(enc) == string(plain) {
		t.Fatal("ciphertext must not equal plaintext")
	}
}
