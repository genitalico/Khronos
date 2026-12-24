package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	h1, err := HashPassword("ClaveSegura-2026!")
	if err != nil {
		t.Fatalf("HashPassword() falló: %v", err)
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$") {
		t.Fatalf("prefijo PHC inesperado: %q", h1)
	}

	h2, err := HashPassword("ClaveSegura-2026!")
	if err != nil {
		t.Fatalf("segundo HashPassword() falló: %v", err)
	}
	if h1 == h2 {
		t.Fatal("dos hashes de la misma contraseña deben usar sales distintas")
	}

	ok, err := VerifyPassword("ClaveSegura-2026!", h1)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword() esperado true, obtenido ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("OtraClave-2026!", h1)
	if err != nil {
		t.Fatalf("VerifyPassword() con contraseña distinta devolvió error: %v", err)
	}
	if ok {
		t.Fatal("VerifyPassword() aceptó una contraseña incorrecta")
	}
}

func TestHashAndVerifyEdgeCases(t *testing.T) {
	if _, err := HashPassword(""); err == nil {
		t.Fatal("se esperaba error al hashear contraseña vacía")
	}

	if _, err := VerifyPassword("algo", "formato-invalido"); err == nil {
		t.Fatal("se esperaba error con formato de hash inválido")
	}
}
