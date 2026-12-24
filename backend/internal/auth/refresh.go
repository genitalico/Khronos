package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

const (
	refreshPrefixPlatform = "khr_p."
	refreshPrefixTenant   = "khr_t."
)

var ErrInvalidRefreshToken = errors.New("refresh token inválido")

// ParsedRefreshToken contiene el alcance y employer_id embebidos en el formato opaco del refresh token
// para seleccionar la transacción RLS correcta antes de consultar refresh_sessions.
type ParsedRefreshToken struct {
	Scope      string
	EmployerID uuid.UUID
	Hash       []byte
}

// GenerateRefreshToken genera un refresh token opaco de alta entropía (32 bytes) y su hash SHA-256.
func GenerateRefreshToken(scope string, employerID uuid.UUID) (raw string, hash []byte, err error) {
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return "", nil, fmt.Errorf("error generando refresh token: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(secret)

	switch scope {
	case ScopePlatform:
		raw = refreshPrefixPlatform + encoded
	case ScopeTenant:
		if employerID == uuid.Nil {
			return "", nil, errors.New("se requiere employer_id para refresh token de tenant")
		}
		raw = refreshPrefixTenant + employerID.String() + "." + encoded
	default:
		return "", nil, fmt.Errorf("scope desconocido para refresh token: %q", scope)
	}

	return raw, HashRefreshToken(raw), nil
}

// HashRefreshToken calcula el SHA-256 de 32 bytes almacenado en refresh_sessions.token_sha256.
func HashRefreshToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// ParseRefreshToken valida el formato del refresh token y extrae el alcance RLS y el hash SHA-256.
func ParseRefreshToken(raw string) (ParsedRefreshToken, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, refreshPrefixPlatform) {
		secret := strings.TrimPrefix(raw, refreshPrefixPlatform)
		if len(secret) < 32 {
			return ParsedRefreshToken{}, ErrInvalidRefreshToken
		}
		return ParsedRefreshToken{
			Scope: ScopePlatform,
			Hash:  HashRefreshToken(raw),
		}, nil
	}
	if strings.HasPrefix(raw, refreshPrefixTenant) {
		rest := strings.TrimPrefix(raw, refreshPrefixTenant)
		parts := strings.SplitN(rest, ".", 2)
		if len(parts) != 2 || len(parts[1]) < 32 {
			return ParsedRefreshToken{}, ErrInvalidRefreshToken
		}
		empID, err := uuid.Parse(parts[0])
		if err != nil || empID == uuid.Nil {
			return ParsedRefreshToken{}, ErrInvalidRefreshToken
		}
		return ParsedRefreshToken{
			Scope:      ScopeTenant,
			EmployerID: empID,
			Hash:       HashRefreshToken(raw),
		}, nil
	}
	return ParsedRefreshToken{}, ErrInvalidRefreshToken
}
