package cloudcontract

// Pruebas que comparan el contrato en español (../CONTRATO_NUBE_ADEL_POS.md) con este código
// de referencia, en todo lo que un programa puede comprobar: la versión, las secciones que
// los comentarios citan, la tabla de errores, las tablas de tipos de registro, los motivos de
// cuarentena y los ejemplos completos.
//
// El contrato manda. Estas pruebas no lo sustituyen: solo evitan que el documento y el código
// se desfasen sin que nadie lo note.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// contractPath es el contrato en español, visto desde este paquete.
const contractPath = "../CONTRATO_NUBE_ADEL_POS.md"

// verifiedBatchMarker precede, en el contrato, a un lote de ejemplo que debe ser válido.
const verifiedBatchMarker = "<!-- ejemplo-verificado: lote -->"

// loadContract lee el contrato en español.
func loadContract(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("no se pudo leer el contrato: %v", err)
	}
	return string(raw)
}

// TestContractDeclaresItsVersion comprueba que el contrato dice la misma versión que el código.
func TestContractDeclaresItsVersion(t *testing.T) {
	contract := loadContract(t)
	for _, wanted := range []string{"`" + ContractVersion + "`", "`v" + ContractVersion + "`"} {
		if !strings.Contains(contract, wanted) {
			t.Errorf("el contrato no menciona %s", wanted)
		}
	}
	if !strings.Contains(contract, `"schema_version": "`+SchemaVersion+`"`) {
		t.Errorf("el contrato no trae un lote de ejemplo con schema_version %q", SchemaVersion)
	}
}

// TestContractSectionsCitedByTheCode comprueba que existen, con su número, las secciones del
// contrato que citan los comentarios de este paquete.
func TestContractSectionsCitedByTheCode(t *testing.T) {
	contract := loadContract(t)
	headings := []string{
		"## 2. Formatos",
		"### 2.3 Texto decimal exacto",
		"## 4. Desafío",
		"## 5. Vincular",
		"### 5.1 La clave de conexión",
		"## 5 bis. Conexión automática",
		"## 6. Peticiones firmadas",
		"## 7. Errores",
		"## 8. Lotes",
		"## 9. Tipos de registro: tablas de AD-EL POS",
		"## 10. Registros que arma el punto de venta",
		"## 11. Épocas: restaurar un respaldo",
		"## 12. Totales de control",
		"## 13. Estado",
		"## 14. La hora",
		"## 15. Licencias y el objeto `cloud`",
		"## 16. Límites",
	}
	for _, heading := range headings {
		if !strings.Contains(contract, "\n"+heading+"\n") {
			t.Errorf("al contrato le falta la sección «%s»", heading)
		}
	}
}

// TestContractErrorTable comprueba que la tabla de errores del contrato trae un renglón por
// cada código, con el mismo estado HTTP, el mismo «retryable», la misma acción y el mismo texto
// que el catálogo de este paquete.
func TestContractErrorTable(t *testing.T) {
	contract := loadContract(t)
	for _, entry := range ErrorCodes() {
		row := "| " + strconv.Itoa(entry.Status) + " | `" + entry.Code + "` | `" + strconv.FormatBool(entry.Retryable) +
			"` | " + entry.Action + " | " + entry.Message + " |"
		if !strings.Contains(contract, "\n"+row+"\n") {
			t.Errorf("la tabla de errores del contrato no trae este renglón:\n%s", row)
		}
	}
}

// contractIDRule escribe la regla del identificador de un tipo como aparece en las tablas del
// contrato.
func contractIDRule(rule IDRule) string {
	switch rule.Kind {
	case IDFixed:
		return "Siempre `\"" + rule.Value + "\"`"
	case IDUUID:
		return "Un UUID propio del registro"
	}
	parts := make([]string, len(rule.Columns))
	for position, name := range rule.Columns {
		parts[position] = "<" + name + ">"
	}
	return "`" + strings.Join(parts, ":") + "`"
}

// contractColumns escribe la lista de columnas de un tipo como aparece en las tablas del
// contrato: «Todas (n)», «Todas, salvo … (n)» o «Solo …».
func contractColumns(recordType *RecordType) string {
	count := "(" + strconv.Itoa(len(recordType.Columns)) + ")"
	switch recordType.ColumnsRule {
	case ColumnsAll:
		return "Todas " + count
	case ColumnsAllExcept:
		excluded := make([]string, len(recordType.Excluded))
		for position, name := range recordType.Excluded {
			excluded[position] = "`" + name + "`"
		}
		return "Todas, salvo " + strings.Join(excluded, ", ") + " " + count
	}
	names := make([]string, len(recordType.Columns))
	for position, column := range recordType.Columns {
		names[position] = "`" + column.Name + "`"
	}
	return "Solo " + strings.Join(names, ", ")
}

// TestContractRecordTypeTables comprueba que las tablas de tipos del contrato traen un renglón
// por cada tipo de registro, con su regla de identificador, sus columnas, si cambia o solo se
// agrega y sus migraciones, igual que el registro de tipos de este paquete.
func TestContractRecordTypeTables(t *testing.T) {
	contract := loadContract(t)
	types := RecordTypes()
	if len(types) == 0 {
		t.Fatal("el registro de tipos está vacío")
	}
	for _, recordType := range types {
		kind := "Solo se agrega"
		if recordType.Mutable {
			kind = "Cambia"
		}
		migrations := "—"
		if len(recordType.Migrations) > 0 {
			migrations = strings.Join(recordType.Migrations, ", ")
		}
		row := "| `" + recordType.Name + "` | " + contractIDRule(recordType.ID) + " | " + contractColumns(recordType) +
			" | " + kind + " | " + migrations + " |"
		if !strings.Contains(contract, "\n"+row+"\n") {
			t.Errorf("las tablas de tipos del contrato no traen este renglón:\n%s", row)
		}
	}
	if wanted := "esquema **" + strconv.Itoa(POSSchemaVersion) + "**"; !strings.Contains(contract, wanted) {
		t.Errorf("el contrato no dice de qué esquema de AD-EL POS salen las columnas (%s)", wanted)
	}
}

// TestContractNamesEveryCode comprueba que el contrato menciona cada valor fijo que este
// paquete define: los motivos de cuarentena, los motivos de desvinculación, los encabezados de
// firma, los prefijos de los mensajes, los resultados de la consulta de conexión automática y
// los estados de su campo «replacement», los propósitos de un desafío, los flujos y los nombres
// de columna prohibidos.
func TestContractNamesEveryCode(t *testing.T) {
	contract := loadContract(t)
	groups := map[string][]string{
		"motivo de cuarentena": {
			ProblemDataMissing, ProblemForbiddenColumn, ProblemMissingColumn, ProblemInvalidValue,
			ProblemIDMismatch, ProblemAppendOnlyVersion, ProblemAppendOnlyDeleted, ProblemUnsafeJSON,
		},
		"motivo de desvinculación": {UnlinkByOwner, UnlinkByAdmin, UnlinkByInstallation, UnlinkReplaced},
		"motivo de cloud":          {CloudReasonLicenseMissing},
		"encabezado":               {HeaderServerID, HeaderPublicKey, HeaderChallengeID, HeaderPOSTime, HeaderSignature},
		"prefijo de mensaje":       {LinkMessagePrefix, RequestMessagePrefix, AutoLinkCheckMessagePrefix, AutoLinkMessagePrefix},
		"resultado de la consulta": {AutoLinkReady, AutoLinkAlreadyLinked, AutoLinkRejected},
		"estado de una solicitud":  {ReplacementStatusPending, ReplacementStatusRejected, ReplacementStatusExpired},
		"propósito de un desafío":  {PurposeLink, PurposeRequest},
		"flujo":                    {StreamLive, StreamHistory},
		"entorno":                  {EnvironmentTest, EnvironmentProduction},
		"columna prohibida":        append(append([]string(nil), forbiddenExact...), forbiddenFragments...),
	}
	for group, values := range groups {
		for _, value := range values {
			if !strings.Contains(contract, "`"+value+"`") {
				t.Errorf("el contrato no menciona el %s `%s`", group, value)
			}
		}
	}
}

// TestContractReplacementCheckTexts comprueba que el contrato trae, tal cual y en un solo
// renglón, los dos textos de «replacement_pending_approval» en la consulta de conexión
// automática (sección 5 bis.6), y que ReplacementCheckText escoge el que corresponde.
func TestContractReplacementCheckTexts(t *testing.T) {
	contract := loadContract(t)
	for _, text := range []string{ReplacementCheckMessage, ReplacementCheckPendingMessage} {
		if !strings.Contains(contract, " "+text+" |") {
			t.Errorf("el contrato no trae este texto de la consulta:\n%s", text)
		}
	}
	cases := map[string]string{
		"":                        ReplacementCheckMessage,
		ReplacementStatusPending:  ReplacementCheckPendingMessage,
		ReplacementStatusRejected: ReplacementCheckMessage,
		ReplacementStatusExpired:  ReplacementCheckMessage,
	}
	for status, want := range cases {
		if got := ReplacementCheckText(status); got != want {
			t.Errorf("ReplacementCheckText(%q) = %q, se esperaba %q", status, got, want)
		}
	}
	entry, _ := LookupErrorCode(CodeReplacementPendingApproval)
	if entry.Message == ReplacementCheckMessage || entry.Message == ReplacementCheckPendingMessage {
		t.Error("la vinculación debe conservar su propio texto, distinto de los de la consulta")
	}
}

// nextJSONBlock devuelve el contenido del primer bloque ```json que hay después de la
// posición start del contrato. El segundo valor es falso si no hay ninguno.
func nextJSONBlock(contract string, start int) (string, bool) {
	const opening = "```json\n"
	begin := strings.Index(contract[start:], opening)
	if begin < 0 {
		return "", false
	}
	begin += start + len(opening)
	end := strings.Index(contract[begin:], "\n```")
	if end < 0 {
		return "", false
	}
	return contract[begin : begin+end], true
}

// TestContractVerifiedBatchExample comprueba que el lote de ejemplo del contrato (el que lleva
// la marca «ejemplo-verificado: lote») tiene un sobre válido y que cada uno de sus registros
// es de un tipo conocido y cumple su esquema.
func TestContractVerifiedBatchExample(t *testing.T) {
	contract := loadContract(t)
	position := strings.Index(contract, verifiedBatchMarker)
	if position < 0 {
		t.Fatalf("el contrato no trae la marca %s", verifiedBatchMarker)
	}
	block, found := nextJSONBlock(contract, position)
	if !found {
		t.Fatal("no hay un bloque json después de la marca del lote de ejemplo")
	}
	batch, problem := ParseBatch([]byte(block))
	if problem != nil {
		t.Fatalf("el lote de ejemplo del contrato no es válido: %v", problem)
	}
	if len(batch.Records) == 0 {
		t.Fatal("el lote de ejemplo del contrato no trae registros")
	}
	for position := range batch.Records {
		record := &batch.Records[position]
		checked := CheckRecord(record)
		if checked.Type == nil {
			t.Errorf("el registro %d del lote de ejemplo es de un tipo desconocido: %s", position, record.Type)
			continue
		}
		if checked.Problem != nil {
			t.Errorf("el registro %d del lote de ejemplo (%s) iría a cuarentena: %s",
				position, record.Type, checked.Problem.Message)
		}
	}
}

// TestContractSignedMessageExamples comprueba que los tres mensajes firmados que el contrato
// muestra completos son, letra por letra, los de los vectores, con su misma firma, y que esa
// firma es válida.
func TestContractSignedMessageExamples(t *testing.T) {
	contract := loadContract(t)
	vectors := loadVectors(t)
	if len(vectors.LinkProofs) == 0 || len(vectors.RequestSignatures) == 0 {
		t.Fatal("los vectores no traen pruebas de vinculación o peticiones firmadas")
	}

	link := vectors.LinkProofs[0]
	if !link.Valid {
		t.Fatalf("el primer caso de link_proofs (%s) debería ser válido", link.Name)
	}
	if !strings.Contains(contract, "```\n"+link.Message+"\n```") {
		t.Errorf("el contrato no trae completo el mensaje de vinculación del caso «%s»", link.Name)
	}
	if !strings.Contains(contract, "`"+link.Proof+"`") {
		t.Errorf("el contrato no trae la firma del caso «%s»", link.Name)
	}
	if !strings.Contains(contract, "`"+link.Name+"`") {
		t.Errorf("el contrato no nombra el caso «%s»", link.Name)
	}
	if !VerifySignature(link.InstallationPublicKey, link.Proof, []byte(link.Message)) {
		t.Errorf("la firma del caso «%s» no es válida", link.Name)
	}

	request := vectors.RequestSignatures[0]
	if !request.Valid {
		t.Fatalf("el primer caso de request_signatures (%s) debería ser válido", request.Name)
	}
	if !strings.Contains(contract, "```\n"+request.Message+"\n```") {
		t.Errorf("el contrato no trae completo el mensaje de la petición del caso «%s»", request.Name)
	}
	if !strings.Contains(contract, "`"+request.Signature+"`") {
		t.Errorf("el contrato no trae la firma del caso «%s»", request.Name)
	}
	if !strings.Contains(contract, "`"+request.Name+"`") {
		t.Errorf("el contrato no nombra el caso «%s»", request.Name)
	}
	if !VerifySignature(request.InstallationPublicKey, request.Signature, []byte(request.Message)) {
		t.Errorf("la firma del caso «%s» no es válida", request.Name)
	}
	// La consulta de conexión automática (sección 5 bis.4): el primer caso de auto_link_proofs.
	if len(vectors.AutoLinkProofs) == 0 {
		t.Fatal("los vectores no traen pruebas de conexión automática")
	}
	auto := vectors.AutoLinkProofs[0]
	if !auto.Valid {
		t.Fatalf("el primer caso de auto_link_proofs (%s) debería ser válido", auto.Name)
	}
	if !strings.Contains(contract, "```\n"+auto.Message+"\n```") {
		t.Errorf("el contrato no trae completo el mensaje de la consulta del caso «%s»", auto.Name)
	}
	if !strings.Contains(contract, "`"+auto.Proof+"`") {
		t.Errorf("el contrato no trae la firma del caso «%s»", auto.Name)
	}
	if !strings.Contains(contract, "`"+auto.Name+"`") {
		t.Errorf("el contrato no nombra el caso «%s»", auto.Name)
	}
	if !VerifySignature(auto.InstallationPublicKey, auto.Proof, []byte(auto.Message)) {
		t.Errorf("la firma del caso «%s» no es válida", auto.Name)
	}

	// El SHA-256 de cero bytes, que el contrato cita para las peticiones sin cuerpo.
	if empty := SHA256Hex(nil); !strings.Contains(contract, "`"+empty+"`") {
		t.Errorf("el contrato no cita el SHA-256 de cero bytes (%s)", empty)
	}
}

// TestContractLimits comprueba que el contrato dice los mismos límites que el código.
func TestContractLimits(t *testing.T) {
	contract := loadContract(t)
	wanted := []string{
		"De 1 a " + strconv.Itoa(MaxRecordsPerBatch),
		// El umbral de la hora, escrito con un espacio entre los miles: «86 400 s».
		fmt.Sprintf("%d %03d s", DefaultClockWarningSeconds/1000, DefaultClockWarningSeconds%1000),
	}
	for _, text := range wanted {
		if !strings.Contains(contract, text) {
			t.Errorf("el contrato no menciona «%s»", text)
		}
	}
}
