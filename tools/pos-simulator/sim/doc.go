// Package sim es el simulador de punto de venta de ADEL POS Cloud: una herramienta que se
// comporta como AD-EL POS frente a la nube, para probarla sin el punto de venta real.
//
// # Qué simula
//
//   - La identidad de una instalación (server_id y llave Ed25519) y su licencia.
//   - La vinculación con una sucursal: con clave de conexión o con la conexión automática
//     (contrato 1.1.0, sección 5 bis), que consulta primero y vincula sin clave.
//   - Una base de datos inventada pero coherente con las reglas de AD-EL POS: catálogos,
//     turnos de caja, cuentas de salón y para llevar, cobros, descuentos, cortesías,
//     cancelaciones, inventario y el historial del sistema anterior.
//   - La «tabla de salida»: el diario de cambios del que salen los lotes que se envían.
//   - El envío: la carga inicial (flujo «history»), los cambios (flujo «live»), los
//     reintentos con el mismo lote, la espera que pide la nube y los cortes de control (el
//     diario y el posterior a la carga inicial).
//   - Los casos difíciles: quedarse sin internet, restaurar un respaldo, empezar una época
//     nueva a propósito, importar otra vez el historial del sistema anterior, una copia de
//     la computadora, la hora mal puesta, desvincular y transferir a otra computadora.
//
// # Cómo guarda su estado
//
// Cada instalación simulada vive en una carpeta (opción --carpeta):
//
//	identidad.json    el server_id y la llave privada de la instalación (privado, 0600)
//	licencia.lic      la licencia vigente (JWS)
//	estado.json       la dirección de la nube, la época y sus partes, las secuencias y los
//	                  lotes pendientes
//	diario.jsonl.gz   la base simulada, como diario de cambios (una línea por cambio)
//	lotes/            los lotes ya armados que la nube todavía no confirma, y el último enviado
//
// El diario es a la vez la base y la tabla de salida: cada línea es un cambio con su
// posición, que crece siempre. El estado vigente de un registro es su última línea. El
// historial del sistema anterior no se guarda fila por fila: se vuelve a calcular siempre
// igual a partir de una semilla (ver legacy.go).
//
// # Las versiones
//
// Un registro de un tipo que solo se agrega viaja siempre con versión 1. Uno de un tipo que
// cambia viaja con versión 1 en la carga inicial y, en el flujo «live», con la posición de
// su cambio en el diario más 1, como recomienda el contrato (secciones 8.2 y 8.5). Así la
// versión de la carga inicial es menor que la de cualquier cambio enviado por «live».
//
// # La época
//
// La época sale de tres partes, con la fórmula de ejemplo del contrato (sección 11.2): una
// semilla propia, el OID de la base y el identificador del clúster de PostgreSQL. Restaurar
// un respaldo cambia el OID; hacerlo en otra computadora cambia además el clúster; y empezar
// una época nueva a propósito cambia la semilla (ver epoch.go).
//
// # Las dos reglas que todo punto de venta debe cumplir
//
//  1. Un lote se arma y se guarda ANTES de enviarlo. Si el envío falla o no llega la
//     respuesta, se reenvía exactamente el mismo lote (mismo batch_id y mismo contenido):
//     la nube lo reconoce y responde «duplicate: true» sin aplicarlo dos veces.
//  2. Los lotes de un flujo se envían en orden, uno a la vez. No se arma el siguiente con
//     otra secuencia mientras el anterior no esté confirmado o guardado como pendiente.
package sim
