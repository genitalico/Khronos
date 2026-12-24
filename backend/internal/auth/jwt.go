package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/platform/clock"
)

const (
	DefaultAccessTokenTTL  = 15 * time.Minute
	DefaultRefreshTokenTTL = 30 * 24 * time.Hour
	DefaultSupportTokenTTL = 60 * time.Minute
)

var (
	ErrInvalidToken = errors.New("token inválido")
	ErrExpiredToken = errors.New("token expirado")
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid,omitempty"`
}

// AccessClaims define los claims de un access token JWT EdDSA (spec 02 §2.2).
type AccessClaims struct {
	Sub   string `json:"sub"`
	Emp   string `json:"emp,omitempty"`
	Role  string `json:"role"`
	Scope string `json:"scope"`
	Eid   string `json:"eid,omitempty"`
	Did   string `json:"did,omitempty"`
	Jti   string `json:"jti"`
	Iat   int64  `json:"iat"`
	Exp   int64  `json:"exp"`
}

// SupportClaims define los claims de un token de sesión de soporte de solo lectura (spec 02 §4.5).
type SupportClaims struct {
	Sub    string `json:"sub"`
	Emp    string `json:"emp"`
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
	Jti    string `json:"jti"`
	Iat    int64  `json:"iat"`
	Exp    int64  `json:"exp"`
}

// TokenManager firma y verifica tokens JWT con Ed25519 (EdDSA).
type TokenManager struct {
	priv       ed25519.PrivateKey
	pub        ed25519.PublicKey
	kid        string
	clock      clock.Clock
	accessTTL  time.Duration
	refreshTTL time.Duration
	supportTTL time.Duration
}

// NewTokenManager construye un TokenManager a partir de una semilla Ed25519 de 32 bytes.
// Si seed es nil/vacío, genera una llave efímera en memoria.
func NewTokenManager(seed []byte, clk clock.Clock, accessTTL, refreshTTL time.Duration) (*TokenManager, error) {
	if clk == nil {
		clk = clock.RealClock{}
	}
	if accessTTL <= 0 {
		accessTTL = DefaultAccessTokenTTL
	}
	if refreshTTL <= 0 {
		refreshTTL = DefaultRefreshTokenTTL
	}

	var priv ed25519.PrivateKey
	var pub ed25519.PublicKey
	if len(seed) == 0 {
		var err error
		pub, priv, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("error generando llave Ed25519: %w", err)
		}
	} else {
		if len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("la semilla Ed25519 debe medir %d bytes, recibidos %d", ed25519.SeedSize, len(seed))
		}
		priv = ed25519.NewKeyFromSeed(seed)
		pub = priv.Public().(ed25519.PublicKey)
	}

	sum := sha256.Sum256(pub)
	kid := "ed25519-" + hex.EncodeToString(sum[:8])

	return &TokenManager{
		priv:       priv,
		pub:        pub,
		kid:        kid,
		clock:      clk,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		supportTTL: DefaultSupportTokenTTL,
	}, nil
}

// NewTokenManagerFromBase64Seed decodifica una semilla Ed25519 en base64 (estándar o URL) o genera una efímera si está vacía.
func NewTokenManagerFromBase64Seed(b64 string, clk clock.Clock, accessTTL, refreshTTL time.Duration) (*TokenManager, error) {
	b64 = strings.TrimSpace(b64)
	if b64 == "" {
		return NewTokenManager(nil, clk, accessTTL, refreshTTL)
	}
	seed, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		seed, err = base64.RawURLEncoding.DecodeString(b64)
		if err != nil {
			return nil, fmt.Errorf("KHRONOS_JWT_SIGNING_KEY no es base64 válido: %w", err)
		}
	}
	return NewTokenManager(seed, clk, accessTTL, refreshTTL)
}

func (m *TokenManager) AccessTTL() time.Duration  { return m.accessTTL }
func (m *TokenManager) RefreshTTL() time.Duration { return m.refreshTTL }
func (m *TokenManager) SupportTTL() time.Duration { return m.supportTTL }
func (m *TokenManager) KeyID() string             { return m.kid }

// SignAccessToken emite un JWT EdDSA para el Principal indicado.
func (m *TokenManager) SignAccessToken(p Principal) (string, time.Time, error) {
	now := m.clock.Now().UTC()
	exp := now.Add(m.accessTTL)
	jti := uuid.NewString()
	if id, err := uuid.NewV7(); err == nil {
		jti = id.String()
	}

	claims := AccessClaims{
		Sub:   p.UserID.String(),
		Role:  p.Role,
		Scope: p.Scope,
		Jti:   jti,
		Iat:   now.Unix(),
		Exp:   exp.Unix(),
	}
	if p.EmployerID != uuid.Nil {
		claims.Emp = p.EmployerID.String()
	}
	if p.EmployeeID != uuid.Nil {
		claims.Eid = p.EmployeeID.String()
	}
	if p.DeviceID != uuid.Nil {
		claims.Did = p.DeviceID.String()
	}

	tok, err := m.sign("JWT", claims)
	if err != nil {
		return "", time.Time{}, err
	}
	return tok, exp, nil
}

// VerifyAccessToken verifica la firma EdDSA y la expiración del access token y devuelve el Principal.
func (m *TokenManager) VerifyAccessToken(token string) (Principal, error) {
	var claims AccessClaims
	if err := m.verify(token, "JWT", &claims); err != nil {
		return Principal{}, err
	}
	if m.clock.Now().UTC().Unix() >= claims.Exp {
		return Principal{}, ErrExpiredToken
	}

	userID, err := uuid.Parse(claims.Sub)
	if err != nil || userID == uuid.Nil {
		return Principal{}, ErrInvalidToken
	}

	p := Principal{
		UserID:  userID,
		Role:    claims.Role,
		Scope:   claims.Scope,
		TokenID: claims.Jti,
	}

	if claims.Emp != "" {
		empID, err := uuid.Parse(claims.Emp)
		if err != nil {
			return Principal{}, ErrInvalidToken
		}
		p.EmployerID = empID
	}
	if claims.Eid != "" {
		eid, err := uuid.Parse(claims.Eid)
		if err != nil {
			return Principal{}, ErrInvalidToken
		}
		p.EmployeeID = eid
	}
	if claims.Did != "" {
		did, err := uuid.Parse(claims.Did)
		if err != nil {
			return Principal{}, ErrInvalidToken
		}
		p.DeviceID = did
	}

	if p.Scope == ScopePlatform {
		if p.Role != RoleSuperAdmin || p.EmployerID != uuid.Nil {
			return Principal{}, ErrInvalidToken
		}
	} else if p.Scope == ScopeTenant {
		if p.Role == RoleSuperAdmin || p.EmployerID == uuid.Nil {
			return Principal{}, ErrInvalidToken
		}
	} else {
		return Principal{}, ErrInvalidToken
	}

	return p, nil
}

// SignSupportToken emite un token de sesión de soporte de solo lectura acotado a un super_admin y un employer_id.
func (m *TokenManager) SignSupportToken(superAdminID, employerID uuid.UUID, reason string) (string, time.Time, error) {
	now := m.clock.Now().UTC()
	exp := now.Add(m.supportTTL)
	jti := uuid.NewString()
	if id, err := uuid.NewV7(); err == nil {
		jti = id.String()
	}

	claims := SupportClaims{
		Sub:    superAdminID.String(),
		Emp:    employerID.String(),
		Scope:  ScopeSupport,
		Reason: reason,
		Jti:    jti,
		Iat:    now.Unix(),
		Exp:    exp.Unix(),
	}

	tok, err := m.sign("khronos.support+jwt", claims)
	if err != nil {
		return "", time.Time{}, err
	}
	return tok, exp, nil
}

// VerifySupportToken valida un token de sesión de soporte.
func (m *TokenManager) VerifySupportToken(token string) (SupportClaims, error) {
	var claims SupportClaims
	if err := m.verify(token, "khronos.support+jwt", &claims); err != nil {
		return SupportClaims{}, err
	}
	if m.clock.Now().UTC().Unix() >= claims.Exp {
		return SupportClaims{}, ErrExpiredToken
	}
	if claims.Scope != ScopeSupport {
		return SupportClaims{}, ErrInvalidToken
	}
	if _, err := uuid.Parse(claims.Sub); err != nil {
		return SupportClaims{}, ErrInvalidToken
	}
	if _, err := uuid.Parse(claims.Emp); err != nil {
		return SupportClaims{}, ErrInvalidToken
	}
	return claims, nil
}

func (m *TokenManager) sign(typ string, claims any) (string, error) {
	hdrBytes, err := json.Marshal(jwtHeader{
		Alg: "EdDSA",
		Typ: typ,
		Kid: m.kid,
	})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString(hdrBytes) + "." + enc.EncodeToString(payloadBytes)
	sig := ed25519.Sign(m.priv, []byte(signingInput))
	return signingInput + "." + enc.EncodeToString(sig), nil
}

func (m *TokenManager) verify(token, expectedTyp string, out any) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ErrInvalidToken
	}
	enc := base64.RawURLEncoding

	hdrBytes, err := enc.DecodeString(parts[0])
	if err != nil {
		return ErrInvalidToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return ErrInvalidToken
	}
	if hdr.Alg != "EdDSA" || hdr.Typ != expectedTyp {
		return ErrInvalidToken
	}

	sig, err := enc.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrInvalidToken
	}

	signingInput := parts[0] + "." + parts[1]
	if !ed25519.Verify(m.pub, []byte(signingInput), sig) {
		return ErrInvalidToken
	}

	payloadBytes, err := enc.DecodeString(parts[1])
	if err != nil {
		return ErrInvalidToken
	}
	if err := json.Unmarshal(payloadBytes, out); err != nil {
		return ErrInvalidToken
	}
	return nil
}
