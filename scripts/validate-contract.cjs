// Comprueba que los esquemas de contracts/v1/schemas/ dicen lo mismo que el resto del contrato.
//
// Lo ejecuta scripts/validate-contract.sh, que le da los paquetes ajv y yaml con npx.
//
// Qué revisa:
//
//   1. Cada archivo de schemas/ es un JSON Schema 2020-12 válido.
//   2. Los sobres de fixtures/vectors.json (batch_envelopes) dan con batch.schema.json el mismo
//      resultado que dicen los vectores.
//   3. Los registros de los vectores (record_cases): su envoltura cumple record.schema.json, y
//      su «data» da con el esquema de su tipo el resultado de «schema_valid».
//   4. Las claves de conexión (link_code_normalization) y las peticiones firmadas
//      (request_signatures, link_proofs) cumplen los formatos de requests.schema.json.
//   5. Los ejemplos de error de openapi.yaml traen el estado HTTP, el texto y el «retryable»
//      de la tabla de errores del contrato (sección 7.2), y la lista de códigos de
//      error.schema.json es la de esa tabla.
//   6. Solo si la variable ADELCLOUD_RESPONSES_OUT nombra un archivo: las respuestas reales
//      del servicio, que las pruebas de integración guardan ahí, cumplen los esquemas, y cada
//      error que el servicio devuelve en una ruta está documentado en esa ruta de openapi.yaml.
//
// Que los ejemplos de openapi.yaml cumplan sus esquemas lo revisa Redocly CLI, en el mismo
// guion de shell.

"use strict";

const fs = require("fs");
const path = require("path");

const contractDir = path.join(__dirname, "..", "contracts", "v1");
const schemasDir = path.join(contractDir, "schemas");
const schemaBase = "https://adelpos.example/cloud-contract/v1/schemas/";

// Casos de los vectores que JSON Schema no puede expresar: el contrato los rechaza y el esquema
// los acepta. Cada uno lleva su explicación.
const envelopeExceptions = {
	sequence_with_decimals: "JSON Schema acepta 1.0 como entero; el contrato pide enteros sin punto decimal",
};

// Códigos de error que no dependen de la ruta: openapi.yaml los explica en su descripción y no
// los repite como ejemplo en cada operación.
const codesWithoutExample = ["not_found", "method_not_allowed"];

// requirePackage carga un paquete de npm. Con «npx -p paquete -c "node guion"», npx deja los
// paquetes en una carpeta propia y agrega su «node_modules/.bin» al PATH: de ahí se toma la
// carpeta para cargarlos. Si el paquete está instalado de la forma normal, también lo encuentra.
function requirePackage(name) {
	const folders = (process.env.PATH || "")
		.split(path.delimiter)
		.filter((folder) => folder.endsWith(path.join("node_modules", ".bin")));
	try {
		return require(require.resolve(name, { paths: [...folders, __dirname] }));
	} catch (error) {
		console.error(`No se encontró el paquete «${name}». Ejecuta scripts/validate-contract.sh, que lo trae con npx.`);
		process.exit(2);
	}
}

const Ajv2020 = requirePackage("ajv/dist/2020");
const yaml = requirePackage("yaml");

// readJSON lee un archivo JSON.
function readJSON(file) {
	return JSON.parse(fs.readFileSync(file, "utf8"));
}

// problems junta todo lo que no cuadra. Al final, si hay alguno, el guion falla.
const problems = [];

// report anota un problema.
function report(section, message) {
	problems.push(`[${section}] ${message}`);
}

// describeErrors resume los errores de una validación de ajv en un renglón.
function describeErrors(errors) {
	return (errors || [])
		.slice(0, 3)
		.map((error) => `${error.instancePath || "(raíz)"} ${error.message}`)
		.join("; ");
}

// --- 1. Los esquemas son válidos ------------------------------------------------------------

// loadSchemas registra en ajv todos los esquemas de schemas/ y de schemas/records/. Devuelve
// cuántos son. ajv comprueba cada uno contra el metaesquema 2020-12 al registrarlo.
function loadSchemas(ajv) {
	const files = [];
	for (const name of fs.readdirSync(schemasDir).sort()) {
		if (name.endsWith(".schema.json")) {
			files.push({ file: path.join(schemasDir, name), id: schemaBase + name });
		}
	}
	const recordsDir = path.join(schemasDir, "records");
	for (const name of fs.readdirSync(recordsDir).sort()) {
		if (name.endsWith(".schema.json")) {
			files.push({ file: path.join(recordsDir, name), id: schemaBase + "records/" + name });
		}
	}
	for (const entry of files) {
		const relative = path.relative(contractDir, entry.file);
		let schema;
		try {
			schema = readJSON(entry.file);
		} catch (error) {
			report("esquemas", `${relative}: no es JSON válido: ${error.message}`);
			continue;
		}
		if (schema.$schema !== "https://json-schema.org/draft/2020-12/schema") {
			report("esquemas", `${relative}: $schema debe ser el de JSON Schema 2020-12`);
		}
		if (schema.$id !== entry.id) {
			report("esquemas", `${relative}: $id debe ser ${entry.id}`);
			continue;
		}
		try {
			ajv.addSchema(schema);
		} catch (error) {
			report("esquemas", `${relative}: ${error.message}`);
		}
	}
	// Compilar cada esquema resuelve sus referencias: una referencia rota falla aquí.
	for (const entry of files) {
		try {
			if (!ajv.getSchema(entry.id)) {
				report("esquemas", `${path.relative(contractDir, entry.file)}: no se pudo compilar`);
			}
		} catch (error) {
			report("esquemas", `${path.relative(contractDir, entry.file)}: ${error.message}`);
		}
	}
	return files.length;
}

// validatorFor devuelve el validador de un esquema por su dirección: un archivo
// («batch.schema.json») o una definición («requests.schema.json#/$defs/linkCode»).
function validatorFor(ajv, reference) {
	const validate = ajv.getSchema(schemaBase + reference);
	if (!validate) {
		throw new Error(`no existe el esquema ${reference}`);
	}
	return validate;
}

// --- 2. Los sobres --------------------------------------------------------------------------

// envelopeBody devuelve el cuerpo de un caso de sobre, ya como valor JSON. Los casos de 5000 y
// 5001 registros traen una plantilla en lugar de miles de renglones. Devuelve undefined si el
// cuerpo del caso no es JSON.
function envelopeBody(testCase) {
	if (testCase.body === null || testCase.body === undefined) {
		try {
			return JSON.parse(testCase.body_text);
		} catch (error) {
			return undefined;
		}
	}
	const body = { ...testCase.body };
	const generated = testCase.records_generated;
	if (generated) {
		body.records = [];
		for (let index = 1; index <= generated.count; index++) {
			body.records.push({ ...generated.template, id: `row-${index}` });
		}
	}
	return body;
}

// checkEnvelopes compara batch.schema.json con los sobres de los vectores.
function checkEnvelopes(ajv, vectors) {
	const validate = validatorFor(ajv, "batch.schema.json");
	let checked = 0;
	const usedExceptions = new Set();
	for (const testCase of vectors.batch_envelopes) {
		const body = envelopeBody(testCase);
		if (body === undefined) {
			// El cuerpo no es JSON: no hay nada que validar con un esquema.
			continue;
		}
		checked++;
		const accepted = validate(body);
		let expected = testCase.valid;
		if (Object.prototype.hasOwnProperty.call(envelopeExceptions, testCase.name)) {
			usedExceptions.add(testCase.name);
			expected = true;
		}
		if (accepted !== expected) {
			report("sobres", `${testCase.name}: el esquema ${accepted ? "lo acepta" : "lo rechaza"} y se esperaba lo contrario. ${describeErrors(validate.errors)}`);
		}
	}
	for (const name of Object.keys(envelopeExceptions)) {
		if (!usedExceptions.has(name)) {
			report("sobres", `la excepción «${name}» ya no existe en los vectores: quítala de este guion`);
		}
	}
	return checked;
}

// --- 3. Los registros -----------------------------------------------------------------------

// checkRecords compara los esquemas con los registros de los vectores: la envoltura de todos,
// y el contenido de los que dicen «schema_valid».
function checkRecords(ajv, vectors) {
	const validateWrapper = validatorFor(ajv, "record.schema.json");
	let wrappers = 0;
	let contents = 0;
	for (const testCase of vectors.record_cases) {
		const record = testCase.record;
		wrappers++;
		if (!validateWrapper(record)) {
			report("registros", `${testCase.name}: la envoltura no cumple record.schema.json. ${describeErrors(validateWrapper.errors)}`);
		}
		if (testCase.schema_valid === null) {
			// El esquema del tipo no puede expresar esta regla, o el tipo no tiene esquema.
			continue;
		}
		contents++;
		let validate;
		try {
			validate = validatorFor(ajv, `records/${record.type}.schema.json`);
		} catch (error) {
			report("registros", `${testCase.name}: ${error.message}`);
			continue;
		}
		const accepted = validate(record.data);
		if (accepted !== testCase.schema_valid) {
			report("registros", `${testCase.name}: el esquema de ${record.type} ${accepted ? "acepta" : "rechaza"} «data» y los vectores dicen schema_valid = ${testCase.schema_valid}. ${describeErrors(validate.errors)}`);
		}
	}
	return { wrappers, contents };
}

// --- 4. Las peticiones ----------------------------------------------------------------------

// checkRequests compara los formatos de requests.schema.json con los vectores.
function checkRequests(ajv, vectors) {
	let checked = 0;

	// expect valida un valor con una definición y compara con lo esperado.
	const expect = (label, reference, value, expected) => {
		checked++;
		const validate = validatorFor(ajv, reference);
		const accepted = validate(value);
		if (accepted !== expected) {
			report("peticiones", `${label}: ${reference} ${accepted ? "lo acepta" : "lo rechaza"} y se esperaba lo contrario. ${describeErrors(validate.errors)}`);
		}
	};

	for (const testCase of vectors.link_code_normalization) {
		expect(`clave «${testCase.name}»`, "requests.schema.json#/$defs/linkCode", testCase.input, testCase.valid);
	}

	for (const testCase of vectors.request_signatures) {
		const label = `petición firmada «${testCase.name}»`;
		expect(label, "requests.schema.json#/$defs/serverId", testCase.server_id, true);
		expect(label, "requests.schema.json#/$defs/publicKey", testCase.installation_public_key, true);
		expect(label, "requests.schema.json#/$defs/uuid", testCase.challenge_id, true);
		expect(label, "requests.schema.json#/$defs/instant", testCase.pos_time, true);
		expect(label, "requests.schema.json#/$defs/signature", testCase.signature, true);
		expect(label, "responses.schema.json#/$defs/Challenge", {
			challenge_id: testCase.challenge_id,
			nonce: testCase.nonce,
			expires_at: testCase.pos_time,
			server_time: testCase.pos_time,
		}, true);
		// El cuerpo, sin comprimir, según la ruta.
		const bodyText = testCase.body_text || testCase.decompressed_text;
		const bodySchemas = {
			"/api/v1/batches": "batch.schema.json",
			"/api/v1/license": "requests.schema.json#/$defs/LicenseRequest",
			"/api/v1/unlink": "requests.schema.json#/$defs/UnlinkRequest",
		};
		if (bodyText && bodySchemas[testCase.path]) {
			expect(`${label} (cuerpo)`, bodySchemas[testCase.path], JSON.parse(bodyText), true);
		}
	}

	const licenses = {};
	for (const license of vectors.licenses) {
		licenses[license.name] = license.jws;
	}
	for (const testCase of vectors.link_proofs) {
		if (!testCase.valid || !licenses[testCase.license]) {
			continue;
		}
		expect(`vinculación «${testCase.name}»`, "requests.schema.json#/$defs/LinkRequest", {
			link_code: testCase.link_code,
			server_id: testCase.server_id,
			installation_public_key: testCase.installation_public_key,
			license_jws: licenses[testCase.license],
			app_version: "0.19.0",
			pos_time: testCase.pos_time,
			challenge_id: testCase.challenge_id,
			proof: testCase.proof,
		}, true);
	}
	// La conexión automática (contrato, sección 5 bis.3): el mismo cuerpo, sin la clave. Cada
	// ruta con su esquema (desde la 1.1.1). La vinculación admite además «expected_branch_id»,
	// que no entra en el mensaje firmado: con un UUID o con null cumple; con otra cosa, no.
	for (const testCase of vectors.auto_link_proofs) {
		if (!testCase.valid || !licenses[testCase.license]) {
			continue;
		}
		const body = {
			server_id: testCase.server_id,
			installation_public_key: testCase.installation_public_key,
			license_jws: licenses[testCase.license],
			app_version: "0.19.0",
			pos_time: testCase.pos_time,
			challenge_id: testCase.challenge_id,
			proof: testCase.proof,
		};
		if (testCase.route === "check") {
			expect(`consulta automática «${testCase.name}»`, "requests.schema.json#/$defs/AutoLinkCheckRequest", body, true);
			continue;
		}
		const schema = "requests.schema.json#/$defs/AutoLinkRequest";
		expect(`conexión automática «${testCase.name}»`, schema, body, true);
		expect(`conexión automática «${testCase.name}» con expected_branch_id`, schema,
			{ ...body, expected_branch_id: "b7e3c1a2-5d4f-4e6a-9b8c-0d1e2f3a4b5c" }, true);
		expect(`conexión automática «${testCase.name}» con expected_branch_id en null`, schema,
			{ ...body, expected_branch_id: null }, true);
		expect(`conexión automática «${testCase.name}» con expected_branch_id en mayúsculas`, schema,
			{ ...body, expected_branch_id: "B7E3C1A2-5D4F-4E6A-9B8C-0D1E2F3A4B5C" }, false);
	}
	return checked;
}

// --- 5. Los errores de openapi.yaml ---------------------------------------------------------

// contractErrorTable lee la tabla de errores de la sección 7.2 del contrato. Sus renglones
// tienen una forma fija, que comprueban las pruebas de reference/ contra errors.go.
function contractErrorTable() {
	const text = fs.readFileSync(path.join(contractDir, "CONTRATO_NUBE_ADEL_POS.md"), "utf8");
	const table = new Map();
	const row = /^\| (\d{3}) \| `([a-z_]+)` \| `(true|false)` \| .* \| (.*) \|$/gm;
	let match;
	while ((match = row.exec(text)) !== null) {
		table.set(match[2], { status: Number(match[1]), retryable: match[3] === "true", message: match[4] });
	}
	return table;
}

// loadOpenAPI lee openapi.yaml.
function loadOpenAPI() {
	return yaml.parse(fs.readFileSync(path.join(contractDir, "openapi.yaml"), "utf8"));
}

// errorExamples devuelve los ejemplos de error de openapi.yaml: uno por cada ejemplo de cada
// respuesta que no es 200, con la operación («POST /api/v1/batches») y el estado en que aparece.
function errorExamples(openapi) {
	// resolve sigue una referencia interna de openapi.yaml («#/components/…»).
	const resolve = (node) => {
		while (node && node.$ref) {
			node = node.$ref
				.replace(/^#\//, "")
				.split("/")
				.reduce((current, key) => current[key.replace(/~1/g, "/").replace(/~0/g, "~")], openapi);
		}
		return node;
	};

	const found = [];
	for (const [route, operations] of Object.entries(openapi.paths)) {
		for (const [method, operation] of Object.entries(operations)) {
			for (const [status, responseNode] of Object.entries(operation.responses || {})) {
				if (status === "200") {
					continue;
				}
				const response = resolve(responseNode);
				const examples = (response.content["application/json"] || {}).examples || {};
				for (const [name, exampleNode] of Object.entries(examples)) {
					found.push({
						operation: `${method.toUpperCase()} ${route}`,
						status: status,
						name: name,
						value: resolve(exampleNode).value,
					});
				}
			}
		}
	}
	return found;
}

// checkError compara una respuesta de error con error.schema.json y con la tabla del contrato:
// su estado HTTP, su texto y su «retryable». Devuelve su código, o null si no se pudo leer.
function checkError(section, where, validateError, table, status, value) {
	if (!validateError(value)) {
		report(section, `${where}: no cumple error.schema.json. ${describeErrors(validateError.errors)}`);
		return null;
	}
	const code = value.error.code;
	const entry = table.get(code);
	if (!entry) {
		report(section, `${where}: el código «${code}» no está en la tabla del contrato`);
		return null;
	}
	if (String(entry.status) !== String(status)) {
		report(section, `${where}: «${code}» viaja con ${entry.status}, no con ${status}`);
	}
	if (value.error.message !== entry.message) {
		report(section, `${where}: el texto de «${code}» no es el de la tabla del contrato`);
	}
	if (value.error.retryable !== entry.retryable) {
		report(section, `${where}: retryable de «${code}» debe ser ${entry.retryable}`);
	}
	return code;
}

// checkErrorExamples compara los ejemplos de error de openapi.yaml con la tabla del contrato.
function checkErrorExamples(ajv) {
	const table = contractErrorTable();
	// 29 códigos desde la 1.1.1 (branch_mismatch). Si la tabla crece, este número crece con ella.
	if (table.size !== 29) {
		report("errores", `la tabla de la sección 7.2 del contrato debe traer 29 códigos y se leyeron ${table.size}`);
	}
	const openapi = loadOpenAPI();
	const validateError = validatorFor(ajv, "error.schema.json");

	let checked = 0;
	const seenCodes = new Set();
	for (const example of errorExamples(openapi)) {
		checked++;
		const where = `${example.operation} ${example.status} (${example.name})`;
		const code = checkError("errores", where, validateError, table, example.status, example.value);
		if (code !== null) {
			seenCodes.add(code);
		}
	}

	for (const code of table.keys()) {
		if (!seenCodes.has(code) && !codesWithoutExample.includes(code)) {
			report("errores", `el código «${code}» no tiene ningún ejemplo en openapi.yaml`);
		}
	}

	// La lista de códigos conocidos de error.schema.json es la de la tabla, en su orden.
	const schema = readJSON(path.join(schemasDir, "error.schema.json"));
	const listed = schema.properties.error.properties.code.examples;
	if (JSON.stringify(listed) !== JSON.stringify([...table.keys()])) {
		report("errores", "la lista de códigos de error.schema.json no es la de la tabla del contrato, en su orden");
	}
	if (openapi.info.version !== readJSON(path.join(schemasDir, "record-types.json")).contract_version) {
		report("errores", "info.version de openapi.yaml no es la versión del contrato (record-types.json)");
	}
	return checked;
}

// --- 6. Las respuestas reales del servicio --------------------------------------------------

// El esquema de la respuesta 200 de cada operación.
const responseSchemas = {
	"GET /api/health": "responses.schema.json#/$defs/Health",
	"POST /api/v1/challenges": "responses.schema.json#/$defs/Challenge",
	"POST /api/v1/links": "responses.schema.json#/$defs/LinkResponse",
	"POST /api/v1/links/auto/check": "responses.schema.json#/$defs/AutoLinkCheckResponse",
	"POST /api/v1/links/auto": "responses.schema.json#/$defs/AutoLinkResponse",
	"GET /api/v1/status": "responses.schema.json#/$defs/StatusResponse",
	"PUT /api/v1/license": "responses.schema.json#/$defs/LicenseResponse",
	"POST /api/v1/batches": "responses.schema.json#/$defs/BatchResponse",
	"POST /api/v1/unlink": "responses.schema.json#/$defs/UnlinkResponse",
};

// checkServiceResponses valida las respuestas que guardaron las pruebas de integración del
// servicio (un renglón JSON por respuesta: method, path, status y body):
//
//   - cada respuesta 200 cumple el esquema de su ruta;
//   - cada error cumple error.schema.json y la tabla del contrato;
//   - cada error que el servicio devuelve en una ruta tiene un ejemplo en esa ruta de
//     openapi.yaml, con ese mismo estado. Así openapi.yaml no se queda corto.
function checkServiceResponses(ajv, file) {
	const table = contractErrorTable();
	const validateError = validatorFor(ajv, "error.schema.json");

	// documented dice qué errores documenta openapi.yaml: «POST /api/v1/batches 409 sequence_gap».
	const documented = new Set();
	for (const example of errorExamples(loadOpenAPI())) {
		documented.add(`${example.operation} ${example.status} ${example.value.error.code}`);
	}

	const lines = fs.readFileSync(file, "utf8").split("\n").filter((line) => line !== "");
	const kinds = new Set();
	const reported = new Set();
	for (const [index, line] of lines.entries()) {
		const response = JSON.parse(line);
		const operation = `${response.method} ${response.path}`;
		const where = `respuesta ${index + 1} (${operation} ${response.status})`;
		if (response.body === undefined) {
			report("servicio", `${where}: el cuerpo no es JSON`);
			continue;
		}
		if (response.status === 200) {
			kinds.add(`${operation} 200`);
			const reference = responseSchemas[operation];
			if (!reference) {
				report("servicio", `${where}: no hay un esquema para esta operación`);
				continue;
			}
			const validate = validatorFor(ajv, reference);
			if (!validate(response.body)) {
				report("servicio", `${where}: no cumple ${reference}. ${describeErrors(validate.errors)}`);
			}
			continue;
		}
		const code = checkError("servicio", where, validateError, table, response.status, response.body);
		if (code === null) {
			continue;
		}
		const kind = `${operation} ${response.status} ${code}`;
		kinds.add(kind);
		if (!documented.has(kind) && !codesWithoutExample.includes(code) && !reported.has(kind)) {
			reported.add(kind);
			report("servicio", `el servicio responde «${kind}» y openapi.yaml no tiene un ejemplo de ese error en esa ruta`);
		}
	}
	if (lines.length === 0) {
		report("servicio", `el archivo ${file} está vacío: las pruebas de integración no guardaron respuestas`);
	}
	return { responses: lines.length, kinds: kinds.size };
}

// --- Principal ------------------------------------------------------------------------------

function main() {
	// strict: un esquema con una palabra clave desconocida o mal escrita falla. Se apagan dos
	// reglas de estilo de ajv que estos esquemas no siguen a propósito: repetir «type» en cada
	// rama de if/then, y declarar en la misma rama cada propiedad que «required» nombra.
	const ajv = new Ajv2020({ strict: true, strictTypes: false, strictRequired: false, allowUnionTypes: true });
	const vectors = readJSON(path.join(contractDir, "fixtures", "vectors.json"));

	const schemas = loadSchemas(ajv);
	console.log(`Esquemas válidos (JSON Schema 2020-12): ${schemas}`);
	if (problems.length === 0) {
		console.log(`Sobres de los vectores comparados con batch.schema.json: ${checkEnvelopes(ajv, vectors)}`);
		const records = checkRecords(ajv, vectors);
		console.log(`Registros de los vectores: ${records.wrappers} envolturas y ${records.contents} contenidos comparados con el esquema de su tipo`);
		console.log(`Formatos de peticiones comparados con los vectores: ${checkRequests(ajv, vectors)}`);
		console.log(`Ejemplos de error de openapi.yaml comparados con la tabla del contrato: ${checkErrorExamples(ajv)}`);
		const responsesFile = process.env.ADELCLOUD_RESPONSES_OUT;
		if (responsesFile) {
			const service = checkServiceResponses(ajv, responsesFile);
			console.log(`Respuestas reales del servicio comparadas con los esquemas: ${service.responses} (${service.kinds} combinaciones de ruta, estado y código)`);
		}
	}

	if (problems.length > 0) {
		console.error(`\nHay ${problems.length} problema(s):`);
		for (const problem of problems) {
			console.error("  - " + problem);
		}
		process.exit(1);
	}
	console.log("Los esquemas coinciden con los vectores y con el contrato.");
}

main();
