package main

// Secciones 1 a 4 de vectors.json: la clave de conexión, las pruebas de vinculación (con
// clave y automáticas), las firmas de peticiones y los casos de firma que deben fallar.

import (
	"encoding/binary"
	"hash/crc32"

	cloudcontract "adelpos.example/cloud-contract"
)

// Valores fijos de los vectores.
const (
	vectorEnvironment = cloudcontract.EnvironmentTest
	vectorHost        = "cloud.sicrat.com"
	vectorPOSTime     = "2026-12-01T18:00:00.000000Z"
	vectorLinkCode    = "CLD-7K9M-2XQ4-HT6B"
)

// linkCodeCases arma la sección «link_code_normalization».
func linkCodeCases() []any {
	type sample struct {
		name  string
		input string
		note  string
	}
	samples := []sample{
		{"canonical", "CLD-7K9M-2XQ4-HT6B", "La forma en que la nube muestra la clave."},
		{"lowercase", "cld-7k9m-2xq4-ht6b", "Las minúsculas pasan a mayúsculas."},
		{"with_spaces", "  CLD 7K9M 2XQ4 HT6B  ", "Los espacios se quitan."},
		{"without_hyphens", "CLD7K9M2XQ4HT6B", "Los guiones son opcionales."},
		{"mixed_separators", "cld 7k9m-2xq4\tht6b\n", "Se quitan espacios, tabuladores, saltos de línea y guiones."},
		{"letter_o", "CLD-7K9M-2XQO-HT6B", "La letra O se lee como el número 0."},
		{"letters_i_and_l", "CLD-IK9M-2XQ4-HTLB", "Las letras I y L se leen como el número 1."},
		{"lowercase_o_i_l", "cld-ok9m-ixq4-htlb", "También en minúsculas."},
		{"prefix_is_not_transformed", "CLD-LLLL-OOOO-IIII", "La L del prefijo CLD no se cambia; las de la clave sí."},
		{"letter_u", "CLD-7K9M-2XQU-HT6B", "La letra U no existe en el alfabeto de Crockford."},
		{"wrong_prefix", "CLX-7K9M-2XQ4-HT6B", "El prefijo debe ser CLD."},
		{"prefix_written_with_one", "C1D-7K9M-2XQ4-HT6B", "El prefijo debe venir escrito como CLD."},
		{"too_short", "CLD-7K9M-2XQ4-HT6", "Faltan caracteres."},
		{"too_long", "CLD-7K9M-2XQ4-HT6BB", "Sobran caracteres."},
		{"other_symbol", "CLD-7K9M_2XQ4-HT6B", "Solo se quitan espacios y guiones."},
		{"non_ascii", "CLD-7K9M-2XQ4-HT6Ñ", "Solo letras sin acento y números."},
		{"empty", "", "Vacía."},
	}
	var cases []any
	for _, current := range samples {
		normalized, valid := cloudcontract.NormalizeLinkCode(current.input)
		entry := object{
			{"name", current.name},
			{"description", current.note},
			{"input", current.input},
			{"valid", valid},
		}
		if valid {
			entry = append(entry,
				pair{"normalized", normalized},
				pair{"display", cloudcontract.FormatLinkCode(normalized)},
				pair{"sha256", cloudcontract.LinkCodeHash(normalized)},
			)
		} else {
			entry = append(entry, pair{"normalized", nil}, pair{"display", nil}, pair{"sha256", nil})
		}
		cases = append(cases, entry)
	}
	return cases
}

// linkFields son los datos de una prueba de vinculación.
type linkFields struct {
	environment string
	host        string
	challenge   string // etiqueta del desafío: de ella salen challenge_id y nonce
	pair        *installation
	linkCode    string // la clave como la escribió la persona
	license     *license
	posTime     string
}

// proof arma los datos del mensaje con la clave ya normalizada.
func (fields linkFields) proof() cloudcontract.LinkProof {
	normalized, _ := cloudcontract.NormalizeLinkCode(fields.linkCode)
	return cloudcontract.LinkProof{
		Environment:           fields.environment,
		Host:                  fields.host,
		ChallengeID:           fixedUUID("challenge " + fields.challenge),
		Nonce:                 fixedNonce(fields.challenge),
		ServerID:              fields.pair.ServerID,
		InstallationPublicKey: fields.pair.PublicKey,
		LinkCode:              normalized,
		LicenseJWS:            fields.license.JWS,
		POSTime:               fields.posTime,
	}
}

// message arma el mensaje que se firma.
func (fields linkFields) message() []byte {
	return cloudcontract.LinkMessage(fields.proof())
}

// describe lista los datos tal como los ve la nube.
func (fields linkFields) describe() object {
	proof := fields.proof()
	return object{
		{"environment", proof.Environment},
		{"host", proof.Host},
		{"challenge_id", proof.ChallengeID},
		{"nonce", proof.Nonce},
		{"installation", fields.pair.Name},
		{"server_id", proof.ServerID},
		{"installation_public_key", proof.InstallationPublicKey},
		{"link_code", fields.linkCode},
		{"link_code_normalized", proof.LinkCode},
		{"link_code_sha256", cloudcontract.LinkCodeHash(proof.LinkCode)},
		{"license", fields.license.Name},
		{"license_jws_sha256", fields.license.SHA256},
		{"pos_time", proof.POSTime},
	}
}

// linkProofCases arma la sección «link_proofs».
func linkProofCases(fixtures *licenseFixtures) []any {
	first := fixtures.Installations["installation-fixture-a"]
	second := fixtures.Installations["installation-fixture-b"]
	base := linkFields{
		environment: vectorEnvironment, host: vectorHost, challenge: "link-1", pair: first,
		linkCode: vectorLinkCode, license: fixtures.license("cloud-by-plan"), posTime: vectorPOSTime,
	}

	// build arma un caso: signed es lo que la instalación firmó y presented lo que la nube
	// recibe. Si son iguales, la prueba es válida.
	build := func(name string, description string, signed linkFields, signer *installation, presented linkFields) object {
		proof := signer.sign(signed.message())
		message := presented.message()
		valid := cloudcontract.VerifySignature(presented.pair.PublicKey, proof, message)
		entry := object{{"name", name}, {"description", description}}
		entry = append(entry, presented.describe()...)
		return append(entry,
			pair{"message", string(message)},
			pair{"message_sha256", cloudcontract.SHA256Hex(message)},
			pair{"proof", proof},
			pair{"valid", valid},
		)
	}

	typedLowercase := base
	typedLowercase.challenge = "link-2"
	typedLowercase.linkCode = "cld 7k9m 2xqo ht6b"

	transfer := base
	transfer.challenge = "link-3"
	transfer.pair = second
	transfer.license = fixtures.license("self-service-transfer-new")

	otherCode := base
	otherCode.linkCode = "CLD-0000-0000-0001"

	otherLicense := base
	otherLicense.license = fixtures.license("without-features")

	return []any{
		build("installation_a", "Prueba válida de installation-fixture-a con la licencia cloud-by-plan.",
			base, first, base),
		build("code_typed_by_hand", "La clave se escribió en minúsculas, con espacios y con una O: se firma su forma normalizada.",
			typedLowercase, first, typedLowercase),
		build("installation_b", "Prueba válida de installation-fixture-b con la licencia que recibió por transferencia.",
			transfer, second, transfer),
		build("signed_by_another_key", "La firmó installation-fixture-b, pero el par que se presenta es el de installation-fixture-a.",
			base, second, base),
		build("signed_for_another_code", "Se firmó con otra clave de conexión: la prueba no sirve para esta.",
			otherCode, first, base),
		build("signed_for_another_license", "Se firmó con otra licencia: no se puede cambiar la licencia de una prueba ya firmada.",
			otherLicense, first, base),
	}
}

// Las dos rutas de la conexión automática, como se nombran en los vectores.
const (
	autoRouteCheck = "check"
	autoRouteLink  = "link"
)

// autoLinkFields son los datos de una prueba de la conexión automática (versión 1.1.0).
type autoLinkFields struct {
	route       string // autoRouteCheck o autoRouteLink
	environment string
	host        string
	challenge   string // etiqueta del desafío
	pair        *installation
	license     *license
	posTime     string
}

// proof arma los datos del mensaje.
func (fields autoLinkFields) proof() cloudcontract.AutoLinkProof {
	return cloudcontract.AutoLinkProof{
		Environment:           fields.environment,
		Host:                  fields.host,
		ChallengeID:           fixedUUID("challenge " + fields.challenge),
		Nonce:                 fixedNonce(fields.challenge),
		ServerID:              fields.pair.ServerID,
		InstallationPublicKey: fields.pair.PublicKey,
		LicenseJWS:            fields.license.JWS,
		POSTime:               fields.posTime,
	}
}

// message arma el mensaje que se firma en la ruta de los datos.
func (fields autoLinkFields) message() []byte {
	if fields.route == autoRouteCheck {
		return cloudcontract.AutoLinkCheckMessage(fields.proof())
	}
	return cloudcontract.AutoLinkMessage(fields.proof())
}

// describe lista los datos tal como los ve la nube.
func (fields autoLinkFields) describe() object {
	proof := fields.proof()
	return object{
		{"route", fields.route},
		{"environment", proof.Environment},
		{"host", proof.Host},
		{"challenge_id", proof.ChallengeID},
		{"nonce", proof.Nonce},
		{"installation", fields.pair.Name},
		{"server_id", proof.ServerID},
		{"installation_public_key", proof.InstallationPublicKey},
		{"license", fields.license.Name},
		{"license_jws_sha256", fields.license.SHA256},
		{"pos_time", proof.POSTime},
	}
}

// autoLinkProofCases arma la sección «auto_link_proofs» (versión 1.1.0): las pruebas de
// posesión de POST /links/auto/check (route «check») y de POST /links/auto (route «link»).
func autoLinkProofCases(fixtures *licenseFixtures) []any {
	first := fixtures.Installations["installation-fixture-a"]
	second := fixtures.Installations["installation-fixture-b"]
	check := autoLinkFields{
		route: autoRouteCheck, environment: vectorEnvironment, host: vectorHost, challenge: "autolink-check-1",
		pair: first, license: fixtures.license("cloud-by-plan"), posTime: vectorPOSTime,
	}
	link := check
	link.route = autoRouteLink
	link.challenge = "autolink-1"

	transfer := link
	transfer.challenge = "autolink-2"
	transfer.pair = second
	transfer.license = fixtures.license("self-service-transfer-new")

	// La consulta y la vinculación firmadas con el mismo desafío: solo cambia el prefijo.
	checkSameChallenge := check
	checkSameChallenge.challenge = link.challenge
	linkSameChallenge := link
	linkSameChallenge.challenge = check.challenge

	otherLicense := link
	otherLicense.license = fixtures.license("without-features")

	// build arma un caso: lo firmado (signedMessage) contra lo que la nube recibe (presented).
	build := func(name string, description string, signedMessage []byte, signer *installation, presented autoLinkFields) object {
		proof := signer.sign(signedMessage)
		message := presented.message()
		valid := cloudcontract.VerifySignature(presented.pair.PublicKey, proof, message)
		entry := object{{"name", name}, {"description", description}}
		entry = append(entry, presented.describe()...)
		return append(entry,
			pair{"message", string(message)},
			pair{"message_sha256", cloudcontract.SHA256Hex(message)},
			pair{"proof", proof},
			pair{"valid", valid},
		)
	}

	// La prueba de una vinculación con clave hecha con el mismo desafío, la misma licencia y
	// la misma hora: tampoco sirve para la conexión automática.
	manual := linkFields{
		environment: vectorEnvironment, host: vectorHost, challenge: link.challenge, pair: first,
		linkCode: vectorLinkCode, license: link.license, posTime: vectorPOSTime,
	}

	return []any{
		build("check_installation_a", "Consulta válida de installation-fixture-a con la licencia cloud-by-plan.",
			check.message(), first, check),
		build("link_installation_a", "Vinculación automática válida de installation-fixture-a con la licencia cloud-by-plan.",
			link.message(), first, link),
		build("link_installation_b", "Vinculación automática válida de installation-fixture-b con la licencia que recibió por transferencia.",
			transfer.message(), second, transfer),
		build("check_signature_used_to_link", "Se firmó la consulta (AUTOLINK-CHECK) y se presenta para vincular: no sirve.",
			checkSameChallenge.message(), first, link),
		build("link_signature_used_to_check", "Se firmó la vinculación (AUTOLINK) y se presenta para consultar: no sirve.",
			linkSameChallenge.message(), first, check),
		build("manual_link_signature_used", "Se firmó una vinculación con clave (LINK) con el mismo desafío: no sirve para la conexión automática.",
			manual.message(), first, link),
		build("signed_by_another_key", "La firmó installation-fixture-b, pero el par que se presenta es el de installation-fixture-a.",
			link.message(), second, link),
		build("signed_for_another_license", "Se firmó con otra licencia: no se puede cambiar la licencia de una prueba ya firmada.",
			otherLicense.message(), first, link),
	}
}

// requestFields son los datos de una petición firmada.
type requestFields struct {
	environment string
	host        string
	method      string
	path        string
	encoding    string
	challenge   string // etiqueta del desafío
	pair        *installation
	posTime     string
	body        []byte
}

// signed arma los datos del mensaje.
func (fields requestFields) signed() cloudcontract.SignedRequest {
	return cloudcontract.SignedRequest{
		Environment:           fields.environment,
		Host:                  fields.host,
		Method:                fields.method,
		Path:                  fields.path,
		ContentEncoding:       fields.encoding,
		ChallengeID:           fixedUUID("challenge " + fields.challenge),
		Nonce:                 fixedNonce(fields.challenge),
		ServerID:              fields.pair.ServerID,
		InstallationPublicKey: fields.pair.PublicKey,
		POSTime:               fields.posTime,
		Body:                  fields.body,
	}
}

// message arma el mensaje que se firma.
func (fields requestFields) message() []byte {
	return cloudcontract.RequestMessage(fields.signed())
}

// describe lista la petición tal como la recibe la nube.
func (fields requestFields) describe() object {
	request := fields.signed()
	var encoding any
	if fields.encoding != "" {
		encoding = fields.encoding
	}
	return object{
		{"environment", request.Environment},
		{"host", request.Host},
		{"method", request.Method},
		{"path", request.Path},
		{"content_encoding", encoding},
		{"challenge_id", request.ChallengeID},
		{"nonce", request.Nonce},
		{"installation", fields.pair.Name},
		{"server_id", request.ServerID},
		{"installation_public_key", request.InstallationPublicKey},
		{"pos_time", request.POSTime},
		{"body_base64url", cloudcontract.EncodeBase64URL(fields.body)},
		{"body_sha256", cloudcontract.SHA256Hex(fields.body)},
	}
}

// sampleBatchBody es el cuerpo exacto del lote pequeño que usan los casos de firma.
func sampleBatchBody() []byte {
	return compactJSON(batchBody("firma", epochOne, "live", 1, nil,
		roleRecord(1, 1, "Mesero")))
}

// requestSignatureCases arma la sección «request_signatures».
func requestSignatureCases(fixtures *licenseFixtures) []any {
	first := fixtures.Installations["installation-fixture-a"]
	base := requestFields{
		environment: vectorEnvironment, host: vectorHost, pair: first, posTime: vectorPOSTime,
	}
	batch := sampleBatchBody()
	packed := storedGzip(batch)
	licenseBody := compactJSON(object{{"license_jws", fixtures.license("cloud-closing-deactivated").JWS}})

	build := func(name string, description string, fields requestFields, extras ...pair) object {
		message := fields.message()
		signature := fields.pair.sign(message)
		entry := object{{"name", name}, {"description", description}}
		entry = append(entry, fields.describe()...)
		entry = append(entry, extras...)
		return append(entry,
			pair{"message", string(message)},
			pair{"signature", signature},
			pair{"valid", cloudcontract.VerifySignature(fields.pair.PublicKey, signature, message)},
		)
	}

	status := base
	status.method, status.path, status.challenge = "GET", "/api/v1/status", "request-1"

	plain := base
	plain.method, plain.path, plain.challenge, plain.body = "POST", "/api/v1/batches", "request-2", batch

	compressed := base
	compressed.method, compressed.path, compressed.challenge = "POST", "/api/v1/batches", "request-3"
	compressed.encoding, compressed.body = "gzip", packed

	deliver := base
	deliver.method, deliver.path, deliver.challenge, deliver.body = "PUT", "/api/v1/license", "request-4", licenseBody

	unlink := base
	unlink.method, unlink.path, unlink.challenge, unlink.body = "POST", "/api/v1/unlink", "request-5", []byte("{}")

	return []any{
		build("status_without_body", "GET sin cuerpo: el último renglón es el SHA-256 de cero bytes.", status),
		build("batch_uncompressed", "POST de un lote sin comprimir.", plain,
			pair{"body_text", string(batch)}),
		build("batch_gzip", "POST del mismo lote con gzip: se firma el cuerpo comprimido, tal como viaja. La nube calcula el contenido del lote (decompressed_sha256) después de descomprimir.",
			compressed,
			pair{"decompressed_text", string(batch)},
			pair{"decompressed_sha256", cloudcontract.SHA256Hex(batch)}),
		build("license_delivery", "PUT de una licencia nueva.", deliver,
			pair{"body_text", string(licenseBody)}),
		build("unlink", "POST para desvincularse, con el cuerpo «{}».", unlink,
			pair{"body_text", "{}"}),
	}
}

// signatureNegativeCases arma la sección «signature_negative»: firmas auténticas que se
// presentan en un contexto distinto al que se firmó. Todas deben fallar.
func signatureNegativeCases(fixtures *licenseFixtures) []any {
	first := fixtures.Installations["installation-fixture-a"]
	second := fixtures.Installations["installation-fixture-b"]
	batch := sampleBatchBody()
	base := requestFields{
		environment: vectorEnvironment, host: vectorHost, method: "POST", path: "/api/v1/batches",
		challenge: "negative-1", pair: first, posTime: vectorPOSTime, body: batch,
	}

	// request arma un caso donde lo firmado y lo presentado son peticiones de la nube.
	request := func(name string, description string, signed requestFields, signer *installation, presented requestFields) object {
		signature := signer.sign(signed.message())
		message := presented.message()
		if cloudcontract.VerifySignature(presented.pair.PublicKey, signature, message) {
			panic("el caso negativo " + name + " verificó")
		}
		return object{
			{"name", name},
			{"description", description},
			{"kind", "request"},
			{"signed_message", string(signed.message())},
			{"signer_public_key", signer.PublicKey},
			{"presented", presented.describe()},
			{"message", string(message)},
			{"public_key", presented.pair.PublicKey},
			{"signature", signature},
			{"valid", false},
		}
	}

	alteredBody := base
	alteredBody.body = append(append([]byte(nil), batch...), ' ')

	alteredPath := base
	alteredPath.path = "/api/v1/batches?debug=1"

	otherMethod := base
	otherMethod.method = "PUT"

	otherEncoding := base
	otherEncoding.encoding = "gzip"

	otherEnvironment := base
	otherEnvironment.environment = cloudcontract.EnvironmentProduction

	otherHost := base
	otherHost.host = "localhost:8710"

	otherChallenge := base
	otherChallenge.challenge = "negative-2"

	otherTime := base
	otherTime.posTime = "2026-12-01T18:00:01.000000Z"

	otherServerID := base
	impostor := *first
	impostor.ServerID = second.ServerID
	otherServerID.pair = &impostor

	cases := []any{
		request("body_altered", "Se firmó un cuerpo y llegó otro (un espacio de más).", base, first, alteredBody),
		request("path_altered", "Se firmó /api/v1/batches y llegó con una consulta agregada.", base, first, alteredPath),
		request("other_method", "Se firmó POST y llegó PUT.", base, first, otherMethod),
		request("content_encoding_changed", "Se firmó sin Content-Encoding y llegó con gzip.", base, first, otherEncoding),
		request("other_environment", "Se firmó para el entorno production y se presenta en test.", otherEnvironment, first, base),
		request("other_host", "Se firmó para una nube local (localhost:8710) y se presenta en cloud.sicrat.com.", otherHost, first, base),
		request("signed_by_another_installation", "La firmó installation-fixture-b y se presenta con el par de installation-fixture-a.", base, second, base),
		request("other_server_id", "Se firmó con el server_id de la instalación y se presenta con otro server_id y la misma llave.", base, first, otherServerID),
		request("other_challenge", "La firma es de un desafío distinto.", otherChallenge, first, base),
		request("pos_time_altered", "Se firmó una hora y llegó otra en X-AdelPOS-POS-Time.", base, first, otherTime),
	}

	// Una prueba de posesión del contrato de licencias, presentada como firma de la nube con
	// el mismo desafío. Falla porque el mensaje empieza con otro prefijo.
	proof := fixtures.Proofs[0]
	if !cloudcontract.VerifySignature(first.PublicKey, proof.Proof, []byte(proof.Message)) {
		panic("la prueba de licencias de los archivos de prueba no verificó")
	}
	asCloud := cloudcontract.SignedRequest{
		Environment: vectorEnvironment, Host: vectorHost, Method: "GET", Path: "/api/v1/status",
		ChallengeID: proof.ChallengeID, Nonce: proof.Nonce,
		ServerID: first.ServerID, InstallationPublicKey: first.PublicKey, POSTime: vectorPOSTime,
	}
	cases = append(cases, object{
		{"name", "license_proof_as_cloud_signature"},
		{"description", "Una prueba de posesión del contrato de licencias (ADELPOS-LIC-V1), presentada como firma de una petición de la nube con el mismo desafío."},
		{"kind", "request"},
		{"signed_message", proof.Message},
		{"signer_public_key", first.PublicKey},
		{"presented", object{
			{"environment", asCloud.Environment}, {"host", asCloud.Host}, {"method", asCloud.Method},
			{"path", asCloud.Path}, {"content_encoding", nil},
			{"challenge_id", asCloud.ChallengeID}, {"nonce", asCloud.Nonce},
			{"installation", first.Name}, {"server_id", asCloud.ServerID},
			{"installation_public_key", asCloud.InstallationPublicKey}, {"pos_time", asCloud.POSTime},
			{"body_base64url", ""}, {"body_sha256", cloudcontract.SHA256Hex(nil)},
		}},
		{"message", string(cloudcontract.RequestMessage(asCloud))},
		{"public_key", first.PublicKey},
		{"signature", proof.Proof},
		{"valid", false},
	})

	// Una firma de la nube presentada como prueba de posesión ante el servidor de licencias,
	// con el mismo desafío. El mensaje que arma el servidor de licencias es otro.
	status := requestFields{
		environment: vectorEnvironment, host: vectorHost, method: "GET", path: "/api/v1/status",
		challenge: "negative-3", pair: first, posTime: vectorPOSTime,
	}
	cloudSignature := first.sign(status.message())
	licenseMessage := "ADELPOS-LIC-V1\nactivate\n" + status.signed().ChallengeID + "\n" + status.signed().Nonce +
		"\nadel_pos\n" + first.ServerID + "\n-"
	cases = append(cases, object{
		{"name", "cloud_signature_as_license_proof"},
		{"description", "Una firma de una petición de la nube, presentada como prueba de posesión ante el servidor de licencias con el mismo desafío."},
		{"kind", "license_proof"},
		{"signed_message", string(status.message())},
		{"signer_public_key", first.PublicKey},
		{"message", licenseMessage},
		{"public_key", first.PublicKey},
		{"signature", cloudSignature},
		{"valid", false},
	})

	// Una prueba de vinculación presentada como firma de petición, y al revés.
	link := linkFields{
		environment: vectorEnvironment, host: vectorHost, challenge: "negative-3", pair: first,
		linkCode: vectorLinkCode, license: fixtures.license("cloud-by-plan"), posTime: vectorPOSTime,
	}
	cases = append(cases,
		object{
			{"name", "link_proof_as_request_signature"},
			{"description", "Una prueba de vinculación (ADELPOS-CLOUD-V1-LINK), presentada como firma de una petición con el mismo desafío."},
			{"kind", "request"},
			{"signed_message", string(link.message())},
			{"signer_public_key", first.PublicKey},
			{"presented", status.describe()},
			{"message", string(status.message())},
			{"public_key", first.PublicKey},
			{"signature", first.sign(link.message())},
			{"valid", false},
		},
		object{
			{"name", "request_signature_as_link_proof"},
			{"description", "Una firma de petición (ADELPOS-CLOUD-V1-REQ), presentada como prueba de vinculación con el mismo desafío."},
			{"kind", "link"},
			{"signed_message", string(status.message())},
			{"signer_public_key", first.PublicKey},
			{"presented_link", link.describe()},
			{"message", string(link.message())},
			{"public_key", first.PublicKey},
			{"signature", cloudSignature},
			{"valid", false},
		},
	)
	return cases
}

// storedGzip arma un archivo gzip válido con los datos en bloques sin comprimir. Se escribe
// a mano para que los bytes no dependan de la versión del compresor: así vectors.json sale
// idéntico siempre. Cualquier lector de gzip lo descomprime igual que uno comprimido.
func storedGzip(data []byte) []byte {
	// Encabezado: firma, método deflate, sin banderas, sin fecha, sin extras, sistema desconocido.
	result := []byte{0x1f, 0x8b, 0x08, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xff}
	remaining := data
	for {
		chunk := remaining
		if len(chunk) > 0xffff {
			chunk = chunk[:0xffff]
		}
		remaining = remaining[len(chunk):]
		// Bloque «stored»: un byte con la marca de último bloque, la longitud y su complemento.
		final := byte(0)
		if len(remaining) == 0 {
			final = 1
		}
		result = append(result, final)
		result = binary.LittleEndian.AppendUint16(result, uint16(len(chunk)))
		result = binary.LittleEndian.AppendUint16(result, ^uint16(len(chunk)))
		result = append(result, chunk...)
		if len(remaining) == 0 {
			break
		}
	}
	// Cola: CRC-32 de los datos y su tamaño.
	result = binary.LittleEndian.AppendUint32(result, crc32.ChecksumIEEE(data))
	result = binary.LittleEndian.AppendUint32(result, uint32(len(data)))
	return result
}
