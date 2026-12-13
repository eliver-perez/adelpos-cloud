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

// link es «vincular»: comprueba que la nube sea de su entorno y, si lo es, presenta la clave
// de vinculación y la licencia vigente.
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
	if err := session.checkEnvironment(ctx, client); err != nil {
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
	return session.linked(response)
}

// linked guarda y muestra una vinculación recién hecha, con clave o automática: la anota en el
// estado, adopta lo que la nube ya tiene de ella (contrato, sección 5.7) y dice el paso que
// sigue.
func (session *Session) linked(response *cloudcontract.LinkResponse) error {
	state := session.state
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

// privacyNotice es el aviso que AD-EL POS muestra antes de vincular en automático. El
// simulador lo imprime y lo da por aceptado por quien ejecutó el comando.
const privacyNotice = `Aviso: al conectar, AD-EL POS enviará a ADEL POS Cloud los datos de operación de esta
sucursal (ventas, cobros, cancelaciones, catálogos, inventario y cortes) para los reportes en
línea. Los datos siguen guardados en el restaurante.`

// autoLink vincula la instalación sin clave de conexión (contrato, sección 5 bis). Hace lo que
// hará AD-EL POS: consulta el entorno, consulta qué pasaría (POST /links/auto/check), muestra la
// cuenta y la sucursal y el aviso, y vincula (POST /links/auto) con el branch_id de la consulta
// en expected_branch_id (contrato 1.1.1): así nunca se vincula a una sucursal que no se mostró.
// Con --solo-consultar se detiene después de la consulta.
func autoLink(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("vincular-auto")
	address := flags.set.String("url", "", "dirección de la nube")
	environmentName := flags.set.String("entorno", "", "test o production")
	checkOnly := flags.set.Bool("solo-consultar", false, "consulta y no vincula")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("url", *address); err != nil {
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
	if err := session.checkEnvironment(ctx, client); err != nil {
		return err
	}

	// 1. La consulta: no vincula ni escribe nada en la nube.
	var check *cloudcontract.AutoLinkCheckResponse
	err = session.call(ctx, func() error {
		var checkErr error
		check, checkErr = client.AutoLinkCheck(ctx, license, appVersion)
		return checkErr
	})
	if err != nil {
		return explainAutoLink(err)
	}
	if check.Cloud != nil {
		session.printCloud(*check.Cloud)
	}
	// El destino que se muestra es el que se confirma al vincular: AD-EL POS lo compara por su
	// branch_id, no por el nombre (contrato 1.1.1).
	expectedBranchID := ""
	if check.Link != nil {
		expectedBranchID = check.Link.BranchID
	}
	switch check.Result {
	case cloudcontract.AutoLinkReady:
		session.printf("La nube encontró la sucursal «%s» de la cuenta «%s».", check.Link.BranchName, check.Link.AccountName)
		session.printBranchID(check.Link)
		if check.Link.ReplacesInstallation {
			session.printf("Al vincular, esta computadora reemplazará a la que está conectada ahora: el propietario lo aprobó.")
		}
	case cloudcontract.AutoLinkAlreadyLinked:
		session.printf("Esta instalación ya está vinculada con la sucursal «%s» de la cuenta «%s»: vincular conserva la vinculación.",
			check.Link.BranchName, check.Link.AccountName)
		session.printBranchID(check.Link)
	case cloudcontract.AutoLinkRejected:
		rejection := check.Error
		if rejection == nil {
			return fmt.Errorf("la consulta respondió «rejected» sin el objeto «error»")
		}
		session.printf("La nube no puede vincular en automático (%s): %s", rejection.Code, rejection.Message)
		// Con un reemplazo pendiente, la consulta trae el destino y en qué va la solicitud de
		// esta computadora (contrato 1.1.0, sección 5 bis.6): AD-EL POS los muestra, con el
		// aviso, antes de «Pedir el cambio», porque ese botón también puede vincular.
		if rejection.Code == cloudcontract.CodeReplacementPendingApproval {
			if check.Link != nil {
				session.printf("Destino: la sucursal «%s» de la cuenta «%s», en lugar de la computadora conectada ahora.",
					check.Link.BranchName, check.Link.AccountName)
				session.printBranchID(check.Link)
			}
			session.printReplacement(check.Replacement)
		}
		// Con un reemplazo pendiente, AD-EL POS deja pedir la aprobación: es la vinculación
		// la que guarda la solicitud. Con cualquier otro motivo, ofrece la clave (o nada, con
		// los que la clave no resuelve).
		if rejection.Code != cloudcontract.CodeReplacementPendingApproval || *checkOnly {
			return explainAutoRejection(rejection.Code, *checkOnly)
		}
	default:
		return fmt.Errorf("la consulta respondió un resultado desconocido: «%s». Usa una clave de conexión", check.Result)
	}
	if *checkOnly {
		session.printf("Solo se consultó: no se vinculó. Para vincular: pos-simulator vincular-auto --carpeta %s --url %s",
			session.folder.path, state.URL)
		return nil
	}

	// 2. El aviso, que en AD-EL POS acepta una persona.
	session.printf("%s", privacyNotice)
	session.printf("(El simulador da el aviso por aceptado).")

	// 3. La vinculación, con su propio desafío y la sucursal que se mostró.
	var response *cloudcontract.AutoLinkResponse
	err = session.call(ctx, func() error {
		var linkErr error
		response, linkErr = client.AutoLink(ctx, license, appVersion, expectedBranchID)
		return linkErr
	})
	if err != nil {
		return explainAutoLink(err)
	}
	return session.linked(response.LinkResponse())
}

// printBranchID muestra el identificador de la sucursal que trae la consulta (contrato 1.1.1):
// es el que el simulador manda como expected_branch_id al vincular. Una nube anterior a la
// 1.1.1 no lo trae, y entonces el simulador vincula sin él, como en la 1.1.0.
func (session *Session) printBranchID(target *cloudcontract.AutoLinkTarget) {
	if target.BranchID == "" {
		session.printf("La consulta no trae el identificador de la sucursal: la nube es anterior a la versión 1.1.1 del contrato.")
		return
	}
	session.printf("Identificador de la sucursal (branch_id): %s.", target.BranchID)
}

// printReplacement muestra en qué va la última solicitud de reemplazo de esta computadora,
// con el campo «replacement» de la consulta.
func (session *Session) printReplacement(replacement *cloudcontract.AutoLinkReplacement) {
	if replacement == nil {
		session.printf("Esta computadora no tiene una solicitud de reemplazo en curso.")
		return
	}
	decided := ""
	if replacement.DecidedAt != nil {
		decided = *replacement.DecidedAt
	}
	switch replacement.Status {
	case cloudcontract.ReplacementStatusPending:
		session.printf("Ya pidió el cambio el %s: espera la aprobación del propietario.", replacement.RequestedAt)
	case cloudcontract.ReplacementStatusRejected:
		session.printf("El propietario rechazó el %s la solicitud del %s. Se puede pedir otra vez.", decided, replacement.RequestedAt)
	case cloudcontract.ReplacementStatusExpired:
		session.printf("La aprobación del %s venció sin usarse (solicitud del %s). Se puede pedir otra vez.", decided, replacement.RequestedAt)
	default:
		session.printf("La última solicitud de reemplazo está «%s» (del %s).", replacement.Status, replacement.RequestedAt)
	}
}

// explainAutoLink agrega a un error de la conexión automática lo que hay que hacer.
func explainAutoLink(err error) error {
	rejected := apiErrorOf(err)
	if rejected == nil {
		return err
	}
	switch rejected.Code {
	case cloudcontract.CodeNotFound:
		return fmt.Errorf("%w\nEsta nube no tiene conexión automática (es anterior a la versión 1.1.0 del contrato): usa «vincular --clave»", err)
	case cloudcontract.CodeLicenseInvalid:
		return fmt.Errorf("%w\nLa nube no aceptó la licencia (motivo: %s). Una licencia de «licencia-dev» solo sirve en una nube local", err, reasonOf(rejected))
	case cloudcontract.CodeRateLimited:
		return fmt.Errorf("%w\nLa nube pide esperar %d segundos antes de otro intento", err, rejected.RetryAfter)
	}
	if hint := autoRejectionHint(rejected.Code, false); hint != "" {
		return fmt.Errorf("%w\n%s", err, hint)
	}
	return err
}

// explainAutoRejection es el error de una consulta que respondió «rejected»: dice qué hacer.
func explainAutoRejection(code string, checkOnly bool) error {
	hint := autoRejectionHint(code, checkOnly)
	if hint == "" {
		hint = "Usa una clave de conexión: pos-simulator vincular --clave CLD-…"
	}
	return fmt.Errorf("no se vinculó en automático (%s).\n%s", code, hint)
}

// autoRejectionHint dice qué hacer con cada rechazo propio de la conexión automática. Casi
// siempre, AD-EL POS ofrece la clave de conexión; con installation_linked_elsewhere,
// license_invalid y account_suspended, no, porque la clave lleva al mismo error (contrato,
// sección 5 bis.5).
func autoRejectionHint(code string, checkOnly bool) string {
	switch code {
	case cloudcontract.CodeBranchNotReady:
		return "Ninguna sucursal tiene registrado el license_id de esta licencia: créala con «adelcloud admin sucursal-crear» (o en el panel), o usa «vincular --clave»"
	case cloudcontract.CodeAccountSuspended:
		return "La sucursal de esta licencia, o su cuenta, está suspendida: reactívala en el panel. Una clave de conexión tampoco sirve mientras esté suspendida"
	case cloudcontract.CodeAutoLinkDisabled:
		return "La sucursal tiene apagada la conexión automática: enciéndela con «adelcloud admin sucursal-auto --estado encendida» (o en el panel), o usa «vincular --clave»"
	case cloudcontract.CodeReplacementPendingApproval:
		if checkOnly {
			return "La sucursal ya está conectada desde otra computadora. Ejecuta «vincular-auto» sin --solo-consultar para pedir la aprobación del propietario, o usa «vincular --clave»"
		}
		return "La nube guardó la solicitud de reemplazo: el propietario la aprueba o la rechaza en el panel. Aprobada, vuelve a ejecutar «vincular-auto»; o usa «vincular --clave»"
	case cloudcontract.CodeCloudInactive:
		return "La licencia no trae la función «cloud» activa: la conexión automática la exige. Con una clave de conexión sí se puede vincular sin ella"
	case cloudcontract.CodeInstallationLinkedElsewhere:
		return "Esta computadora ya está vinculada con otra sucursal: «pos-simulator estado» la recupera, y «desvincular» la desconecta"
	case cloudcontract.CodeLicenseInvalid:
		return "La nube no aceptó la licencia: busca una actualización de la licencia (con «licencia-dev», en una nube local). Una clave de conexión lleva al mismo error"
	case cloudcontract.CodeBranchMismatch:
		return "La sucursal de esta licencia cambió desde la consulta: no se vinculó. Vuelve a ejecutar «vincular-auto» para ver el destino nuevo y aceptar otra vez"
	}
	return ""
}

// checkEnvironment consulta el entorno de la nube antes de vincular (contrato, sección 3.2).
// Si no es el entorno para el que firma esta instalación, no presenta la clave: la nube solo
// podría responder «signature_invalid», y el intento contaría como fallido.
func (session *Session) checkEnvironment(ctx context.Context, client *cloudcontract.Client) error {
	var health *cloudcontract.HealthResponse
	err := session.call(ctx, func() error {
		var healthErr error
		health, healthErr = client.Health(ctx)
		return healthErr
	})
	if err != nil {
		return fmt.Errorf("no se pudo consultar el entorno de la nube en %s: %w", session.state.URL, err)
	}
	if !client.EnvironmentMatches(health) {
		return fmt.Errorf("esta dirección es de otro entorno: la nube es «%s» y esta instalación firma para «%s».\nNo se presentó la clave de vinculación: sigue sin usar", health.Environment, client.Environment)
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
	if err := session.epochOnPurpose(); err != nil {
		return err
	}
	session.resetSending()
	session.printf("  La nube y esta instalación no coinciden en lo enviado: se empieza una época nueva a propósito y la carga inicial empieza de cero.")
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
	if state.EpochSeed != "" {
		session.printf("  Partes de la época: semilla %s, OID de la base %d, clúster %d", state.EpochSeed, state.DatabaseOID, state.SystemIdentifier)
	}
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
	if err := session.epochOfNewBase(); err != nil {
		return err
	}
	state.Seed = binary.BigEndian.Uint64(seed[:])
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

// runHistory sube la carga inicial de la época vigente, o la continúa donde se quedó. Al
// terminar manda el corte de control posterior a la carga inicial.
func (session *Session) runHistory(ctx context.Context, batchSize int, compress bool) error {
	state := session.state
	if state.History.Complete {
		session.printf("La carga inicial de esta época ya está completa en la nube.")
		// Si el comando anterior se interrumpió antes de armar el corte, se manda ahora.
		return session.postLoadCheckpoint(ctx, compress)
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
	return session.postLoadCheckpoint(ctx, compress)
}

// --- Cortes de control ------------------------------------------------------------------

// queueCheckpoint calcula un corte de control con la base tal como está en este momento y lo
// deja al final del diario. El diario es la tabla de salida: el corte viaja por «live»
// después de todos los cambios que ya estaban ahí, es decir, al final del último lote de
// esta instantánea, como pide el contrato (sección 12.3). Devuelve su identificador y
// cuántas tablas lleva.
func (session *Session) queueCheckpoint() (id string, tables int) {
	list := operationCheckpoint(session.base)
	if legacy := session.state.Legacy; legacy != nil {
		list = append(list, legacyCheckpoint(legacy, false)...)
	}
	id, data := checkpointRecord(session.rng(), session.now(), list)
	session.base.Put("ledger_checkpoint", id, data)
	return id, len(list)
}

// expectMatch revisa el resultado que la nube respondió para un corte de control en los
// lotes confirmados en este comando. Si cuadra, escribe «matched». Un corte que no cuadra no
// llega aquí: su envío ya falló con la explicación (ver confirm).
func (session *Session) expectMatch(id string, matched string) error {
	result := ""
	for _, response := range session.sent {
		for _, compared := range response.Checkpoints {
			if compared.ID == id {
				result = compared.Result
			}
		}
	}
	switch result {
	case "match":
		session.printf("%s", matched)
		return nil
	case "":
		return errors.New("la nube no respondió el resultado del corte de control")
	}
	return fmt.Errorf("la nube no comparó el corte de control (resultado «%s»)", result)
}

// postLoadCheckpoint manda el corte de control posterior a la carga inicial, si la época
// todavía no lo tiene. Cumple las dos condiciones del contrato (sección 12.3):
//
//  1. se calcula con la base tal como está DESPUÉS de leer la última parte de la carga
//     inicial: aquí la carga ya terminó de leerse y de enviarse;
//  2. se envía por «live» solo después de recibir el 200 del lote «history» con
//     complete: true. Antes de ese cierre la nube no compara, y cada corte se compara una
//     sola vez.
//
// Mientras la carga inicial no termina, el simulador no calcula ningún otro corte.
func (session *Session) postLoadCheckpoint(ctx context.Context, compress bool) error {
	state := session.state
	if !state.History.Complete || state.History.Checkpoint != "" {
		return nil
	}
	id, tables := session.queueCheckpoint()
	state.History.Checkpoint = id
	if err := session.save(); err != nil {
		return err
	}
	session.printf("Corte de control posterior a la carga inicial %s, con %d tablas.", id, tables)
	if err := session.sendLive(ctx, compress); err != nil {
		return err
	}
	return session.expectMatch(id, "El corte de control posterior a la carga inicial cuadra: la nube tiene lo mismo que esta base.")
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

// checkpoint es «corte-control»: el corte de control diario. Manda a la nube cuántos
// renglones y qué importes tiene la base, para que compare con lo que ha recibido. Falla si
// no cuadra.
//
// AD-EL POS lo manda solo, una vez al día: en el primer ciclo de envío después de la hora de
// inicio del día del restaurante más un retraso fijo por instalación (dailyCheckpointClock),
// y al arrancar si el último corte tiene más de 24 horas. En el simulador lo decide quien lo
// usa. El otro corte, el posterior a la carga inicial, lo mandan solos los comandos que
// suben la carga inicial (postLoadCheckpoint).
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
	id, tables := session.queueCheckpoint()
	if err := session.save(); err != nil {
		return err
	}
	session.printf("Corte de control %s, con %d tablas.", id, tables)
	clock, cutoff, delay := dailyCheckpointClock(session.base, session.identity.ServerID)
	session.printf("  AD-EL POS manda este corte una vez al día. Esta instalación, a las %s: la hora de inicio del día (%s) más %d minutos, su retraso fijo.",
		clock, cutoff, int(delay/time.Minute))
	if err := session.sendLive(ctx, false); err != nil {
		return err
	}
	return session.expectMatch(id, "El corte de control cuadra: la nube tiene lo mismo que esta base.")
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
	// La semilla de la época vive en la base: la que queda es la del respaldo.
	seed := state.EpochSeed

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
		seed = originState.EpochSeed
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

	// Restaurar crea la base de nuevo: recibe otro OID, y con él cambia la época.
	if err := session.epochAfterRestore(seed); err != nil {
		return err
	}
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
	session.printf("Base restaurada. Época nueva: %s", state.Epoch)
	session.printf("  La base se creó de nuevo: su OID ahora es %d. La semilla es la del respaldo.", state.DatabaseOID)
	if !state.Linked {
		session.printf("La instalación no está vinculada: después de «vincular», sube la carga inicial con «historial».")
		return nil
	}
	return session.runHistory(ctx, *batchSize, *compress)
}

// purposeEpoch es «epoca-nueva»: el punto de venta empieza una época nueva a propósito.
// Cambia la semilla de la época, olvida lo enviado y sube la carga inicial otra vez. Tiene el
// mismo efecto que una restauración, pero la base es la misma: la nube no pierde nada.
//
// Es la salida segura cuando el punto de venta ya no sabe qué recibió la nube (contrato,
// sección 11.2): con «sequence_gap» si ya no tiene los lotes que faltan, con
// «sequence_conflict» después de restaurar la carpeta de datos, y después de importar o de
// reemplazar el historial del sistema anterior con la sucursal ya vinculada.
func purposeEpoch(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("epoca-nueva")
	batchSize := flags.set.Int("por-lote", defaultBatchSize, "registros por lote")
	compress := flags.set.Bool("gzip", false, "enviar comprimido")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *batchSize < 1 || *batchSize > defaultBatchSize {
		return usageError(fmt.Sprintf("--por-lote va de 1 a %d registros.", defaultBatchSize))
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	if session.base.position == 0 {
		return errors.New("esta carpeta no tiene base: genera una con «historial»")
	}
	if err := session.startEpochOnPurpose(); err != nil {
		return err
	}
	if !session.state.Linked {
		session.printf("La instalación no está vinculada: después de «vincular», sube la carga inicial con «historial».")
		return nil
	}
	return session.runHistory(ctx, *batchSize, *compress)
}

// startEpochOnPurpose cambia la semilla de la época, olvida todo lo enviado y lo deja
// guardado. La carga inicial de la época nueva la sube quien la llama.
func (session *Session) startEpochOnPurpose() error {
	state := session.state
	previous := state.Epoch
	if err := session.epochOnPurpose(); err != nil {
		return err
	}
	session.resetSending()
	if err := session.save(); err != nil {
		return err
	}
	session.printf("Época nueva a propósito: %s", state.Epoch)
	session.printf("  Cambió la semilla de la época. La base es la misma (OID %d). La época anterior era %s.", state.DatabaseOID, previous)
	return nil
}

// hasOwnOperation dice si la base ya tiene operación propia de AD-EL POS: cuentas o turnos de
// caja.
func (session *Session) hasOwnOperation() bool {
	return session.base.Count("restaurant_accounts") > 0 || session.base.Count("cash_shifts") > 0
}

// legacyImport es «legacy-importar»: el restaurante importa el historial del sistema
// anterior con AD-EL POS ya instalado. Si la base ya tenía un lote, es un reemplazo: en la
// misma transacción AD-EL POS crea el lote nuevo, deja el anterior con status «replaced»
// (con replaced_at y replaced_by) y borra sus filas legacy_*.
//
// Con la sucursal ya vinculada, el punto de venta empieza después una época nueva a
// propósito (contrato, sección 11.5): así el lote nuevo viaja por «history» y queda completo
// al cerrarse esa carga inicial.
//
// Como AD-EL POS, solo deja importar en una instalación sin operación propia.
func legacyImport(ctx context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("legacy-importar")
	sales := flags.set.Int("legacy-ventas", defaultLegacySales, "ventas del sistema anterior")
	batchSize := flags.set.Int("por-lote", defaultBatchSize, "registros por lote")
	compress := flags.set.Bool("gzip", false, "enviar comprimido")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *sales < 1 {
		return usageError("--legacy-ventas empieza en 1.")
	}
	if *batchSize < 1 || *batchSize > defaultBatchSize {
		return usageError(fmt.Sprintf("--por-lote va de 1 a %d registros.", defaultBatchSize))
	}
	session, err := openSession(environment, *flags.folder)
	if err != nil {
		return err
	}
	state := session.state
	if session.base.position == 0 {
		return errors.New("esta carpeta no tiene base: genera una con «historial --cuentas 0»")
	}
	if session.hasOwnOperation() {
		return errors.New("esta base ya tiene operación propia (cuentas o turnos de caja): AD-EL POS solo permite importar el historial " +
			"en una instalación limpia. Para probarlo, genera la base con «historial --cuentas 0»")
	}

	// El lote nuevo. Sus filas no se guardan: se calculan con su semilla (ver legacy.go).
	now := session.now()
	previous := state.Legacy
	imported := newLegacy(session.base, session.rng(), *sales, now)
	if previous != nil {
		// El lote anterior queda reemplazado. Sus filas se borran de la base: en el
		// simulador, dejan de calcularse.
		row := session.base.Get("legacy_import_batches", previous.BatchID)
		if row == nil {
			return fmt.Errorf("la base no tiene el renglón del lote anterior del historial (%s)", previous.BatchID)
		}
		replaced := make(map[string]any, len(row.Data))
		for column, value := range row.Data {
			replaced[column] = value
		}
		replaced["status"], replaced["replaced_at"], replaced["replaced_by"] = "replaced", instant(now), imported.BatchID
		session.base.Put("legacy_import_batches", previous.BatchID, replaced)
	}
	state.Legacy = imported
	if err := session.save(); err != nil {
		return err
	}
	session.printf("Historial del sistema anterior importado: lote %s, con %d ventas (%d registros).", imported.BatchID, imported.Sales, imported.Records)
	if previous != nil {
		session.printf("  Reemplaza al lote %s, que queda con status «replaced». Sus %d filas se borraron de la base.", previous.BatchID, previous.Records)
	} else {
		session.printf("  Es la primera importación de esta base.")
	}
	if !state.Linked {
		session.printf("La instalación no está vinculada: el lote viajará con la carga inicial («historial») después de «vincular».")
		return nil
	}
	session.printf("La sucursal ya está vinculada: después de importar, el punto de venta empieza una época nueva.")
	if err := session.startEpochOnPurpose(); err != nil {
		return err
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
