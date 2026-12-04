package sim

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	cloudcontract "adelpos.example/cloud-contract"
)

// Los comandos que hablan con la nube y los que generan datos. Cada uno abre la carpeta de
// la instalación, hace su trabajo y deja guardado lo que cambió.

// Valores por omisión de «historial».
const (
	defaultHistoryAccounts = 200
	defaultLegacySales     = 2000
)

// --- Conexión con la nube ---------------------------------------------------------------

// normalizeURL deja la dirección de la nube como se guarda: sin diagonal final y sin la
// ruta de la API, por si alguien la pegó completa.
func normalizeURL(text string) (string, error) {
	address := strings.TrimRight(strings.TrimSpace(text), "/")
	address = strings.TrimSuffix(address, "/api/v1")
	withScheme := strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://")
	if _, err := cloudcontract.HostFromBaseURL(address); err != nil || !withScheme {
		return "", usageError("--url debe ser la dirección de la nube, por ejemplo https://cloud.sicrat.com")
	}
	return address, nil
}

// link es «vincular»: presenta la clave de vinculación y la licencia vigente.
func link(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("vincular")
	address := flags.set.String("url", "", "dirección de la nube")
	code := flags.set.String("clave", "", "clave de vinculación")
	environmentName := flags.set.String("entorno", "", "test o production")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("url", *address); err != nil {
		return err
	}
	if err := flags.require("clave", *code); err != nil {
		return err
	}
	normalized, err := normalizeURL(*address)
	if err != nil {
		return err
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	license, err := session.folder.loadLicense()
	if err != nil {
		return err
	}
	state := session.state
	state.URL = normalized
	switch *environmentName {
	case "":
	case "test", "production":
		state.Environment = *environmentName
	default:
		return usageError("--entorno debe ser test o production.")
	}

	client, err := session.client()
	if err != nil {
		return err
	}
	var response *cloudcontract.LinkResponse
	err = session.call(ctx, func() error {
		var linkErr error
		response, linkErr = client.Link(ctx, *code, license, appVersion)
		return linkErr
	})
	if err != nil {
		return explainLink(err)
	}

	state.Linked = true
	state.Link = &response.Link
	session.printf("Instalación vinculada con la sucursal «%s» de la cuenta «%s».", response.Link.BranchName, response.Link.AccountName)
	if err := session.adopt(response.Data); err != nil {
		return err
	}
	if err := session.folder.saveState(state); err != nil {
		return err
	}
	session.printCloud(response.Cloud)
	session.printData(response.Data)
	session.printClock(response.Clock)
	if !state.History.Complete {
		session.printf("Siguiente paso: pos-simulator historial --carpeta %s", session.folder.path)
	}
	return nil
}

// explainLink agrega a un rechazo de la vinculación lo que hay que hacer.
func explainLink(err error) error {
	rejected := apiErrorOf(err)
	if rejected == nil {
		return err
	}
	switch rejected.Code {
	case cloudcontract.CodeLinkCodeInvalid:
		return fmt.Errorf("%w\nLa clave no existe, ya se usó o venció: genera otra con «adelcloud admin clave-generar»", err)
	case cloudcontract.CodeLicenseInvalid:
		return fmt.Errorf("%w\nLa nube no aceptó la licencia (motivo: %s). Una licencia de «licencia-dev» solo sirve en una nube local", err, reasonOf(rejected))
	case cloudcontract.CodeLicenseNotAssigned:
		return fmt.Errorf("%w\nLa sucursal de esa clave tiene asignada otra licencia: revisa «adelcloud admin sucursal-licencia»", err)
	case cloudcontract.CodeRateLimited:
		return fmt.Errorf("%w\nLa nube pide esperar %d segundos antes de otro intento", err, rejected.RetryAfter)
	}
	return err
}

// reasonOf devuelve el motivo que la nube da en los detalles de un error, o un guion.
func reasonOf(rejected *cloudcontract.APIError) string {
	if reason, ok := rejected.Details["reason"].(string); ok && reason != "" {
		return reason
	}
	return "-"
}

// adopt compara lo que la nube dice tener de esta instalación con lo que aquí consta como
// enviado, y decide desde dónde se continúa:
//
//   - la nube no tiene nada de la época de esta base (vinculación nueva): la carga inicial
//     empieza de cero, con la misma época;
//   - la nube tiene esta época y coincide con lo enviado: se continúa donde se quedó;
//   - la nube tiene esta época pero no coincide: se estrena una época, que es la salida
//     segura cuando ya no se sabe qué recibió la nube.
func (session *Session) adopt(data cloudcontract.DataState) error {
	state := session.state
	if state.Epoch == "" {
		// Todavía no hay base: no hay nada que comparar.
		session.resetSending()
		return nil
	}
	if data.Epoch == nil || *data.Epoch != state.Epoch {
		if state.History.Started || state.Live.LastSequence > 0 {
			session.printf("  La nube no tiene nada de la época de esta base: la carga inicial empieza de cero.")
		}
		session.resetSending()
		return nil
	}
	if session.agrees(cloudcontract.StreamHistory, data.Streams.History.LastSequence) &&
		session.agrees(cloudcontract.StreamLive, data.Streams.Live.LastSequence) {
		return nil
	}
	epoch, err := newEpoch(session.environment.Random)
	if err != nil {
		return err
	}
	state.Epoch = epoch
	session.resetSending()
	session.printf("  La nube y esta instalación no coinciden en lo enviado: se estrena una época y la carga inicial empieza de cero.")
	return nil
}

// agrees dice si la última secuencia que la nube confirma en un flujo coincide con lo que
// aquí consta: la última confirmada, o una más si un lote se envió y su respuesta se perdió.
func (session *Session) agrees(stream string, cloudLast int64) bool {
	state := session.state
	prepared := state.Live.LastSequence
	if stream == cloudcontract.StreamHistory {
		prepared = state.History.LastSequence
	}
	var pending int64
	for _, batch := range state.Pending {
		if batch.Stream == stream {
			pending++
		}
	}
	confirmed := prepared - pending
	return cloudLast == confirmed || (pending > 0 && cloudLast == confirmed+1)
}

// askStatus consulta el estado en la nube.
func (session *Session) askStatus(ctx context.Context) (*cloudcontract.StatusResponse, error) {
	client, err := session.client()
	if err != nil {
		return nil, err
	}
	var response *cloudcontract.StatusResponse
	err = session.call(ctx, func() error {
		var statusErr error
		response, statusErr = client.Status(ctx)
		return statusErr
	})
	return response, err
}

// printCloud muestra el estado de la función «cloud» que reporta la nube.
func (session *Session) printCloud(cloud cloudcontract.CloudState) {
	text := "inactiva"
	if cloud.Active {
		text = "activa"
	}
	session.printf("  Función cloud:      %s (%s)", text, cloud.Reason)
	if cloud.LicenseRevision != nil {
		session.printf("  Licencia:           %s, revisión %d", cloud.LicenseID, *cloud.LicenseRevision)
	}
	if cloud.Until != nil {
		line := "  Vigente hasta:      " + *cloud.Until
		if cloud.GraceEndsAt != nil {
			line += " (con tolerancia, hasta " + *cloud.GraceEndsAt + ")"
		}
		session.printf("%s", line)
	}
}

// printData muestra lo que la nube dice haber recibido de la sucursal.
func (session *Session) printData(data cloudcontract.DataState) {
	epoch := "ninguna todavía"
	if data.Epoch != nil {
		epoch = *data.Epoch
	}
	session.printf("  Época en la nube:   %s", epoch)
	history := data.Streams.History
	progress := "sin empezar"
	switch {
	case history.Complete:
		progress = fmt.Sprintf("completa, %d registros en %d lotes", history.SentRecords, history.LastSequence)
	case history.LastSequence > 0:
		progress = fmt.Sprintf("en curso, %d de %d registros en %d lotes", history.SentRecords, history.TotalRecords, history.LastSequence)
	}
	session.printf("  Carga inicial:      %s", progress)
	session.printf("  Cambios («live»):   %d lotes", data.Streams.Live.LastSequence)
	if len(data.LegacyBatchesComplete) > 0 {
		session.printf("  Historial anterior: completo (lote %s)", strings.Join(data.LegacyBatchesComplete, ", "))
	}
	session.printf("  En cuarentena:      %d registros", data.QuarantinedRecords)
	session.printf("  Faltan al restaurar: %d registros", data.MissingAfterRestore)
}

// printClock muestra la diferencia de hora que midió la nube.
func (session *Session) printClock(clock cloudcontract.ClockState) {
	warning := "sin aviso"
	if clock.Warning {
		warning = "CON AVISO: la hora de la computadora está mal"
	}
	session.printf("  Reloj:              desfase de %d segundos (%s)", clock.SkewSeconds, warning)
}

// status es «estado»: lo que guarda la carpeta y lo que reporta la nube.
func status(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("estado")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	state := session.state
	session.printf("Instalación simulada en %s", session.folder.path)
	session.printf("  server_id:          %s", session.identity.ServerID)
	linked := "no"
	if state.Linked {
		linked = "sí"
		if state.Link != nil {
			linked = fmt.Sprintf("sí, con la sucursal «%s» de la cuenta «%s»", state.Link.BranchName, state.Link.AccountName)
		}
	}
	session.printf("  Vinculada:          %s", linked)
	address := "sin definir"
	if state.URL != "" {
		address = state.URL + " (entorno " + state.Environment + ")"
	}
	session.printf("  Nube:               %s", address)
	epoch := "sin base todavía"
	if state.Epoch != "" {
		epoch = state.Epoch
	}
	session.printf("  Época de la base:   %s", epoch)
	session.printf("  Base:               %d cambios en el diario, %d cuentas", session.base.position, session.base.Count("restaurant_accounts"))
	session.printf("  Lotes armados:      history #%d, live #%d; sin confirmar: %d",
		state.History.LastSequence, state.Live.LastSequence, len(state.Pending))
	if state.ClockOffsetSeconds != 0 {
		session.printf("  Reloj corrido:      %s", time.Duration(state.ClockOffsetSeconds)*time.Second)
	}
	if state.URL == "" {
		return nil
	}

	session.printf("Lo que reporta la nube:")
	response, err := session.askStatus(ctx)
	if err != nil {
		rejected := apiErrorOf(err)
		if rejected != nil && (rejected.Code == cloudcontract.CodeInstallationUnlinked || rejected.Code == cloudcontract.CodeInstallationNotLinked) {
			session.printf("  Esta instalación no está vinculada (%s, motivo: %s).", rejected.Code, reasonOf(rejected))
			if state.Linked {
				state.Linked = false
				return session.folder.saveState(state)
			}
			return nil
		}
		return err
	}
	session.printf("  Sucursal:           «%s», cuenta «%s», vinculada el %s", response.Link.BranchName, response.Link.AccountName, response.Link.LinkedAt)
	session.printCloud(response.Cloud)
	session.printData(response.Data)
	session.printClock(response.Clock)
	if response.LastContactAt != nil {
		session.printf("  Último contacto:    %s", *response.LastContactAt)
	}
	return nil
}

// licenseDeliver es «licencia-entregar»: entrega a la nube la licencia vigente.
func licenseDeliver(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("licencia-entregar")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	license, err := session.folder.loadLicense()
	if err != nil {
		return err
	}
	client, err := session.client()
	if err != nil {
		return err
	}
	var response *cloudcontract.LicenseResponse
	err = session.call(ctx, func() error {
		var deliverErr error
		response, deliverErr = client.DeliverLicense(ctx, license)
		return deliverErr
	})
	if err != nil {
		return session.explain(err)
	}
	note := "la nube ya la tenía"
	if response.License.Changed {
		note = "la nube la guardó"
	}
	session.printf("Licencia entregada: %s, revisión %d (%s).", response.License.LicenseID, response.License.LicenseRevision, note)
	session.printCloud(response.Cloud)
	return nil
}

// unlink es «desvincular»: la instalación se desconecta de su sucursal.
func unlink(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("desvincular")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	client, err := session.client()
	if err != nil {
		return err
	}
	var response *cloudcontract.UnlinkResponse
	err = session.call(ctx, func() error {
		var unlinkErr error
		response, unlinkErr = client.Unlink(ctx)
		return unlinkErr
	})
	if err != nil {
		return session.explain(err)
	}
	session.state.Linked = false
	session.state.Link = nil
	if err := session.folder.saveState(session.state); err != nil {
		return err
	}
	session.printf("Instalación desvinculada el %s. La nube conserva los datos que ya recibió.", response.UnlinkedAt)
	return nil
}

// --- Datos ------------------------------------------------------------------------------

// generate crea la base de un restaurante: los catálogos, «accounts» cuentas ya cerradas
// repartidas en los «days» días anteriores a hoy, y «legacySales» ventas del sistema
// anterior. Con days en cero se calcula a razón de unas sesenta cuentas por día.
func (session *Session) generate(accounts int, legacySales int, days int) error {
	state := session.state
	var seed [8]byte
	if _, err := io.ReadFull(session.environment.Random, seed[:]); err != nil {
		return fmt.Errorf("no se pudieron generar números al azar: %w", err)
	}
	epoch, err := newEpoch(session.environment.Random)
	if err != nil {
		return err
	}
	state.Seed = binary.BigEndian.Uint64(seed[:])
	state.Epoch = epoch
	state.Legacy = nil

	location, err := time.LoadLocation(timezoneName)
	if err != nil {
		return fmt.Errorf("la zona horaria del restaurante no se reconoce: %w", err)
	}
	if days <= 0 {
		days = min(max(accounts/60, 1), 60)
	}
	local := session.now().In(location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	first := today.AddDate(0, 0, -days)
	// El punto de venta se «instaló» la mañana del primer día.
	installedAt := first.Add(9 * time.Hour)

	generator := rand.New(rand.NewPCG(state.Seed, 1))
	createWorld(session.base, generator, installedAt)
	if legacySales > 0 {
		state.Legacy = newLegacy(session.base, generator, legacySales, installedAt)
	}
	world, err := loadWorld(session.base)
	if err != nil {
		return err
	}
	simulation := newSimulation(session.base, world, generator, installedAt)
	for index := 0; index < days; index++ {
		count := accounts / days
		if index < accounts%days {
			count++
		}
		if count > 0 {
			simulation.RunDay(first.AddDate(0, 0, index), count)
		}
	}
	if err := simulation.snapshotOpenAccounts(); err != nil {
		return err
	}
	state.SimulatedUntil = instant(simulation.now)
	session.resetSending()
	return session.save()
}

// describeBase muestra un resumen de la base.
func (session *Session) describeBase() {
	base := session.base
	session.printf("  Base: %d cuentas, %d renglones del libro de ventas, %d pagos y %d turnos de caja.",
		base.Count("restaurant_accounts"), base.Count("sales_recognitions"), base.Count("payments"), base.Count("cash_shifts"))
	if legacy := session.state.Legacy; legacy != nil {
		session.printf("  Historial del sistema anterior: %d ventas (%d registros), lote %s.", legacy.Sales, legacy.Records, legacy.BatchID)
	}
	session.printf("  Época de la base: %s", session.state.Epoch)
}

// simulation prepara la generación de actividad, que continúa desde la última hora simulada.
func (session *Session) simulation() (*Simulation, error) {
	world, err := loadWorld(session.base)
	if err != nil {
		return nil, err
	}
	clock := session.now()
	if last, ok := cloudcontract.ParseInstant(session.state.SimulatedUntil); ok {
		clock = last
	}
	return newSimulation(session.base, world, session.rng(), clock), nil
}

// requireHistoryComplete devuelve un error si la carga inicial de la época no ha terminado.
func (session *Session) requireHistoryComplete() error {
	if !session.state.History.Complete {
		return errors.New("la carga inicial no está completa: termínala con «historial»")
	}
	return nil
}

// cloudHasLegacy pregunta a la nube si ya tiene completo el historial del sistema anterior
// de esta base. Si lo tiene, no hace falta reenviar sus filas.
func (session *Session) cloudHasLegacy(ctx context.Context) (bool, error) {
	legacy := session.state.Legacy
	if legacy == nil {
		return false, nil
	}
	response, err := session.askStatus(ctx)
	if err != nil {
		return false, session.explain(err)
	}
	for _, batchID := range response.Data.LegacyBatchesComplete {
		if batchID == legacy.BatchID {
			return true, nil
		}
	}
	return false, nil
}

// runHistory sube la carga inicial de la época vigente, o la continúa donde se quedó.
func (session *Session) runHistory(ctx context.Context, batchSize int, compress bool) error {
	state := session.state
	if state.History.Complete {
		session.printf("La carga inicial de esta época ya está completa en la nube.")
		return nil
	}
	if !state.History.Started {
		skipLegacy, err := session.cloudHasLegacy(ctx)
		if err != nil {
			return err
		}
		session.startHistory(batchSize, skipLegacy)
		if err := session.folder.saveState(state); err != nil {
			return err
		}
		if skipLegacy {
			session.printf("La nube ya tiene completo el historial del sistema anterior: sus filas no se reenvían.")
		}
		session.printf("Carga inicial: %d registros, en lotes de hasta %d.", state.History.Total, batchSize)
	} else {
		session.printf("La carga inicial continúa donde se quedó: van %d de %d registros.", state.History.Sent, state.History.Total)
	}

	started := session.environment.Now()
	before := len(session.sent)
	if err := session.uploadHistory(ctx, compress); err != nil {
		return err
	}
	elapsed := session.environment.Now().Sub(started).Round(time.Millisecond)
	session.printf("Carga inicial completa: %d lotes en %s.", len(session.sent)-before, elapsed)
	if len(session.sent) > 0 {
		// Es el total de la sucursal, no solo lo de esta carga: incluye lo que quedó marcado
		// en restauraciones anteriores.
		if missing := session.sent[len(session.sent)-1].Data.MissingAfterRestore; missing > 0 {
			session.printf("La nube conserva, marcados, %d registros que tenía y que ya no están en la base del punto de venta (se perdieron al restaurar).", missing)
		}
	}
	return nil
}

// history es «historial»: genera la base si hace falta y sube la carga inicial.
func history(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("historial")
	accounts := flags.set.Int("cuentas", defaultHistoryAccounts, "cuentas cerradas de días anteriores")
	legacySales := flags.set.Int("legacy-ventas", defaultLegacySales, "ventas del sistema anterior")
	batchSize := flags.set.Int("por-lote", defaultBatchSize, "registros por lote")
	days := flags.set.Int("dias", 0, "días en que se reparten las cuentas")
	onlyGenerate := flags.set.Bool("solo-generar", false, "no subir nada")
	compress := flags.set.Bool("gzip", false, "enviar comprimido")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *accounts < 0 || *legacySales < 0 || *days < 0 {
		return usageError("--cuentas, --legacy-ventas y --dias no pueden ser negativos.")
	}
	if *batchSize < 1 || *batchSize > defaultBatchSize {
		return usageError(fmt.Sprintf("--por-lote va de 1 a %d registros.", defaultBatchSize))
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	if session.base.position == 0 {
		session.printf("Generando la base: %d cuentas y %d ventas del sistema anterior.", *accounts, *legacySales)
		if err := session.generate(*accounts, *legacySales, *days); err != nil {
			return err
		}
		session.describeBase()
	} else {
		session.printf("La base de esta carpeta ya tiene datos: se sube lo que hay.")
	}
	if *onlyGenerate {
		return nil
	}
	if !session.state.Linked {
		session.printf("La instalación no está vinculada: la base queda lista. Después de «vincular», repite «historial» para subirla.")
		return nil
	}
	return session.runHistory(ctx, *batchSize, *compress)
}

// operate es «operar»: un rato de operación de hoy, y el envío de sus cambios.
func operate(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("operar")
	accounts := flags.set.Int("cuentas", 50, "cuentas que se atienden")
	closeShift := flags.set.Bool("cerrar-turno", false, "cerrar los turnos al terminar")
	compress := flags.set.Bool("gzip", false, "enviar comprimido")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *accounts < 0 {
		return usageError("--cuentas no puede ser negativo.")
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	if session.base.position == 0 {
		if err := session.generate(0, 0, 1); err != nil {
			return err
		}
		session.printf("La base estaba vacía: se crearon los catálogos del restaurante.")
	}
	if session.state.History.Started && !session.state.History.Complete {
		return errors.New("la carga inicial está a medias: termínala con «historial» antes de seguir operando")
	}

	before := session.base.position
	simulation, err := session.simulation()
	if err != nil {
		return err
	}
	if err := simulation.RunLive(session.now(), *accounts, *closeShift); err != nil {
		return err
	}
	session.state.SimulatedUntil = instant(simulation.now)
	if err := session.save(); err != nil {
		return err
	}
	session.printf("Operación simulada: %d cuentas, %d cambios en la base.", *accounts, session.base.position-before)
	return session.sendLive(ctx, *compress)
}

// checkpoint es «corte-control»: manda a la nube cuántos renglones y qué importes tiene la
// base, para que compare con lo que ha recibido. Falla si no cuadra.
func checkpoint(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("corte-control")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	if err := session.requireLinked(); err != nil {
		return err
	}
	if err := session.requireHistoryComplete(); err != nil {
		return err
	}
	tables := operationCheckpoint(session.base)
	if legacy := session.state.Legacy; legacy != nil {
		tables = append(tables, legacyCheckpoint(legacy)...)
	}
	id, data := checkpointRecord(session.rng(), session.now(), tables)
	session.base.Put("ledger_checkpoint", id, data)
	if err := session.save(); err != nil {
		return err
	}
	session.printf("Corte de control %s, con %d tablas.", id, len(tables))
	if err := session.sendLive(ctx, false); err != nil {
		return err
	}
	result := ""
	for _, response := range session.sent {
		for _, compared := range response.Checkpoints {
			if compared.ID == id {
				result = compared.Result
			}
		}
	}
	// Si el corte no cuadra, el envío ya falló con su explicación (ver confirm). Aquí llegan
	// solo los que cuadran y los que la nube no pudo comparar.
	switch result {
	case "match":
		session.printf("El corte de control cuadra: la nube tiene lo mismo que esta base.")
		return nil
	case "":
		return errors.New("la nube no respondió el resultado del corte de control")
	}
	return fmt.Errorf("la nube no comparó el corte de control (resultado «%s»)", result)
}

// --- Casos de prueba --------------------------------------------------------------------

// lastSentBatch devuelve el archivo y el contenido del último lote confirmado: el del flujo
// «live» si lo hay, y si no el de la carga inicial.
func (session *Session) lastSentBatch() ([]byte, error) {
	file := session.state.LastSent[cloudcontract.StreamLive]
	if file == "" {
		file = session.state.LastSent[cloudcontract.StreamHistory]
	}
	if file == "" {
		return nil, errors.New("todavía no hay ningún lote enviado: usa «historial» u «operar» primero")
	}
	return session.folder.readBatch(file)
}

// repeat es «repetir»: reenvía idéntico el último lote confirmado. La nube debe reconocerlo
// y no aplicarlo otra vez.
func repeat(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("repetir")
	compress := flags.set.Bool("gzip", false, "enviar comprimido")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	if err := session.requireLinked(); err != nil {
		return err
	}
	body, err := session.lastSentBatch()
	if err != nil {
		return err
	}
	client, err := session.client()
	if err != nil {
		return err
	}
	var response *cloudcontract.BatchResponse
	err = session.call(ctx, func() error {
		var sendErr error
		response, sendErr = client.SendBatch(ctx, body, *compress || len(body) > maxPlainBody)
		return sendErr
	})
	if err != nil {
		return session.explain(err)
	}
	if !response.Duplicate {
		return errors.New("la nube aplicó otra vez un lote repetido: debía marcarlo «duplicate»")
	}
	session.printf("Lote %s #%d reenviado idéntico: la nube lo reconoció como repetido y no lo aplicó otra vez.",
		response.Stream, response.AcceptedSequence)
	return nil
}

// offline es «sin-internet»: la operación sigue sin conexión, los lotes se acumulan en la
// carpeta y, al regresar el internet, se envían en orden.
func offline(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("sin-internet")
	batches := flags.set.Int("lotes", 10, "lotes que se acumulan")
	accounts := flags.set.Int("cuentas", 2, "cuentas por lote")
	compress := flags.set.Bool("gzip", false, "enviar comprimido")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *batches < 1 || *accounts < 1 {
		return usageError("--lotes y --cuentas empiezan en 1.")
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	if err := session.requireLinked(); err != nil {
		return err
	}
	if err := session.requireHistoryComplete(); err != nil {
		return err
	}
	simulation, err := session.simulation()
	if err != nil {
		return err
	}
	session.printf("Sin internet: la operación sigue y los lotes se guardan en la carpeta.")
	for round := 0; round < *batches; round++ {
		if err := simulation.RunLive(session.now(), *accounts, false); err != nil {
			return err
		}
		session.state.SimulatedUntil = instant(simulation.now)
		if _, err := session.prepareLive(defaultBatchSize, *compress); err != nil {
			return err
		}
	}
	if err := session.save(); err != nil {
		return err
	}
	session.printf("  %d lotes armados y guardados, sin enviar.", len(session.state.Pending))
	session.printf("Regresó el internet: los lotes se envían en orden.")
	return session.sendPending(ctx, *compress)
}

// cutBeforeLastAccounts devuelve la posición del diario justo antes de que se abriera la
// «count»-ésima cuenta más reciente, y cuántas cuentas se pierden al regresar ahí.
func cutBeforeLastAccounts(base *Base, count int) (position int64, lost int, err error) {
	rows := base.Rows("restaurant_accounts")
	if len(rows) == 0 {
		return 0, 0, errors.New("la base no tiene cuentas que perder")
	}
	sort.Slice(rows, func(first int, second int) bool {
		return intOf(rows[first].Data, "folio") > intOf(rows[second].Data, "folio")
	})
	if count > len(rows) {
		count = len(rows)
	}
	target := rows[count-1].ID
	for _, entry := range base.entries {
		if entry.Type == "restaurant_accounts" && entry.ID == target {
			return entry.Position - 1, count, nil
		}
	}
	return 0, 0, errors.New("no se encontró la cuenta en el diario")
}

// restore es «restaurar»: la base regresa a un respaldo. Cambia la época, se olvida todo lo
// enviado y la carga inicial se sube otra vez. Con --perder el respaldo es anterior a las
// últimas cuentas, que se pierden. Con --desde el respaldo es la base de otra instalación:
// es lo que pasa al cambiar de computadora.
func restore(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("restaurar")
	lose := flags.set.Int("perder", 0, "cuentas recientes que se pierden")
	source := flags.set.String("desde", "", "carpeta de otra instalación")
	batchSize := flags.set.Int("por-lote", defaultBatchSize, "registros por lote")
	compress := flags.set.Bool("gzip", false, "enviar comprimido")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *lose < 0 {
		return usageError("--perder no puede ser negativo.")
	}
	if *batchSize < 1 || *batchSize > defaultBatchSize {
		return usageError(fmt.Sprintf("--por-lote va de 1 a %d registros.", defaultBatchSize))
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	state := session.state

	if *source != "" {
		origin, err := openFolder(*source, false)
		if err != nil {
			return err
		}
		originState, err := origin.loadState()
		if err != nil {
			return err
		}
		originBase, err := origin.loadBase()
		if err != nil {
			return err
		}
		if originBase.position == 0 {
			return fmt.Errorf("la carpeta %s no tiene base que restaurar", origin.path)
		}
		// La base de la otra instalación reemplaza a la de esta carpeta. La identidad, la
		// licencia y la vinculación de esta carpeta no cambian.
		originBase.dirty = true
		session.base = originBase
		state.Seed, state.Legacy, state.SimulatedUntil = originState.Seed, originState.Legacy, originState.SimulatedUntil
		session.printf("Respaldo tomado de %s: %d cambios en el diario.", origin.path, originBase.position)
	}
	if session.base.position == 0 {
		return errors.New("esta carpeta no tiene base que restaurar: genera una con «historial»")
	}
	if *lose > 0 {
		cut, lost, err := cutBeforeLastAccounts(session.base, *lose)
		if err != nil {
			return err
		}
		changes := session.base.Truncate(cut)
		session.printf("El respaldo es anterior a las últimas %d cuentas: se perdieron, con %d cambios del diario.", lost, changes)
	}

	epoch, err := newEpoch(environment.Random)
	if err != nil {
		return err
	}
	state.Epoch = epoch
	session.resetSending()

	// La foto de las cuentas abiertas se toma otra vez: la del respaldo ya no corresponde.
	simulation, err := session.simulation()
	if err != nil {
		return err
	}
	if now := session.now(); now.After(simulation.now) {
		simulation.now = now
	}
	if err := simulation.snapshotOpenAccounts(); err != nil {
		return err
	}
	state.SimulatedUntil = instant(simulation.now)
	if err := session.save(); err != nil {
		return err
	}
	session.printf("Base restaurada. Época nueva: %s", epoch)
	if !state.Linked {
		session.printf("La instalación no está vinculada: después de «vincular», sube la carga inicial con «historial».")
		return nil
	}
	return session.runHistory(ctx, *batchSize, *compress)
}

// copyBatch es «copia»: reenvía una secuencia ya enviada con otro contenido, en la misma
// época. Es lo que haría una copia de la instalación que siguiera enviando por su cuenta.
// La nube debe rechazarla con «sequence_conflict»; si la acepta, el comando falla.
func copyBatch(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("copia")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	if err := session.requireLinked(); err != nil {
		return err
	}
	body, err := session.lastSentBatch()
	if err != nil {
		return err
	}
	// El mismo lote, con otro identificador y otra hora: misma secuencia, otro contenido.
	var batch envelope
	if err := json.Unmarshal(body, &batch); err != nil {
		return fmt.Errorf("el último lote enviado no se pudo leer: %w", err)
	}
	if batch.BatchID, err = randomUUID(environment.Random); err != nil {
		return err
	}
	batch.CreatedAt = instant(session.now())
	changed, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("no se pudo armar la copia del lote: %w", err)
	}
	client, err := session.client()
	if err != nil {
		return err
	}
	err = session.call(ctx, func() error {
		_, sendErr := client.SendBatch(ctx, changed, len(changed) > maxPlainBody)
		return sendErr
	})
	if err == nil {
		return errors.New("la nube aceptó una secuencia repetida con otro contenido: debía rechazarla con «sequence_conflict»")
	}
	rejected := apiErrorOf(err)
	if rejected == nil || rejected.Code != cloudcontract.CodeSequenceConflict {
		return session.explain(err)
	}
	session.printf("La nube rechazó la copia del lote %s #%d con «sequence_conflict», como debe.", batch.Stream, batch.Sequence)
	session.printf("Queda una alerta para el administrador: adelcloud admin alertas")
	return nil
}

// clockShift es «reloj»: corre la hora del punto de venta simulado. Desde ese momento firma
// sus peticiones con la hora corrida, y la nube debe avisar del desfase.
func clockShift(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("reloj")
	offset := flags.set.String("desfase", "0", "cuánto se corre la hora")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	shift, err := time.ParseDuration(*offset)
	if err != nil {
		return usageError("--desfase es una duración como 48h, -90m o 0.")
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	state := session.state
	state.ClockOffsetSeconds = int64(shift / time.Second)
	if err := session.folder.saveState(state); err != nil {
		return err
	}
	if state.ClockOffsetSeconds == 0 {
		session.printf("El punto de venta simulado vuelve a usar la hora real.")
	} else {
		session.printf("La hora del punto de venta simulado queda corrida %s: con ella firma sus peticiones.", shift)
	}
	if !state.Linked || state.URL == "" {
		return nil
	}
	response, err := session.askStatus(ctx)
	if err != nil {
		return session.explain(err)
	}
	session.printClock(response.Clock)
	return nil
}
