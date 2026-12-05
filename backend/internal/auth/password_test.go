package auth

import "testing"

func TestHashVerify(t *testing.T) {
	encoded, err := Hash("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !Verify(encoded, "correct horse battery") {
		t.Fatal("correct password rejected")
	}
	if Verify(encoded, "correct horse batterY") {
		t.Fatal("wrong password accepted")
	}
	if Verify("not-a-hash", "correct horse battery") {
		t.Fatal("malformed hash accepted")
	}
	if _, err := Hash("short"); err == nil {
		t.Fatal("short password accepted")
	}
}

func TestPBKDF2Vector(t *testing.T) {
	// RFC 6070 style vector for PBKDF2-HMAC-SHA256, iteration 1.
	got := pbkdf2SHA256([]byte("password"), []byte("salt"), 1, 32)
	want := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if hexOf(got) != want {
		t.Fatalf("vector = %s", hexOf(got))
	}
}

func TestSessionToken(t *testing.T) {
	token, hash, err := SessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || hash == "" || token == hash {
		t.Fatal("token and hash must differ")
	}
	if TokenHash(token) != hash {
		t.Fatal("hash is not stable")
	}
}

func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&0xf])
	}
	return string(out)
}
