// Package apierr representa los rechazos de la API que forman parte del contrato: los que
// viajan al punto de venta con un código estable («cloud_inactive», «sequence_gap»…).
//
// Un fallo inesperado (la base no responde, un error del programa) no es un *Error: es un
// error normal de Go, y la capa HTTP lo convierte en «internal_error».
package apierr

import (
	cloudcontract "adelpos.example/cloud-contract"
)

// Error es un rechazo del contrato.
type Error struct {
	// Code es el código estable. El estado HTTP, el texto para el usuario y si se reintenta
	// salen del catálogo del contrato (cloudcontract.LookupErrorCode).
	Code string
	// Details son los datos que acompañan al rechazo: «reason», «expected_sequence»…
	Details map[string]any
	// RetryAfter son los segundos que debe esperar el punto de venta. Solo en «rate_limited»
	// y en «unavailable».
	RetryAfter int
	// Message, si no está vacío, sustituye al texto del catálogo. Solo lo usa la consulta de
	// conexión automática con «replacement_pending_approval», que tiene sus propios textos
	// (contrato 1.1.0, sección 5 bis.6).
	Message string
}

// New crea un rechazo con su código y sin detalles.
func New(code string) *Error {
	return &Error{Code: code, Details: map[string]any{}}
}

// With agrega un detalle y devuelve el mismo rechazo, para encadenar llamadas.
func (rejection *Error) With(key string, value any) *Error {
	rejection.Details[key] = value
	return rejection
}

// Error implementa la interfaz error.
func (rejection *Error) Error() string {
	return "rechazo del contrato: " + rejection.Code
}

// InvalidRequest es el rechazo de una petición mal formada: dice qué campo tiene el problema.
func InvalidRequest(field string, problem string) *Error {
	return New(cloudcontract.CodeInvalidRequest).With("field", field).With("problem", problem)
}
