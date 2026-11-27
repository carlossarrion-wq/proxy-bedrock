package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func testConfig() JWTConfig {
	return JWTConfig{SecretKey: testSecret, Issuer: "identity-manager", Audience: "bedrock-proxy"}
}

func signClaims(t *testing.T, claims JWTClaims, secret string) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return s
}

func TestCreateAndValidateToken(t *testing.T) {
	token, jti, err := CreateToken(testConfig(), "user-1", "u@example.com", "iam-user", []string{"dev"})
	if err != nil {
		t.Fatalf("CreateToken error: %v", err)
	}

	claims, err := ValidateToken(token, testSecret)
	if err != nil {
		t.Fatalf("ValidateToken error: %v", err)
	}
	if claims.UserID != "user-1" || claims.Email != "u@example.com" || claims.ID != jti {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestValidateToken_WrongSecret(t *testing.T) {
	token, _, _ := CreateToken(testConfig(), "user-1", "u@example.com", "iam-user", nil)

	if _, err := ValidateToken(token, "another-secret-another-secret-1234"); err == nil {
		t.Fatal("expected error for wrong secret")
	}
}

func TestValidateToken_Expired(t *testing.T) {
	token := signClaims(t, JWTClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
		UserID: "user-1",
	}, testSecret)

	_, err := ValidateToken(token, testSecret)
	if err == nil {
		t.Fatal("expected error for expired token")
	}
	// El middleware detecta la expiración buscando este texto en el error
	if !strings.Contains(err.Error(), "token is expired") && !strings.Contains(err.Error(), "token expired") {
		t.Fatalf("expired error must be detectable by middleware, got: %v", err)
	}
}

func TestValidateToken_RejectsNonHMAC(t *testing.T) {
	// alg=none sin firma
	none := jwt.NewWithClaims(jwt.SigningMethodNone, JWTClaims{UserID: "x"})
	s, err := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("failed to build unsigned token: %v", err)
	}

	if _, err := ValidateToken(s, testSecret); err == nil {
		t.Fatal("expected error for alg=none token")
	}
}

func TestDecodeTokenUnsafe_ExpiredTokenStillDecodes(t *testing.T) {
	token := signClaims(t, JWTClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
		UserID: "user-1",
		Team:   "team-a",
	}, testSecret)

	claims, err := DecodeTokenUnsafe(token)
	if err != nil {
		t.Fatalf("DecodeTokenUnsafe error: %v", err)
	}
	if claims.UserID != "user-1" || claims.Team != "team-a" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestDecodeTokenUnsafe_TruncatedHeaderOnly(t *testing.T) {
	// Caso real documentado en BUG-FIX-DUAL-HEADERS.md: solo llega el header del JWT
	if _, err := DecodeTokenUnsafe("eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9"); err == nil {
		t.Fatal("expected error for truncated token")
	}
}

func TestHashToken(t *testing.T) {
	h1 := HashToken("abc")
	h2 := HashToken("abc")
	h3 := HashToken("abd")

	if h1 != h2 {
		t.Fatal("hash must be deterministic")
	}
	if h1 == h3 {
		t.Fatal("different inputs must produce different hashes")
	}
	if len(h1) != 64 {
		t.Fatalf("expected 64 hex chars, got %d", len(h1))
	}
}

func TestExtractBearerToken(t *testing.T) {
	tests := []struct {
		name    string
		header  string
		want    string
		wantErr bool
	}{
		{"valid", "Bearer abc.def.ghi", "abc.def.ghi", false},
		{"empty header", "", "", true},
		{"too short", "Bear", "", true},
		{"wrong scheme", "Basic abc123", "", true},
		{"lowercase scheme", "bearer abc", "", true},
		{"empty token", "Bearer ", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtractBearerToken(tt.header)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wantErr=%v, got err=%v", tt.wantErr, err)
			}
			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
