package secret

import (
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	t.Setenv(EnvKey, "a-long-random-test-key")
	enc, err := Encrypt("s3cret-app-password")
	if err != nil || !IsEncrypted(enc) || strings.Contains(enc, "s3cret") {
		t.Fatalf("bad ciphertext %q err=%v", enc, err)
	}
	enc2, _ := Encrypt("s3cret-app-password")
	if enc == enc2 {
		t.Fatal("two encryptions of the same value must differ (random nonce)")
	}
	plain, err := Decrypt(enc)
	if err != nil || plain != "s3cret-app-password" {
		t.Fatalf("got %q err=%v", plain, err)
	}
}

func TestEncryptIsIdempotent(t *testing.T) {
	t.Setenv(EnvKey, "k")
	enc, _ := Encrypt("pw")
	again, _ := Encrypt(enc)
	if enc != again {
		t.Fatal("an already encrypted value must not be encrypted twice")
	}
}

func TestEmptyAndLegacyPlaintext(t *testing.T) {
	t.Setenv(EnvKey, "k")
	if v, _ := Encrypt(""); v != "" {
		t.Fatal("empty stays empty")
	}
	if v, err := Decrypt("plain-old-value"); err != nil || v != "plain-old-value" {
		t.Fatalf("legacy plain text must pass through, got %q err=%v", v, err)
	}
}

func TestNoKeyKeepsPlainText(t *testing.T) {
	t.Setenv(EnvKey, "")
	if Enabled() {
		t.Fatal("must be disabled without a key")
	}
	if v, err := Encrypt("pw"); err != nil || v != "pw" {
		t.Fatalf("without a key the value stays as is, got %q err=%v", v, err)
	}
}

func TestEncryptedValueWithoutKey(t *testing.T) {
	t.Setenv(EnvKey, "k")
	enc, _ := Encrypt("pw")
	t.Setenv(EnvKey, "")
	if _, err := Decrypt(enc); err != ErrNoKey {
		t.Fatalf("want ErrNoKey, got %v", err)
	}
}

func TestWrongKeyAndTampering(t *testing.T) {
	t.Setenv(EnvKey, "key-one")
	enc, _ := Encrypt("pw")
	t.Setenv(EnvKey, "key-two")
	if _, err := Decrypt(enc); err != ErrWrongKey {
		t.Fatalf("wrong key: want ErrWrongKey, got %v", err)
	}
	t.Setenv(EnvKey, "key-one")
	if _, err := Decrypt(enc[:len(enc)-4] + "AAAA"); err != ErrWrongKey {
		t.Fatalf("tampered: want ErrWrongKey, got %v", err)
	}
	if _, err := Decrypt(prefix + "!!!not-base64"); err != ErrWrongKey {
		t.Fatalf("garbage: want ErrWrongKey, got %v", err)
	}
}
