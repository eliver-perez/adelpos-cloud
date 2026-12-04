// Package integration tiene las pruebas de integración del servicio: levantan la API
// completa (internal/httpapi) contra el clúster local de PostgreSQL 18 y le hablan por HTTP
// con el cliente de referencia del contrato, igual que lo hará AD-EL POS.
//
// Qué se prueba aquí:
//
//   - todos los escenarios de contracts/v1/fixtures/vectors.json (secuencias, versiones,
//     épocas, cortes de control y vinculación), paso por paso;
//   - cada caso de registro y cada sobre de lote inválido de esos mismos vectores;
//   - el aislamiento entre cuentas (RLS) con el usuario de la aplicación;
//   - la concurrencia: un desafío no se usa dos veces y dos lotes con la misma secuencia no
//     duplican registros;
//   - los comandos de administración y el mantenimiento;
//   - la prueba de volumen (solo con ADELCLOUD_VOLUME=1).
//
// La API usa el usuario de la aplicación, que no es dueño de las tablas: así las políticas
// de seguridad por renglón se prueban de verdad.
//
// Para correrlas: scripts/dev-db.sh start && go test ./internal/integration/
package integration
