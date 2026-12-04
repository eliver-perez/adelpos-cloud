package db

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// TestRoleFromURL comprueba de dónde sale el nombre del usuario de la aplicación.
func TestRoleFromURL(t *testing.T) {
	role, err := RoleFromURL("postgres://adelcloud_test_app:secreta@127.0.0.1:5432/adelcloud_test")
	if err != nil || role != "adelcloud_test_app" {
		t.Errorf("usuario %q, error %v", role, err)
	}

	// Un nombre raro no se acepta: se escribe dentro de las migraciones.
	for _, url := range []string{
		"postgres://Con-Guion:x@127.0.0.1/base",
		"postgres://con%20espacio:x@127.0.0.1/base",
		"postgres://con%22comilla:x@127.0.0.1/base",
		"postgres://MAYUSCULAS:x@127.0.0.1/base",
	} {
		if role, err := RoleFromURL(url); err == nil {
			t.Errorf("%s debía rechazarse y dio el usuario %q", url, role)
		}
	}

	// Una cadena inválida se rechaza sin repetirla en el error: trae la contraseña.
	_, err = RoleFromURL("postgres://usuario:contraseña-secreta@[::1/base")
	if err == nil || strings.Contains(err.Error(), "contraseña-secreta") {
		t.Errorf("una cadena inválida debía rechazarse sin mostrar la contraseña: %v", err)
	}
}

// TestIsUniqueViolation comprueba el reconocimiento de un renglón repetido.
func TestIsUniqueViolation(t *testing.T) {
	violation := &pgconn.PgError{Code: "23505", ConstraintName: "links_active_branch_key"}
	if !IsUniqueViolation(violation, "links_active_branch_key") {
		t.Error("debía reconocer la restricción")
	}
	if IsUniqueViolation(violation, "otra_restriccion") {
		t.Error("no debía confundir una restricción con otra")
	}
	if !IsUniqueViolation(violation, "") {
		t.Error("sin nombre, cualquier renglón repetido cuenta")
	}
	wrapped := errors.Join(errors.New("contexto"), violation)
	if !IsUniqueViolation(wrapped, "links_active_branch_key") {
		t.Error("debía reconocerla dentro de otro error")
	}
	if IsUniqueViolation(&pgconn.PgError{Code: "23503"}, "") || IsUniqueViolation(errors.New("otro"), "") || IsUniqueViolation(nil, "") {
		t.Error("otros errores no son un renglón repetido")
	}
}

// TestNullable comprueba que un texto vacío se guarde como NULL.
func TestNullable(t *testing.T) {
	if Nullable("") != nil {
		t.Error("un texto vacío debía ser NULL")
	}
	if Nullable("valor") != "valor" {
		t.Error("un texto con valor debía quedar igual")
	}
}
