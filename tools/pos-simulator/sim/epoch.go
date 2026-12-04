package sim

import (
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// La época de datos (contrato, sección 11.2): el texto que identifica a la base del punto de
// venta. Cambia cuando esa base se restaura o se crea de nuevo, y cuando el punto de venta
// empieza una época nueva a propósito.
//
// El simulador usa la fórmula de ejemplo del contrato, que es la de AD-EL POS:
//
//	md5(semilla ‖ ':' ‖ OID de la base ‖ ':' ‖ system_identifier del clúster)
//
// La semilla es un UUID propio que el punto de venta guarda en su base. Las otras dos partes
// son de PostgreSQL. Cada caso cambia una parte distinta:
//
//	restaurar un respaldo en la misma computadora   la base se crea de nuevo: otro OID
//	restaurar el respaldo en otra computadora       otro clúster: otro system_identifier
//	empezar una época nueva a propósito             otra semilla
//
// Restaurar la carpeta de datos completa de PostgreSQL (una copia de la carpeta, Time Machine
// o una instantánea de máquina virtual) no cambia ninguna de las tres. La nube lo nota porque
// las secuencias retroceden, responde «sequence_conflict», y la salida es empezar una época
// nueva a propósito.

// firstDatabaseOID es el OID que PostgreSQL da a la primera base de un clúster nuevo. Dos
// computadoras recién instaladas dan el mismo número: por eso la fórmula lleva también el
// identificador del clúster.
const firstDatabaseOID = 16385

// restoredDatabaseOIDStep es cuánto crece el OID de la base al restaurar un respaldo: la base
// se borra y se crea de nuevo, y cada objeto restaurado gasta un OID. En la prueba que hizo
// AD-EL POS con su procedimiento real, el OID pasó de 16385 a 23042.
const restoredDatabaseOIDStep = 6657

// epochOf calcula la época con la fórmula. Como AD-EL POS, escribe el md5 con forma de UUID
// (36 caracteres, con guiones). Para la nube es un texto opaco: solo lo compara con los que
// ya vio.
func epochOf(seed string, databaseOID uint32, systemIdentifier uint64) string {
	sum := md5.Sum([]byte(fmt.Sprintf("%s:%d:%d", seed, databaseOID, systemIdentifier)))
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

// newSystemIdentifier inventa el identificador de un clúster de PostgreSQL: un entero de 64
// bits distinto en cada instalación de PostgreSQL.
func newSystemIdentifier(random io.Reader) (uint64, error) {
	var raw [8]byte
	for {
		if _, err := io.ReadFull(random, raw[:]); err != nil {
			return 0, fmt.Errorf("no se pudieron generar números al azar: %w", err)
		}
		// El cero se reserva para «la carpeta todavía no tiene clúster».
		if identifier := binary.BigEndian.Uint64(raw[:]); identifier != 0 {
			return identifier, nil
		}
	}
}

// ensureDatabase da a la carpeta lo que le falte de PostgreSQL para calcular una época: el
// identificador de su clúster y el OID de su base. Una carpeta de una versión anterior del
// simulador no los trae. No cambia la época vigente.
func (session *Session) ensureDatabase() error {
	state := session.state
	if state.SystemIdentifier == 0 {
		identifier, err := newSystemIdentifier(session.environment.Random)
		if err != nil {
			return err
		}
		state.SystemIdentifier = identifier
	}
	if state.DatabaseOID == 0 {
		state.DatabaseOID = firstDatabaseOID
	}
	return nil
}

// recreateDatabase es lo que pasa en PostgreSQL al generar la base o al restaurar un
// respaldo: la base se crea de nuevo y recibe otro OID. La primera base de la carpeta recibe
// el de un clúster nuevo; las siguientes, uno mayor.
func (session *Session) recreateDatabase() error {
	state := session.state
	first := state.DatabaseOID == 0
	if err := session.ensureDatabase(); err != nil {
		return err
	}
	if !first {
		state.DatabaseOID += restoredDatabaseOIDStep
	}
	return nil
}

// newEpochSeed cambia la semilla de la época por una nueva.
func (session *Session) newEpochSeed() error {
	seed, err := randomUUID(session.environment.Random)
	if err != nil {
		return err
	}
	session.state.EpochSeed = seed
	return nil
}

// refreshEpoch calcula la época con sus tres partes y la deja como la vigente. Quien la llama
// acaba de cambiar una de las partes, así que la época debe salir distinta.
func (session *Session) refreshEpoch() error {
	state := session.state
	if state.EpochSeed == "" || state.DatabaseOID == 0 || state.SystemIdentifier == 0 {
		return errors.New("a la época le falta una de sus partes: la semilla, el OID de la base o el identificador del clúster")
	}
	epoch := epochOf(state.EpochSeed, state.DatabaseOID, state.SystemIdentifier)
	if epoch == state.Epoch {
		return errors.New("la época nueva salió igual a la anterior: ninguna de sus partes cambió")
	}
	state.Epoch = epoch
	return nil
}

// epochOfNewBase calcula la época de una base recién generada en la carpeta: PostgreSQL le da
// su OID y el punto de venta crea su semilla.
func (session *Session) epochOfNewBase() error {
	if err := session.recreateDatabase(); err != nil {
		return err
	}
	if err := session.newEpochSeed(); err != nil {
		return err
	}
	return session.refreshEpoch()
}

// epochAfterRestore calcula la época de una base restaurada de un respaldo. La semilla es la
// que traía el respaldo (seed); lo que cambia es el OID, porque la base se creó de nuevo. Con
// el respaldo de otra computadora cambia además el identificador del clúster, que es el de
// esta carpeta.
func (session *Session) epochAfterRestore(seed string) error {
	if err := session.recreateDatabase(); err != nil {
		return err
	}
	session.state.EpochSeed = seed
	if seed == "" {
		// El respaldo es de una versión anterior del simulador, que no guardaba la semilla.
		if err := session.newEpochSeed(); err != nil {
			return err
		}
	}
	return session.refreshEpoch()
}

// epochOnPurpose empieza una época nueva a propósito: cambia la semilla. La base es la misma,
// así que su OID y su clúster no cambian.
func (session *Session) epochOnPurpose() error {
	if err := session.ensureDatabase(); err != nil {
		return err
	}
	if err := session.newEpochSeed(); err != nil {
		return err
	}
	return session.refreshEpoch()
}
