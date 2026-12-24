package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/platform/clock"
)

func TestSignAndVerifyAccessToken(t *testing.T) {
	clk := &clock.FixedClock{Current: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	tm, err := NewTokenManager(nil, clk, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	userID := uuid.New()
	empID := uuid.New()
	want := Principal{
		UserID:     userID,
		EmployerID: empID,
		Role:       RoleEmployerAdmin,
		Scope:      ScopeTenant,
	}

	tok, exp, err := tm.SignAccessToken(want)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}
	if !exp.Equal(clk.Current.Add(15 * time.Minute)) {
		t.Fatalf("exp inesperado: %v", exp)
	}

	got, err := tm.VerifyAccessToken(tok)
	if err != nil {
		t.Fatalf("VerifyAccessToken: %v", err)
	}
	if got.UserID != want.UserID || got.EmployerID != want.EmployerID || got.Role != want.Role || got.Scope != want.Scope {
		t.Fatalf("principal distinto: got=%+v want=%+v", got, want)
	}

	// Token alterado debe fallar
	if _, err := tm.VerifyAccessToken(tok + "x"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("se esperaba ErrInvalidToken, obtenido %v", err)
	}

	// Token expirado debe fallar
	clk.Advance(16 * time.Minute)
	if _, err := tm.VerifyAccessToken(tok); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("se esperaba ErrExpiredToken, obtenido %v", err)
	}
}

func TestSignAndVerifySupportToken(t *testing.T) {
	clk := &clock.FixedClock{Current: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	tm, err := NewTokenManager(nil, clk, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	adminID := uuid.New()
	empID := uuid.New()
	tok, _, err := tm.SignSupportToken(adminID, empID, "revisión de incidente SUP-99")
	if err != nil {
		t.Fatalf("SignSupportToken: %v", err)
	}

	// No debe aceptarse como access token normal
	if _, err := tm.VerifyAccessToken(tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("support token no debe validar como access token: %v", err)
	}

	claims, err := tm.VerifySupportToken(tok)
	if err != nil {
		t.Fatalf("VerifySupportToken: %v", err)
	}
	if claims.Sub != adminID.String() || claims.Emp != empID.String() || claims.Reason != "revisión de incidente SUP-99" {
		t.Fatalf("claims inesperados: %+v", claims)
	}
}

func TestRefreshTokenGenerateAndParse(t *testing.T) {
	rawP, hashP, err := GenerateRefreshToken(ScopePlatform, uuid.Nil)
	if err != nil {
		t.Fatalf("GenerateRefreshToken platform: %v", err)
	}
	parsedP, err := ParseRefreshToken(rawP)
	if err != nil {
		t.Fatalf("ParseRefreshToken platform: %v", err)
	}
	if parsedP.Scope != ScopePlatform || parsedP.EmployerID != uuid.Nil || len(hashP) != 32 {
		t.Fatalf("parsed platform inesperado: %+v", parsedP)
	}

	empID := uuid.New()
	rawT, hashT, err := GenerateRefreshToken(ScopeTenant, empID)
	if err != nil {
		t.Fatalf("GenerateRefreshToken tenant: %v", err)
	}
	parsedT, err := ParseRefreshToken(rawT)
	if err != nil {
		t.Fatalf("ParseRefreshToken tenant: %v", err)
	}
	if parsedT.Scope != ScopeTenant || parsedT.EmployerID != empID || len(hashT) != 32 {
		t.Fatalf("parsed tenant inesperado: %+v", parsedT)
	}

	if _, err := ParseRefreshToken("invalid-token"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("se esperaba ErrInvalidRefreshToken, obtenido %v", err)
	}
}
