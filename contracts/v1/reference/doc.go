// Package cloudcontract es el código de referencia del contrato v1 entre AD-EL POS y
// ADEL POS Cloud (contracts/v1/CONTRATO_NUBE_ADEL_POS.md).
//
// Solo usa la biblioteca estándar de Go. Sirve para tres cosas:
//
//   - como ejemplo legible de cada regla del contrato: cómo se arma cada mensaje firmado,
//     cómo se normaliza la clave de conexión, cómo se valida un decimal, un lote o un
//     registro;
//   - como base de la integración de AD-EL POS, que puede copiarlo y adaptarlo;
//   - como biblioteca del propio servicio de la nube, que valida con este mismo código.
//     Así el servicio y la referencia nunca difieren.
//
// Si este código y el contrato difieren, manda el contrato.
//
// Las pruebas del paquete (go test ./...) ejecutan los casos de ../fixtures/vectors.json
// que no necesitan un servidor.
package cloudcontract

// ContractVersion es la versión del contrato que implementa este código. La etiqueta del
// repositorio es «v1.0.0-rc.1»: la versión 1.0, candidata 1.
const ContractVersion = "1.0.0-rc.1"

// SchemaVersion es el valor de «schema_version» en cada lote.
const SchemaVersion = "1.0"
