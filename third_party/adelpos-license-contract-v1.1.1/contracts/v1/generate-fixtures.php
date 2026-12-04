<?php

declare(strict_types=1);

/*
 * Genera los archivos de prueba compartidos del contrato de licencias V1.1 (sección 13).
 *
 *   php contracts/v1/generate-fixtures.php           escribe contracts/v1/fixtures/
 *   php contracts/v1/generate-fixtures.php --check   comprueba que lo escrito es idéntico, sin tocarlo
 *
 * No usa el código del servidor: arma cada contenido a mano, con sus valores esperados, para que
 * sirva de referencia independiente. Las pruebas comparan después el servidor contra estos archivos.
 *
 * Todas las llaves salen de semillas públicas y deterministas. Son solo para pruebas: el servidor
 * las rechaza en producción y ninguna instalación de producción debe confiar en ellas.
 */

if (!extension_loaded('sodium')) {
	throw new RuntimeException('Hace falta la extensión Sodium.');
}

const SEED_PREFIX = 'ADELPOS LICENSE PUBLIC TEST ONLY V1 ';
const JWS_TYPE = 'adelpos-lic+jws';
const UNLOCK_TYPE = 'adelpos-unlock+jws';
const PROOF_PREFIX = 'ADELPOS-LIC-V1';
const REQUEST_PREFIX = "ADELPOS-LICREQ-V1\n";

function base64Url(string $bytes): string
{
	return sodium_bin2base64($bytes, SODIUM_BASE64_VARIANT_URLSAFE_NO_PADDING);
}

function jsonText(mixed $value): string
{
	return json_encode($value, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);
}

/** Llave Ed25519 determinista a partir de un nombre público. */
function testKey(string $name): array
{
	$seed = hash('sha256', SEED_PREFIX . $name, true);
	$pair = sodium_crypto_sign_seed_keypair($seed);
	return [
		'seed_hex' => bin2hex($seed),
		'public_key' => base64Url(sodium_crypto_sign_publickey($pair)),
		'secret' => sodium_crypto_sign_secretkey($pair),
	];
}

function sign(array $key, string $message): string
{
	return base64Url(sodium_crypto_sign_detached($message, $key['secret']));
}

/**
 * JWS Compact con el encabezado exacto del contrato (sección 3): el de una licencia o, con UNLOCK_TYPE,
 * el de un desbloqueo de hora.
 */
function jws(string $kid, array $signingKey, array $content, string $type = JWS_TYPE): array
{
	$headerJson = jsonText(['alg' => 'EdDSA', 'kid' => $kid, 'typ' => $type]);
	$contentJson = jsonText($content);
	$signingInput = base64Url($headerJson) . '.' . base64Url($contentJson);
	$jws = $signingInput . '.' . sign($signingKey, $signingInput);
	return [
		'header_json' => $headerJson,
		'content_json' => $contentJson,
		'jws' => $jws,
		'sha256' => hash('sha256', $jws),
	];
}

function writeFixture(string $path, string $bytes): void
{
	if (in_array('--check', $GLOBALS['argv'] ?? [], true)) {
		if (!is_file($path) || file_get_contents($path) !== $bytes) {
			throw new RuntimeException('El archivo de prueba no coincide: ' . basename($path));
		}
		return;
	}
	if (!is_dir(dirname($path)) && !mkdir(dirname($path), 0755, true)) {
		throw new RuntimeException('No se pudo crear la carpeta de ' . basename($path));
	}
	if (file_put_contents($path, $bytes) !== strlen($bytes)) {
		throw new RuntimeException('No se pudo escribir ' . $path);
	}
}

// ---------------------------------------------------------------------------------------------
// Llaves de firma (del servidor) e instalaciones (del cliente)
// ---------------------------------------------------------------------------------------------

$signingKeys = [
	'adelpos-test-fixture-a' => ['environment' => 'test'] + testKey('adelpos-test-fixture-a'),
	'adelpos-test-fixture-b' => ['environment' => 'test'] + testKey('adelpos-test-fixture-b'),
	// Hace de llave de producción solo en los casos negativos. Sigue siendo una llave pública de prueba.
	'adelpos-prod-fixture-a' => ['environment' => 'production'] + testKey('adelpos-prod-fixture-a'),
];
$installations = [
	'a' => ['server_id' => '22222222-2222-4222-8222-222222222222'] + testKey('installation-fixture-a'),
	'b' => ['server_id' => '66666666-6666-4666-8666-666666666666'] + testKey('installation-fixture-b'),
];
$kid = 'adelpos-test-fixture-a';

// ---------------------------------------------------------------------------------------------
// Licencias válidas
// ---------------------------------------------------------------------------------------------

// El ejemplo de la sección 4 del contrato: suscripción mensual del plan elemental.
$subscription = [
	'schema_version' => '1.0',
	'product_id' => 'adel_pos',
	'environment' => 'test',
	'license_id' => '11111111-1111-4111-8111-111111111111',
	'activation_id' => '33333333-3333-4333-8333-333333333333',
	'server_id' => $installations['a']['server_id'],
	'installation_public_key' => $installations['a']['public_key'],
	'licensee_name' => 'Restaurante de Pruebas, S.A. de C.V.',
	'license_type' => 'subscription',
	'billing_period' => 'monthly',
	'license_status' => 'active',
	'status_reason' => null,
	'license_revision' => 1,
	'issued_at' => '2026-11-16T06:30:00.000000Z',
	'period_starts_at' => '2026-11-16T06:30:00.000000Z',
	'expires_at' => '2026-12-16T06:30:00.000000Z',
	'grace_days' => 5,
	'updates_until' => '2026-12-16T06:30:00.000000Z',
	'plan' => ['plan_id' => 'elemental', 'name' => 'Plan elemental', 'custom' => false],
	'limits' => ['cash_registers' => 3, 'order_takers' => 3, 'kitchen_displays' => 3],
	'features' => new stdClass(),
];
$perpetual = array_replace($subscription, [
	'license_type' => 'perpetual',
	'billing_period' => null,
	'expires_at' => null,
	'grace_days' => 0,
]);
$closing = ['license_status' => 'revoked', 'license_revision' => 2, 'issued_at' => '2026-11-20T18:00:00.000000Z'];

$contents = [
	// Perpetua con 0, 6 y 12 meses de actualizaciones, contados desde la activación.
	'perpetual-0-months' => array_replace($perpetual, [
		'license_id' => '10000000-0000-4000-8000-000000000001',
		'activation_id' => '30000000-0000-4000-8000-000000000001',
		'updates_until' => '2026-11-16T06:30:00.000000Z',
	]),
	'perpetual-6-months' => array_replace($perpetual, [
		'license_id' => '10000000-0000-4000-8000-000000000002',
		'activation_id' => '30000000-0000-4000-8000-000000000002',
		'updates_until' => '2027-05-16T06:30:00.000000Z',
	]),
	'perpetual-12-months' => array_replace($perpetual, [
		'license_id' => '10000000-0000-4000-8000-000000000003',
		'activation_id' => '30000000-0000-4000-8000-000000000003',
		'updates_until' => '2027-11-16T06:30:00.000000Z',
		'plan' => ['plan_id' => 'premium', 'name' => 'Plan premium', 'custom' => false],
		'limits' => ['cash_registers' => 5, 'order_takers' => 10, 'kitchen_displays' => 5],
	]),
	'subscription-monthly' => $subscription,
	'subscription-annual' => array_replace($subscription, [
		'license_id' => '10000000-0000-4000-8000-000000000005',
		'activation_id' => '30000000-0000-4000-8000-000000000005',
		'billing_period' => 'annual',
		'expires_at' => '2027-11-16T06:30:00.000000Z',
		'updates_until' => '2027-11-16T06:30:00.000000Z',
	]),
	// Prueba de 15 días: sin tolerancia y con el plan básico.
	'trial-15-days' => array_replace($subscription, [
		'license_id' => '10000000-0000-4000-8000-000000000006',
		'activation_id' => '30000000-0000-4000-8000-000000000006',
		'license_type' => 'trial',
		'billing_period' => null,
		'expires_at' => '2026-12-01T06:30:00.000000Z',
		'grace_days' => 0,
		'updates_until' => '2026-12-01T06:30:00.000000Z',
		'plan' => ['plan_id' => 'basico', 'name' => 'Plan básico', 'custom' => false],
		'limits' => ['cash_registers' => 1, 'order_takers' => 0, 'kitchen_displays' => 0],
	]),
	// Personalizada: los cupos ya no son los del plan. Lleva un módulo que el cliente no conoce.
	'custom' => array_replace($subscription, [
		'license_id' => '10000000-0000-4000-8000-000000000007',
		'activation_id' => '30000000-0000-4000-8000-000000000007',
		'licensee_name' => 'Café Ñandú',
		'billing_period' => 'quarterly',
		'expires_at' => '2027-02-16T06:30:00.000000Z',
		'updates_until' => '2027-02-16T06:30:00.000000Z',
		'plan' => ['plan_id' => 'basico', 'name' => 'Plan básico', 'custom' => true],
		'limits' => ['cash_registers' => 2, 'order_takers' => 1, 'kitchen_displays' => 0],
		'features' => ['modulo_futuro' => true],
	]),
	// Revisiones de cierre: la siguiente revisión de tres de las licencias anteriores.
	'closing-deactivated' => array_replace($subscription, $closing, ['status_reason' => 'deactivated']),
	'closing-transferred' => array_replace(
		$perpetual,
		[
			'license_id' => '10000000-0000-4000-8000-000000000002',
			'activation_id' => '30000000-0000-4000-8000-000000000002',
			'updates_until' => '2027-05-16T06:30:00.000000Z',
		],
		$closing,
		['status_reason' => 'transferred'],
	),
	'closing-revoked' => array_replace(
		$subscription,
		[
			'license_id' => '10000000-0000-4000-8000-000000000006',
			'activation_id' => '30000000-0000-4000-8000-000000000006',
			'license_type' => 'trial',
			'billing_period' => null,
			'expires_at' => '2026-12-01T06:30:00.000000Z',
			'grace_days' => 0,
			'updates_until' => '2026-12-01T06:30:00.000000Z',
			'plan' => ['plan_id' => 'basico', 'name' => 'Plan básico', 'custom' => false],
			'limits' => ['cash_registers' => 1, 'order_takers' => 0, 'kitchen_displays' => 0],
		],
		$closing,
		['status_reason' => 'revoked'],
	),
];
// Ciclo comercial (etapa 3). Cada caso es la revisión nueva de una licencia, con la misma activación.
// Las fechas están calculadas a mano: Monterrey va en UTC-6 todo el año.
$contents += [
	// La suscripción anual (revisión 1) se renueva el 10 de noviembre de 2027, antes de vencer: el
	// periodo nuevo empieza en el vencimiento anterior y conserva su día y su hora (contrato §5.3).
	'renewed-subscription' => array_replace($contents['subscription-annual'], [
		'license_revision' => 2,
		'issued_at' => '2027-11-10T18:00:00.000000Z',
		'period_starts_at' => '2027-11-16T06:30:00.000000Z',
		'expires_at' => '2028-11-16T06:30:00.000000Z',
		'updates_until' => '2028-11-16T06:30:00.000000Z',
	]),
	// Una prueba activada se paga el 25 de noviembre a las 12:00 y pasa a suscripción mensual del plan
	// elemental: el periodo nuevo empieza en la fecha de pago y los días de prueba no se acumulan (§5.4).
	'trial-converted-to-subscription' => array_replace($subscription, [
		'license_id' => '10000000-0000-4000-8000-000000000008',
		'activation_id' => '30000000-0000-4000-8000-000000000008',
		'license_revision' => 2,
		'issued_at' => '2026-11-25T18:00:00.000000Z',
		'period_starts_at' => '2026-11-25T18:00:00.000000Z',
		'expires_at' => '2026-12-25T18:00:00.000000Z',
		'updates_until' => '2026-12-25T18:00:00.000000Z',
	]),
	// La misma conversión, a perpetua con 6 meses de actualizaciones contados desde la fecha de pago.
	'trial-converted-to-perpetual' => array_replace($perpetual, [
		'license_id' => '10000000-0000-4000-8000-000000000009',
		'activation_id' => '30000000-0000-4000-8000-000000000009',
		'license_revision' => 2,
		'issued_at' => '2026-11-25T18:00:00.000000Z',
		'period_starts_at' => '2026-11-25T18:00:00.000000Z',
		'updates_until' => '2027-05-25T18:00:00.000000Z',
	]),
	// La perpetua sin actualizaciones compra 12 meses de mantenimiento el 20 de enero de 2027 a las
	// 12:00: como ya habían terminado, se cuentan desde la fecha de pago (§5.5).
	'perpetual-with-maintenance' => array_replace($contents['perpetual-0-months'], [
		'license_revision' => 2,
		'issued_at' => '2027-01-20T18:00:00.000000Z',
		'updates_until' => '2028-01-20T18:00:00.000000Z',
	]),
	// Suscripción mensual del plan elemental que sube a premium el 1 de diciembre a las 12:00: periodo
	// nuevo desde la fecha de pago, con los cupos del plan nuevo.
	'plan-upgrade' => array_replace($subscription, [
		'license_id' => '10000000-0000-4000-8000-000000000010',
		'activation_id' => '30000000-0000-4000-8000-000000000010',
		'license_revision' => 2,
		'issued_at' => '2026-12-01T18:00:00.000000Z',
		'period_starts_at' => '2026-12-01T18:00:00.000000Z',
		'expires_at' => '2027-01-01T18:00:00.000000Z',
		'updates_until' => '2027-01-01T18:00:00.000000Z',
		'plan' => ['plan_id' => 'premium', 'name' => 'Plan premium', 'custom' => false],
		'limits' => ['cash_registers' => 5, 'order_takers' => 10, 'kitchen_displays' => 5],
	]),
	// Suscripción premium que programó bajar a básico al vencer lo pagado (16 de diciembre) y se renovó
	// antes. La tarea diaria del 17 de diciembre firma la revisión 3 con los cupos del básico; el periodo
	// renovado no cambia.
	'scheduled-reduction-applied' => array_replace($subscription, [
		'license_id' => '10000000-0000-4000-8000-000000000011',
		'activation_id' => '30000000-0000-4000-8000-000000000011',
		'license_revision' => 3,
		'issued_at' => '2026-12-17T03:15:00.000000Z',
		'period_starts_at' => '2026-12-16T06:30:00.000000Z',
		'expires_at' => '2027-01-16T06:30:00.000000Z',
		'updates_until' => '2027-01-16T06:30:00.000000Z',
		'plan' => ['plan_id' => 'basico', 'name' => 'Plan básico', 'custom' => false],
		'limits' => ['cash_registers' => 1, 'order_takers' => 0, 'kitchen_displays' => 0],
	]),
];
// Transferencia por autoservicio (etapa 4; contrato §8.4). Una suscripción mensual activa en la
// instalación a (revisión 1) se transfiere el 20 de noviembre a las 12:00 a la instalación b. En la misma
// transacción, la anterior recibe su cierre revoked/transferred (revisión 2) y la nueva su revisión
// active (revisión 3), con una activación nueva y las mismas fechas, cupos, plan y módulos.
$transferBefore = array_replace($subscription, [
	'license_id' => '10000000-0000-4000-8000-000000000012',
	'activation_id' => '30000000-0000-4000-8000-000000000012',
]);
$contents += [
	'self-service-transfer-before' => $transferBefore,
	'self-service-transfer-closing' => array_replace($transferBefore, [
		'license_status' => 'revoked',
		'status_reason' => 'transferred',
		'license_revision' => 2,
		'issued_at' => '2026-11-20T18:00:00.000000Z',
	]),
	'self-service-transfer-new' => array_replace($transferBefore, [
		'activation_id' => '30000000-0000-4000-8000-000000000013',
		'server_id' => $installations['b']['server_id'],
		'installation_public_key' => $installations['b']['public_key'],
		'license_revision' => 3,
		'issued_at' => '2026-11-20T18:00:00.000000Z',
	]),
];
// La misma licencia perpetua, firmada después con otra llave de confianza (rotación de llaves).
$rotated = array_replace($contents['perpetual-12-months'], [
	'license_revision' => 2,
	'issued_at' => '2026-12-01T00:00:00.000000Z',
]);

// «installation» es la instalación a la que va la licencia: la que la verifica.
$installationOf = [
	$installations['a']['server_id'] => 'installation-fixture-a',
	$installations['b']['server_id'] => 'installation-fixture-b',
];
$licenses = [];
foreach ($contents as $name => $content) {
	$licenses[$name] =
		[
			'name' => $name,
			'kid' => $kid,
			'installation' => $installationOf[$content['server_id']],
			'content' => $content,
		] + jws($kid, $signingKeys[$kid], $content);
}
$licenses['rotated-key'] =
	[
		'name' => 'rotated-key',
		'kid' => 'adelpos-test-fixture-b',
		'installation' => $installationOf[$rotated['server_id']],
		'content' => $rotated,
	] + jws('adelpos-test-fixture-b', $signingKeys['adelpos-test-fixture-b'], $rotated);

// ---------------------------------------------------------------------------------------------
// Casos negativos (contrato, sección 13): lo que el cliente debe rechazar, y por qué
// ---------------------------------------------------------------------------------------------

$valid = $licenses['subscription-monthly'];
[$headerSegment, $contentSegment, $signatureSegment] = explode('.', $valid['jws']);
$badSignature = sodium_base642bin($signatureSegment, SODIUM_BASE64_VARIANT_URLSAFE_NO_PADDING);
$badSignature[0] = chr(ord($badSignature[0]) ^ 1);
$unknownHeader = base64Url(jsonText(['alg' => 'EdDSA', 'kid' => 'adelpos-test-desconocida', 'typ' => JWS_TYPE]));
$previousTypeHeader = base64Url(jsonText(['alg' => 'EdDSA', 'kid' => $kid, 'typ' => 'lic+jws']));
$reorderedHeader = base64Url(jsonText(['kid' => $kid, 'alg' => 'EdDSA', 'typ' => JWS_TYPE]));
$resign = fn(string $header): string => $header .
	'.' .
	$contentSegment .
	'.' .
	sign($signingKeys[$kid], $header . '.' . $contentSegment);
$signed = fn(array $content, string $withKid = 'adelpos-test-fixture-a', ?string $withKey = null): string => jws(
	$withKid,
	$signingKeys[$withKey ?? $withKid],
	$content,
)['jws'];
$withoutLimits = $subscription;
unset($withoutLimits['limits']);
$production = array_replace($subscription, ['environment' => 'production']);

// «verifier» describe a quien verifica: su entorno (qué llaves son de confianza) y su instalación.
// «schema_valid» dice si el contenido, por sí solo, cumple license.schema.json.
$testA = ['environment' => 'test', 'installation' => 'installation-fixture-a'];
$negative = [
	[
		'name' => 'altered-signature',
		'description' => 'Un bit de la firma cambiado.',
		'jws' => $headerSegment . '.' . $contentSegment . '.' . base64Url($badSignature),
		'verifier' => $testA,
		'expected_error' => 'invalid_signature',
		'schema_valid' => true,
	],
	[
		'name' => 'altered-content',
		'description' => 'El contenido cambia los cupos y conserva la firma original.',
		'jws' =>
			$headerSegment .
			'.' .
			base64Url(
				jsonText(
					array_replace($subscription, [
						'limits' => ['cash_registers' => 99, 'order_takers' => 99, 'kitchen_displays' => 99],
					]),
				),
			) .
			'.' .
			$signatureSegment,
		'verifier' => $testA,
		'expected_error' => 'invalid_signature',
		'schema_valid' => true,
	],
	[
		'name' => 'unknown-kid',
		'description' => 'El encabezado nombra una llave que no es de confianza.',
		'jws' => $resign($unknownHeader),
		'verifier' => $testA,
		'expected_error' => 'unknown_kid',
		'schema_valid' => true,
	],
	[
		'name' => 'previous-header-type',
		'description' => 'Encabezado con el tipo «lic+jws» del protocolo anterior.',
		'jws' => $resign($previousTypeHeader),
		'verifier' => $testA,
		'expected_error' => 'invalid_header',
		'schema_valid' => true,
	],
	[
		'name' => 'reordered-header',
		'description' => 'Encabezado con los mismos campos en otro orden: no es el encabezado exacto.',
		'jws' => $resign($reorderedHeader),
		'verifier' => $testA,
		'expected_error' => 'invalid_header',
		'schema_valid' => true,
	],
	[
		'name' => 'test-license-on-production-installation',
		'description' => 'Una licencia de prueba válida presentada a una instalación de producción.',
		'jws' => $valid['jws'],
		'verifier' => ['environment' => 'production', 'installation' => 'installation-fixture-a'],
		'expected_error' => 'unknown_kid',
		'schema_valid' => true,
	],
	[
		'name' => 'test-key-under-production-kid',
		'description' => 'Una llave de prueba firma con el nombre de una llave de producción.',
		'jws' => $signed($production, 'adelpos-prod-fixture-a', 'adelpos-test-fixture-a'),
		'verifier' => ['environment' => 'production', 'installation' => 'installation-fixture-a'],
		'expected_error' => 'invalid_signature',
		'schema_valid' => true,
	],
	[
		'name' => 'environment-does-not-match-kid',
		'description' => 'El contenido dice «production» y lo firma una llave de pruebas.',
		'jws' => $signed($production),
		'verifier' => $testA,
		'expected_error' => 'environment_mismatch',
		'schema_valid' => true,
	],
	[
		'name' => 'other-installation',
		'description' => 'Licencia válida de otra computadora: otra identidad y otra llave.',
		'jws' => $valid['jws'],
		'verifier' => ['environment' => 'test', 'installation' => 'installation-fixture-b'],
		'expected_error' => 'other_installation',
		'schema_valid' => true,
	],
	[
		'name' => 'other-installation-key',
		'description' => 'La misma identidad con la llave de otra computadora.',
		'jws' => $signed(
			array_replace($subscription, ['installation_public_key' => $installations['b']['public_key']]),
		),
		'verifier' => $testA,
		'expected_error' => 'other_installation',
		'schema_valid' => true,
	],
	[
		'name' => 'other-product',
		'description' => 'Licencia bien firmada de otro producto.',
		'jws' => $signed(array_replace($subscription, ['product_id' => 'otro_producto'])),
		'verifier' => $testA,
		'expected_error' => 'other_product',
		'schema_valid' => false,
	],
	[
		'name' => 'missing-field',
		'description' => 'Falta «limits».',
		'jws' => $signed($withoutLimits),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'schema-version-2',
		'description' => '«schema_version» 2.0: el cliente la trata como incompatible.',
		'jws' => $signed(array_replace($subscription, ['schema_version' => '2.0'])),
		'verifier' => $testA,
		'expected_error' => 'incompatible_schema',
		'schema_valid' => false,
	],
	[
		'name' => 'wrong-types',
		'description' => 'La revisión y los cupos llegan como texto.',
		'jws' => $signed(
			array_replace($subscription, [
				'license_revision' => '1',
				'limits' => ['cash_registers' => '3', 'order_takers' => '3', 'kitchen_displays' => '3'],
			]),
		),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'unlimited-does-not-exist',
		'description' => 'Un cupo vacío: en V1 no existe «sin límite».',
		'jws' => $signed(
			array_replace($subscription, [
				'limits' => ['cash_registers' => 3, 'order_takers' => null, 'kitchen_displays' => 3],
			]),
		),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'local-time-with-offset',
		'description' => 'Un instante con desfase horario en lugar de UTC terminado en «Z».',
		'jws' => $signed(array_replace($subscription, ['expires_at' => '2026-12-16T00:30:00.000000-06:00'])),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'revoked-without-reason',
		'description' => 'Revocada sin motivo.',
		'jws' => $signed(array_replace($subscription, ['license_status' => 'revoked'])),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
];

// Regla de la revisión (contrato, sección 10, punto 4). «accepted» es lo que la instalación ya
// tenía aceptado para esa licencia antes de recibir «jws».
$sameRevisionOtherBytes = $signed(array_replace($subscription, ['issued_at' => '2026-11-16T06:31:00.000000Z']));
$accepted = fn(array $license): array => [
	'license_id' => $license['content']['license_id'],
	'license_revision' => $license['content']['license_revision'],
	'sha256' => $license['sha256'],
];
$revisionCases = [
	[
		'name' => 'first-license',
		'description' => 'No había ninguna licencia aceptada.',
		'accepted' => null,
		'jws' => $valid['jws'],
		'expected' => 'accepted',
	],
	[
		'name' => 'higher-revision',
		'description' => 'Llega la revisión 2 después de aceptar la 1.',
		'accepted' => $accepted($valid),
		'jws' => $licenses['closing-deactivated']['jws'],
		'expected' => 'accepted',
	],
	[
		'name' => 'same-revision-identical-bytes',
		'description' => 'La misma revisión, idéntica byte por byte, se vuelve a aceptar.',
		'accepted' => $accepted($valid),
		'jws' => $valid['jws'],
		'expected' => 'accepted',
	],
	[
		'name' => 'same-revision-other-bytes',
		'description' => 'La misma revisión con otro contenido se rechaza.',
		'accepted' => $accepted($valid),
		'jws' => $sameRevisionOtherBytes,
		'expected' => 'stale_revision',
	],
	[
		'name' => 'lower-revision',
		'description' => 'Llega la revisión 1 después de aceptar la 2: no se retrocede.',
		'accepted' => $accepted($licenses['closing-deactivated']),
		'jws' => $valid['jws'],
		'expected' => 'stale_revision',
	],
	[
		'name' => 'renewal-same-activation',
		'description' => 'Llega la renovación (revisión 2, misma activación) después de aceptar la revisión 1.',
		'accepted' => $accepted($licenses['subscription-annual']),
		'jws' => $licenses['renewed-subscription']['jws'],
		'expected' => 'accepted',
	],
	[
		'name' => 'other-license-is-independent',
		'description' => 'La revisión aceptada de otra licencia no cuenta.',
		'accepted' => $accepted($licenses['closing-transferred']),
		'jws' => $valid['jws'],
		'expected' => 'accepted',
	],
	// Transferencia por autoservicio (etapa 4): cada computadora acepta lo suyo.
	[
		'name' => 'transfer-new-installation-first-revision',
		'description' => 'La computadora nueva acepta su primera revisión (3) de una licencia que ya tenía revisiones.',
		'installation' => 'installation-fixture-b',
		'accepted' => null,
		'jws' => $licenses['self-service-transfer-new']['jws'],
		'expected' => 'accepted',
	],
	[
		'name' => 'transfer-old-installation-closing',
		'description' =>
			'La computadora anterior acepta su cierre «transferred» (revisión 2), mayor que su revisión 1.',
		'installation' => 'installation-fixture-a',
		'accepted' => $accepted($licenses['self-service-transfer-before']),
		'jws' => $licenses['self-service-transfer-closing']['jws'],
		'expected' => 'accepted',
	],
	[
		'name' => 'transfer-new-revision-is-not-for-the-old-installation',
		'description' => 'La revisión de la computadora nueva no sirve en la anterior: es de otra instalación.',
		'installation' => 'installation-fixture-a',
		'accepted' => $accepted($licenses['self-service-transfer-before']),
		'jws' => $licenses['self-service-transfer-new']['jws'],
		'expected' => 'other_installation',
	],
];
// Las demás las verifica la instalación a.
foreach ($revisionCases as $index => $case) {
	$revisionCases[$index] = array_merge(
		['name' => $case['name'], 'description' => $case['description'], 'installation' => 'installation-fixture-a'],
		$case,
	);
}

// ---------------------------------------------------------------------------------------------
// Fechas (contrato, secciones 5.1, 5.2, 5.4 y 5.5). Las calcula solo el servidor.
// Cada resultado está calculado a mano. America/Monterrey va en UTC-6 todo el año.
// America/Tijuana sigue el horario de Estados Unidos: en 2026 cambia el 1 de noviembre a las
// 09:00Z; en 2027, el 14 de marzo a las 10:00Z y el 7 de noviembre a las 09:00Z.
// ---------------------------------------------------------------------------------------------

$monterrey = 'America/Monterrey';
$tijuana = 'America/Tijuana';
$addMonths = fn(string $name, string $start, int $months, string $zone, string $expected): array => [
	'name' => $name,
	'time_zone' => $zone,
	'start' => $start,
	'months' => $months,
	'expected' => $expected,
];
$dates = [
	// Sumar meses conserva el día ancla y la hora local del inicio.
	'add_months' => [
		$addMonths(
			'31 de enero más 1 mes',
			'2026-01-31T16:00:00.000000Z',
			1,
			$monterrey,
			'2026-02-28T16:00:00.000000Z',
		),
		$addMonths(
			'31 de enero más 2 meses',
			'2026-01-31T16:00:00.000000Z',
			2,
			$monterrey,
			'2026-03-31T16:00:00.000000Z',
		),
		$addMonths(
			'31 de enero más 3 meses',
			'2026-01-31T16:00:00.000000Z',
			3,
			$monterrey,
			'2026-04-30T16:00:00.000000Z',
		),
		$addMonths(
			'31 de enero más 12 meses',
			'2026-01-31T16:00:00.000000Z',
			12,
			$monterrey,
			'2027-01-31T16:00:00.000000Z',
		),
		$addMonths(
			'31 de enero más 1 mes en año bisiesto',
			'2028-01-31T16:00:00.000000Z',
			1,
			$monterrey,
			'2028-02-29T16:00:00.000000Z',
		),
		$addMonths(
			'29 de febrero más 12 meses',
			'2028-02-29T16:00:00.000000Z',
			12,
			$monterrey,
			'2029-02-28T16:00:00.000000Z',
		),
		$addMonths(
			'29 de febrero más 48 meses',
			'2028-02-29T16:00:00.000000Z',
			48,
			$monterrey,
			'2032-02-29T16:00:00.000000Z',
		),
		$addMonths(
			'30 de noviembre más 3 meses, con cambio de año',
			'2026-11-30T16:00:00.000000Z',
			3,
			$monterrey,
			'2027-02-28T16:00:00.000000Z',
		),
		$addMonths(
			'el día local no es el día en UTC',
			'2026-03-01T03:30:00.000000Z',
			1,
			$monterrey,
			'2026-03-29T03:30:00.000000Z',
		),
		$addMonths(
			'termina el horario de verano y el mes no tiene día 31',
			'2026-10-31T12:00:00.000000Z',
			1,
			$tijuana,
			'2026-11-30T13:00:00.000000Z',
		),
		$addMonths(
			'la hora local no existe: primer instante después del salto',
			'2027-02-14T10:30:00.000000Z',
			1,
			$tijuana,
			'2027-03-14T10:00:00.000000Z',
		),
		$addMonths(
			'la hora local se repite: se usa la primera',
			'2027-10-07T08:30:00.000000Z',
			1,
			$tijuana,
			'2027-11-07T08:30:00.000000Z',
		),
	],
	// «15 días» son 15 días de calendario a la misma hora local.
	'add_days' => [
		[
			'name' => '15 días',
			'time_zone' => $monterrey,
			'start' => '2026-09-25T12:00:00.000000Z',
			'days' => 15,
			'expected' => '2026-10-10T12:00:00.000000Z',
		],
		[
			'name' => '15 días a través del fin del horario de verano',
			'time_zone' => $tijuana,
			'start' => '2026-10-25T12:00:00.000000Z',
			'days' => 15,
			'expected' => '2026-11-09T13:00:00.000000Z',
		],
	],
	// Primer periodo de cada tipo de licencia, activada el 2026-11-16 a las 00:30 de Monterrey.
	'first_period' => [],
];
$firstPeriods = [
	[
		'perpetua sin actualizaciones',
		['license_type' => 'perpetual', 'updates_months' => 0],
		null,
		'2026-11-16T06:30:00.000000Z',
	],
	[
		'perpetua con 6 meses',
		['license_type' => 'perpetual', 'updates_months' => 6],
		null,
		'2027-05-16T06:30:00.000000Z',
	],
	[
		'perpetua con 12 meses',
		['license_type' => 'perpetual', 'updates_months' => 12],
		null,
		'2027-11-16T06:30:00.000000Z',
	],
	[
		'suscripción mensual',
		['license_type' => 'subscription', 'billing_period' => 'monthly'],
		'2026-12-16T06:30:00.000000Z',
		null,
	],
	[
		'suscripción trimestral',
		['license_type' => 'subscription', 'billing_period' => 'quarterly'],
		'2027-02-16T06:30:00.000000Z',
		null,
	],
	[
		'suscripción semestral',
		['license_type' => 'subscription', 'billing_period' => 'semiannual'],
		'2027-05-16T06:30:00.000000Z',
		null,
	],
	[
		'suscripción anual',
		['license_type' => 'subscription', 'billing_period' => 'annual'],
		'2027-11-16T06:30:00.000000Z',
		null,
	],
	['prueba de 15 días', ['license_type' => 'trial', 'trial_duration' => '15d'], '2026-12-01T06:30:00.000000Z', null],
	['prueba de 1 mes', ['license_type' => 'trial', 'trial_duration' => '1m'], '2026-12-16T06:30:00.000000Z', null],
	['prueba de 3 meses', ['license_type' => 'trial', 'trial_duration' => '3m'], '2027-02-16T06:30:00.000000Z', null],
];
foreach ($firstPeriods as [$name, $terms, $expires, $updates]) {
	$dates['first_period'][] = [
		'name' => $name,
		'time_zone' => $monterrey,
		'terms' => $terms,
		'start' => '2026-11-16T06:30:00.000000Z',
		'expected' => [
			'period_starts_at' => '2026-11-16T06:30:00.000000Z',
			'expires_at' => $expires,
			// En suscripción y prueba, las actualizaciones terminan con la vigencia.
			'updates_until' => $updates ?? $expires,
			'anchor_day' => 16,
			'anchor_local_time' => '00:30:00.000000',
		],
	];
}

// Renovación de una suscripción (§5.3): límite = vencimiento + grace_days × 24 h, exclusivo. Antes del
// límite, la base es el vencimiento y se conserva el ancla; desde el límite, la base es la fecha de pago.
// Vence el 2 de marzo de 2027 a las 10:00 de Monterrey (16:00 UTC), con día ancla 2.
$renewal = fn(
	string $name,
	string $zone,
	string $expires,
	string $paid,
	string $period,
	int $day,
	string $time,
	array $expected,
): array => [
	'name' => $name,
	'time_zone' => $zone,
	'expires_at' => $expires,
	'grace_days' => 5,
	'paid_at' => $paid,
	'billing_period' => $period,
	'anchor_day' => $day,
	'anchor_local_time' => $time,
	'expected' => [
		'period_starts_at' => $expected[0],
		'expires_at' => $expected[1],
		'anchor_day' => $expected[2],
		'anchor_local_time' => $expected[3],
	],
];
$march2 = '2027-03-02T16:00:00.000000Z';
$ten = '10:00:00.000000';
$dates['renewal'] = [
	$renewal(
		'paga el 1 de marzo, antes de vencer',
		$monterrey,
		$march2,
		'2027-03-01T16:00:00.000000Z',
		'monthly',
		2,
		$ten,
		[$march2, '2027-04-02T16:00:00.000000Z', 2, $ten],
	),
	$renewal(
		'paga el 5 de marzo, dentro de la tolerancia',
		$monterrey,
		$march2,
		'2027-03-05T16:00:00.000000Z',
		'monthly',
		2,
		$ten,
		[$march2, '2027-04-02T16:00:00.000000Z', 2, $ten],
	),
	$renewal(
		'un microsegundo antes del límite de la tolerancia',
		$monterrey,
		$march2,
		'2027-03-07T15:59:59.999999Z',
		'monthly',
		2,
		$ten,
		[$march2, '2027-04-02T16:00:00.000000Z', 2, $ten],
	),
	$renewal(
		'paga el 7 de marzo a las 10:00, justo en el límite',
		$monterrey,
		$march2,
		'2027-03-07T16:00:00.000000Z',
		'monthly',
		2,
		$ten,
		['2027-03-07T16:00:00.000000Z', '2027-04-07T16:00:00.000000Z', 7, $ten],
	),
	$renewal('paga el 20 de marzo', $monterrey, $march2, '2027-03-20T16:00:00.000000Z', 'monthly', 2, $ten, [
		'2027-03-20T16:00:00.000000Z',
		'2027-04-20T16:00:00.000000Z',
		20,
		$ten,
	]),
	// Día ancla 31: el 28 de febrero vuelve al 31 de marzo, y el 31 de marzo pasa al 30 de abril.
	$renewal(
		'encadenada con día ancla 31, desde febrero',
		$monterrey,
		'2027-02-28T16:00:00.000000Z',
		'2027-02-20T16:00:00.000000Z',
		'monthly',
		31,
		$ten,
		['2027-02-28T16:00:00.000000Z', '2027-03-31T16:00:00.000000Z', 31, $ten],
	),
	$renewal(
		'encadenada con día ancla 31, desde marzo',
		$monterrey,
		'2027-03-31T16:00:00.000000Z',
		'2027-03-20T16:00:00.000000Z',
		'monthly',
		31,
		$ten,
		['2027-03-31T16:00:00.000000Z', '2027-04-30T16:00:00.000000Z', 31, $ten],
	),
	$renewal(
		'cambio de mensual a anual al renovar',
		$monterrey,
		$march2,
		'2027-03-01T16:00:00.000000Z',
		'annual',
		2,
		$ten,
		[$march2, '2028-03-02T16:00:00.000000Z', 2, $ten],
	),
	// En Tijuana vence a las 10:00 del horario estándar (18:00 UTC); el periodo nuevo vence a las 10:00
	// del horario de verano (17:00 UTC).
	$renewal(
		'zona del cliente con cambio de horario',
		$tijuana,
		'2027-03-02T18:00:00.000000Z',
		'2027-03-01T18:00:00.000000Z',
		'monthly',
		2,
		$ten,
		['2027-03-02T18:00:00.000000Z', '2027-04-02T17:00:00.000000Z', 2, $ten],
	),
];
// Conversión de una prueba activada en licencia de pago (§5.4): el periodo nuevo empieza en la fecha de
// pago, el 25 de noviembre de 2026 a las 12:00 de Monterrey, con ese día y esa hora como ancla.
$conversion = fn(string $name, array $terms, ?string $expires, string $updates): array => [
	'name' => $name,
	'time_zone' => $monterrey,
	'terms' => $terms,
	'paid_at' => '2026-11-25T18:00:00.000000Z',
	'expected' => [
		'period_starts_at' => '2026-11-25T18:00:00.000000Z',
		'expires_at' => $expires,
		'updates_until' => $updates,
		'anchor_day' => 25,
		'anchor_local_time' => '12:00:00.000000',
	],
];
$dates['conversion'] = [
	$conversion(
		'prueba a suscripción mensual',
		['license_type' => 'subscription', 'billing_period' => 'monthly'],
		'2026-12-25T18:00:00.000000Z',
		'2026-12-25T18:00:00.000000Z',
	),
	$conversion(
		'prueba a suscripción anual',
		['license_type' => 'subscription', 'billing_period' => 'annual'],
		'2027-11-25T18:00:00.000000Z',
		'2027-11-25T18:00:00.000000Z',
	),
	$conversion(
		'prueba a perpetua con 6 meses',
		['license_type' => 'perpetual', 'updates_months' => 6],
		null,
		'2027-05-25T18:00:00.000000Z',
	),
	$conversion(
		'prueba a perpetua sin actualizaciones',
		['license_type' => 'perpetual', 'updates_months' => 0],
		null,
		'2026-11-25T18:00:00.000000Z',
	),
];
// Mantenimiento de una perpetua (§5.5 y decisión 4 del propietario): 12 meses desde la fecha posterior
// entre el pago y el fin vigente de las actualizaciones.
$maintenance = fn(string $name, string $until, int $day, string $time, string $paid, array $expected): array => [
	'name' => $name,
	'time_zone' => $monterrey,
	'updates_until' => $until,
	'anchor_day' => $day,
	'anchor_local_time' => $time,
	'paid_at' => $paid,
	'expected' => [
		'updates_from' => $expected[0],
		'updates_until' => $expected[1],
		'anchor_day' => $expected[2],
		'anchor_local_time' => $expected[3],
	],
];
$dates['maintenance'] = [
	$maintenance(
		'antes de que terminen las actualizaciones',
		'2027-05-16T06:30:00.000000Z',
		16,
		'00:30:00.000000',
		'2027-04-01T18:00:00.000000Z',
		['2027-05-16T06:30:00.000000Z', '2028-05-16T06:30:00.000000Z', 16, '00:30:00.000000'],
	),
	$maintenance(
		'encadenado: la segunda compra se suma al fin nuevo',
		'2028-05-16T06:30:00.000000Z',
		16,
		'00:30:00.000000',
		'2027-06-01T18:00:00.000000Z',
		['2028-05-16T06:30:00.000000Z', '2029-05-16T06:30:00.000000Z', 16, '00:30:00.000000'],
	),
	$maintenance(
		'después de que terminaron: desde la fecha de pago',
		'2026-11-16T06:30:00.000000Z',
		16,
		'00:30:00.000000',
		'2027-01-20T18:00:00.000000Z',
		['2027-01-20T18:00:00.000000Z', '2028-01-20T18:00:00.000000Z', 20, '12:00:00.000000'],
	),
];

// ---------------------------------------------------------------------------------------------
// Bonificación de un cambio de plan (decisión 6 del propietario para la etapa 3, corregida por la
// decisión 3 para la etapa 4; propuestas V1.1 n.º 27 y 28). Cuentan todos los periodos pagados que
// todavía no terminan en el instante del pago:
//
//     valor del periodo = monto cobrado + bonificación aplicada en ese pago
//     parte             = valor del periodo × segundos no consumidos ÷ segundos del periodo
//
// Los segundos son completos, un periodo que todavía no empieza cuenta completo, cada parte se redondea
// al centavo (la mitad hacia arriba) y después se suman. Los montos van en centavos y en texto MXN.
// Útiles si algún día AD-EL POS muestra montos.
// ---------------------------------------------------------------------------------------------

$mxn = fn(int $cents): string => sprintf('%d.%02d', intdiv($cents, 100), $cents % 100);
// Un periodo pagado: lo cobrado, la bonificación que se aplicó en ese pago, su inicio y su fin.
$paidPeriod = fn(int $amount, int $applied, string $start, string $end): array => [
	'amount_cents' => $amount,
	'amount_mxn' => $mxn($amount),
	'applied_credit_cents' => $applied,
	'applied_credit_mxn' => $mxn($applied),
	'value_cents' => $amount + $applied,
	'value_mxn' => $mxn($amount + $applied),
	'period_starts_at' => $start,
	'expires_at' => $end,
];
// Resultado esperado de un periodo: segundos no consumidos, segundos del periodo y su parte.
$part = fn(int $remaining, int $period, int $credit): array => [
	'remaining_seconds' => $remaining,
	'period_seconds' => $period,
	'credit_cents' => $credit,
	'credit_mxn' => $mxn($credit),
];
$credit = fn(string $name, string $paidAt, array $periods, array $parts): array => [
	'name' => $name,
	'paid_at' => $paidAt,
	'periods' => $periods,
	'expected' => [
		'parts' => $parts,
		'credit_cents' => array_sum(array_column($parts, 'credit_cents')),
		'credit_mxn' => $mxn(array_sum(array_column($parts, 'credit_cents'))),
	],
];
$march = ['2027-03-01T16:00:00.000000Z', '2027-04-01T16:00:00.000000Z'];
$april = ['2027-04-01T16:00:00.000000Z', '2027-05-01T16:00:00.000000Z'];
// Del 16 de marzo al 16 de abril (31 días) y del 16 de abril al 16 de mayo (30 días), a las 10:00 de Monterrey.
$sixteenth = ['2027-03-16T16:00:00.000000Z', '2027-04-16T16:00:00.000000Z'];
$nextSixteenth = ['2027-04-16T16:00:00.000000Z', '2027-05-16T16:00:00.000000Z'];
$credits = [
	// 900.00 × 1 382 400 ÷ 2 678 400 = 464.516… → 464.52
	$credit(
		'mensual de 900.00, faltan 16 de 31 días',
		'2027-03-16T16:00:00.000000Z',
		[$paidPeriod(90000, 0, ...$march)],
		[$part(1382400, 2678400, 46452)],
	),
	// 850.00 × 16 ÷ 31 = 438.709… → 438.71
	$credit(
		'mensual de 850.00, faltan 16 de 31 días',
		'2027-03-16T16:00:00.000000Z',
		[$paidPeriod(85000, 0, ...$march)],
		[$part(1382400, 2678400, 43871)],
	),
	// Anual de 9,000.00 del 1 de marzo de 2027 al 1 de marzo de 2028 (366 días); faltan 351 días.
	$credit(
		'anual de 9,000.00, mayor que el precio nuevo de un plan mensual',
		'2027-03-16T16:00:00.000000Z',
		[$paidPeriod(900000, 0, '2027-03-01T16:00:00.000000Z', '2028-03-01T16:00:00.000000Z')],
		[$part(30326400, 31622400, 863115)],
	),
	$credit(
		'al empezar el periodo, todo su valor',
		'2027-03-01T16:00:00.000000Z',
		[$paidPeriod(90000, 0, ...$march)],
		[$part(2678400, 2678400, 90000)],
	),
	$credit(
		'al vencer, nada',
		'2027-04-01T16:00:00.000000Z',
		[$paidPeriod(90000, 0, ...$march)],
		[$part(0, 2678400, 0)],
	),
	$credit(
		'un periodo que todavía no empieza cuenta completo',
		'2027-02-20T16:00:00.000000Z',
		[$paidPeriod(90000, 0, ...$march)],
		[$part(2678400, 2678400, 90000)],
	),
	// 1 centavo × 1 s ÷ 2 s = 0.5 → 1 centavo.
	$credit(
		'la mitad de un centavo sube',
		'2027-01-01T00:00:01.000000Z',
		[$paidPeriod(1, 0, '2027-01-01T00:00:00.000000Z', '2027-01-01T00:00:02.000000Z')],
		[$part(1, 2, 1)],
	),
	// Faltan 1.999999 s: cuentan como 1. 3.00 × 1 ÷ 3 = 1.00.
	$credit(
		'segundos completos',
		'2027-01-01T00:00:01.000001Z',
		[$paidPeriod(300, 0, '2027-01-01T00:00:00.000000Z', '2027-01-01T00:00:03.000000Z')],
		[$part(1, 3, 100)],
	),
	// Renovó el 20 de marzo un mes por adelantado (900.00) y el 28 de marzo sube de plan. Del periodo en curso
	// faltan 4 de 31 días: 900.00 × 4 ÷ 31 = 116.129… → 116.13. El mes de abril no ha empezado: cuenta
	// completo, 900.00. Total: 1,016.13.
	$credit(
		'renovación anticipada con subida de plan: 4 días del periodo en curso más el mes pagado por adelantado',
		'2027-03-28T16:00:00.000000Z',
		[$paidPeriod(90000, 0, ...$march), $paidPeriod(90000, 0, ...$april)],
		[$part(345600, 2678400, 11613), $part(2592000, 2592000, 90000)],
	),
	// El 16 de marzo subió del plan básico (400.00, faltaban 16 de 31 días: 206.45) al elemental (900.00):
	// cobró 693.55. Ese periodo vale 693.55 + 206.45 = 900.00. El 1 de abril vuelve a subir y faltan 15 de
	// 31 días: 900.00 × 15 ÷ 31 = 435.483… → 435.48. Con solo lo cobrado habría sido 335.59.
	$credit(
		'segunda subida sobre un periodo pagado con bonificación: vale lo cobrado más la bonificación',
		'2027-04-01T16:00:00.000000Z',
		[$paidPeriod(69355, 20645, ...$sixteenth)],
		[$part(1296000, 2678400, 43548)],
	),
	// El mismo periodo pagado con bonificación (900.00), más abril-mayo renovado por adelantado el 8 de abril
	// (900.00). El 10 de abril sube de plan: faltan 6 de 31 días del periodo en curso, 900.00 × 6 ÷ 31 =
	// 174.193… → 174.19, y el mes renovado cuenta completo. Total: 1,074.19.
	$credit(
		'combinación: periodo pagado con bonificación más el mes renovado por adelantado',
		'2027-04-10T16:00:00.000000Z',
		[$paidPeriod(69355, 20645, ...$sixteenth), $paidPeriod(90000, 0, ...$nextSixteenth)],
		[$part(518400, 2678400, 17419), $part(2592000, 2592000, 90000)],
	),
];

// ---------------------------------------------------------------------------------------------
// Estado temporal, calculado por el cliente (contrato, sección 5.6)
//   ahora_efectivo = máximo(reloj local, última hora confiable)
// ---------------------------------------------------------------------------------------------

$state = fn(string $name, string $license, string $clock, ?string $trusted, string $expected): array => [
	'name' => $name,
	'license' => $license,
	'local_clock' => $clock,
	'last_trusted_time' => $trusted,
	'expected_state' => $expected,
];
$temporalStates = [
	// Suscripción mensual: vence el 2026-12-16T06:30Z y su tolerancia termina 5 × 86 400 s después.
	$state('un microsegundo antes de vencer', 'subscription-monthly', '2026-12-16T06:29:59.999999Z', null, 'active'),
	$state(
		'en el instante de vencer empieza la tolerancia',
		'subscription-monthly',
		'2026-12-16T06:30:00.000000Z',
		null,
		'grace',
	),
	$state(
		'un microsegundo antes de agotar la tolerancia',
		'subscription-monthly',
		'2026-12-21T06:29:59.999999Z',
		null,
		'grace',
	),
	$state(
		'en el límite de la tolerancia ya está vencida',
		'subscription-monthly',
		'2026-12-21T06:30:00.000000Z',
		null,
		'expired',
	),
	// Prueba: sin tolerancia.
	$state('prueba un microsegundo antes de vencer', 'trial-15-days', '2026-12-01T06:29:59.999999Z', null, 'active'),
	$state('prueba en el instante de vencer', 'trial-15-days', '2026-12-01T06:30:00.000000Z', null, 'expired'),
	// Perpetua: no vence, aunque hayan terminado sus actualizaciones.
	$state('perpetua diez años después', 'perpetual-0-months', '2036-11-16T06:30:00.000000Z', null, 'active'),
	// Atrasar el reloj nunca prolonga una licencia.
	$state(
		'reloj atrasado a antes del vencimiento',
		'subscription-monthly',
		'2026-11-20T00:00:00.000000Z',
		'2026-12-25T00:00:00.000000Z',
		'expired',
	),
	$state(
		'reloj atrasado dentro de la tolerancia',
		'subscription-monthly',
		'2026-12-01T00:00:00.000000Z',
		'2026-12-18T00:00:00.000000Z',
		'grace',
	),
	$state(
		'reloj correcto con una hora confiable anterior',
		'subscription-monthly',
		'2026-12-25T00:00:00.000000Z',
		'2026-11-20T00:00:00.000000Z',
		'expired',
	),
	$state(
		'prueba con el reloj atrasado',
		'trial-15-days',
		'2026-11-17T00:00:00.000000Z',
		'2026-12-01T06:30:00.000000Z',
		'expired',
	),
	// Una licencia revocada está revocada en cualquier momento.
	$state(
		'revisión de cierre antes del vencimiento',
		'closing-deactivated',
		'2026-11-21T00:00:00.000000Z',
		null,
		'revoked',
	),
	$state('revisión de cierre de una perpetua', 'closing-transferred', '2030-01-01T00:00:00.000000Z', null, 'revoked'),
];

// ---------------------------------------------------------------------------------------------
// Pruebas de posesión (contrato, sección 8.2), para las cuatro acciones
// ---------------------------------------------------------------------------------------------

$proofs = [];
foreach (['activate', 'transfer', 'refresh', 'deactivate'] as $action) {
	$activationId = in_array($action, ['activate', 'transfer'], true) ? null : $subscription['activation_id'];
	$challengeId = '55555555-5555-4555-8555-555555555555';
	$nonce = base64Url(hash('sha256', 'ADELPOS LICENSE PUBLIC TEST NONCE ' . $action, true));
	$message = implode("\n", [
		PROOF_PREFIX,
		$action,
		$challengeId,
		$nonce,
		'adel_pos',
		$installations['a']['server_id'],
		$activationId ?? '-',
	]);
	$proofs[] = [
		'action' => $action,
		'installation' => 'installation-fixture-a',
		'challenge_id' => $challengeId,
		'nonce' => $nonce,
		'product_id' => 'adel_pos',
		'server_id' => $installations['a']['server_id'],
		'activation_id' => $activationId,
		'message' => $message,
		'proof' => sign($installations['a'], $message),
	];
}

// ---------------------------------------------------------------------------------------------
// Solicitudes sin internet «.licreq» (contrato, sección 9.1), para las tres acciones
// ---------------------------------------------------------------------------------------------

$requests = [];
foreach (['activate', 'renew', 'deactivate'] as $index => $action) {
	$payload = [
		'action' => $action,
		'request_id' => '44444444-4444-4444-8444-44444444444' . ($index + 1),
		'created_at' => '2026-11-16T06:00:00Z',
		'product_id' => 'adel_pos',
		'server_id' => $installations['a']['server_id'],
		'installation_public_key' => $installations['a']['public_key'],
		'app_version' => '0.12.0',
	];
	if ($action === 'activate') {
		// Código comercial de ejemplo, el del contrato. No corresponde a ninguna licencia.
		$payload['license_key'] = 'K7M-9R3X-6TVP-8CHD';
	} else {
		$payload['license_id'] = $subscription['license_id'];
		$payload['activation_id'] = $subscription['activation_id'];
	}
	$payloadJson = jsonText($payload);
	$segment = base64Url($payloadJson);
	$requests[] = [
		'action' => $action,
		'installation' => 'installation-fixture-a',
		'payload' => $payload,
		'payload_json' => $payloadJson,
		'message' => REQUEST_PREFIX . $segment,
		'envelope_json' => jsonText([
			'schema_version' => '1.0',
			'payload_b64u' => $segment,
			'signature_b64u' => sign($installations['a'], REQUEST_PREFIX . $segment),
		]),
	];
}

// =============================================================================================
// Contrato V1.1 (Anexo B). Todo lo que sigue es nuevo: los casos de la 1.0 no cambian.
// =============================================================================================

// ---------------------------------------------------------------------------------------------
// Funciones y sus condiciones (secciones 4 y 4.1)
// ---------------------------------------------------------------------------------------------

// Una licencia 1.1 lleva los 21 campos de la 1.0 y, al final, «feature_terms». Cada condición lleva
// «source», «until» y «grace_days», en ese orden. Todas van a la instalación a, con la llave a.
$version11 = array_replace($subscription, ['schema_version' => '1.1']) + ['feature_terms' => new stdClass()];
$term = fn(string $source, string $until, int $graceDays): array => [
	'source' => $source,
	'until' => $until,
	'grace_days' => $graceDays,
];
$withCloud = fn(array $condition): array => [
	'features' => ['cloud' => true],
	'feature_terms' => ['cloud' => $condition],
];
$basicPlan = [
	'plan' => ['plan_id' => 'basico', 'name' => 'Plan básico', 'custom' => false],
	'limits' => ['cash_registers' => 1, 'order_takers' => 0, 'kitchen_displays' => 0],
];
$perpetualTerms = ['license_type' => 'perpetual', 'billing_period' => null, 'expires_at' => null, 'grace_days' => 0];
// Condición de ADEL POS Cloud por plan en la suscripción mensual: el vencimiento y la tolerancia de la licencia.
$cloudTerm = $term('plan', '2026-12-16T06:30:00.000000Z', 5);
// Suscripción trimestral del plan básico, que no incluye la función (del 16 de noviembre al 16 de febrero).
$quarterly = array_replace($version11, $basicPlan, [
	'billing_period' => 'quarterly',
	'expires_at' => '2027-02-16T06:30:00.000000Z',
	'updates_until' => '2027-02-16T06:30:00.000000Z',
]);

// Licencias 1.1 que el servidor puede firmar. Las fechas están calculadas a mano con las reglas de §11.5.
$featureContents = [
	// El ejemplo de la sección 4 del contrato: una suscripción mensual cuyo plan incluye ADEL POS Cloud.
	'cloud-by-plan' => array_replace(
		$version11,
		[
			'license_id' => '10000000-0000-4000-8000-000000000101',
			'activation_id' => '30000000-0000-4000-8000-000000000101',
		],
		$withCloud($cloudTerm),
	),
	// El 1 de diciembre a las 12:00 se paga el agregado en la trimestral: vale hasta el siguiente corte de la
	// licencia (su día ancla y su hora local), el 16 de diciembre a las 00:30, con 5 días de tolerancia.
	'cloud-addon-subscription' => array_replace(
		$quarterly,
		[
			'license_id' => '10000000-0000-4000-8000-000000000102',
			'activation_id' => '30000000-0000-4000-8000-000000000102',
			'license_revision' => 2,
			'issued_at' => '2026-12-01T18:00:00.000000Z',
		],
		$withCloud($term('addon', '2026-12-16T06:30:00.000000Z', 5)),
	),
	// Una perpetua paga el agregado el 1 de diciembre a las 12:00: un mes completo, hasta el 1 de enero a la
	// misma hora. El ancla de sus cortes es ese pago.
	'cloud-addon-perpetual' => array_replace(
		$version11,
		$perpetualTerms,
		[
			'license_id' => '10000000-0000-4000-8000-000000000103',
			'activation_id' => '30000000-0000-4000-8000-000000000103',
			'license_revision' => 2,
			'issued_at' => '2026-12-01T18:00:00.000000Z',
			'updates_until' => '2027-05-16T06:30:00.000000Z',
		],
		$withCloud($term('addon', '2027-01-01T18:00:00.000000Z', 5)),
	),
	// Sin funciones: los dos objetos vacíos.
	'without-features' => array_replace($version11, [
		'license_id' => '10000000-0000-4000-8000-000000000104',
		'activation_id' => '30000000-0000-4000-8000-000000000104',
	]),
	// La trimestral con el agregado hasta el 16 de diciembre, sin pagar el mes siguiente, se renueva por
	// adelantado el 18 de diciembre a las 12:00 (§5.3: desde su vencimiento, el 16 de febrero). La revisión
	// renovada conserva la condición del agregado, que ese día está en su tolerancia.
	'cloud-in-grace' => array_replace(
		$quarterly,
		[
			'license_id' => '10000000-0000-4000-8000-000000000105',
			'activation_id' => '30000000-0000-4000-8000-000000000105',
			'license_revision' => 3,
			'issued_at' => '2026-12-18T18:00:00.000000Z',
			'period_starts_at' => '2027-02-16T06:30:00.000000Z',
			'expires_at' => '2027-05-16T06:30:00.000000Z',
			'updates_until' => '2027-05-16T06:30:00.000000Z',
		],
		$withCloud($term('addon', '2026-12-16T06:30:00.000000Z', 5)),
	),
	// La misma historia, renovada el 10 de enero: el agregado ya pasó su tolerancia (21 de diciembre).
	'cloud-expired' => array_replace(
		$quarterly,
		[
			'license_id' => '10000000-0000-4000-8000-000000000106',
			'activation_id' => '30000000-0000-4000-8000-000000000106',
			'license_revision' => 3,
			'issued_at' => '2027-01-10T18:00:00.000000Z',
			'period_starts_at' => '2027-02-16T06:30:00.000000Z',
			'expires_at' => '2027-05-16T06:30:00.000000Z',
			'updates_until' => '2027-05-16T06:30:00.000000Z',
		],
		$withCloud($term('addon', '2026-12-16T06:30:00.000000Z', 5)),
	),
	// Una función que este cliente no conoce, con su condición. El cliente la ignora sin habilitar nada, y
	// «cloud» se evalúa igual.
	'unknown-feature' => array_replace(
		$version11,
		[
			'license_id' => '10000000-0000-4000-8000-000000000107',
			'activation_id' => '30000000-0000-4000-8000-000000000107',
		],
		[
			'features' => ['cloud' => true, 'otra_funcion' => true],
			'feature_terms' => [
				'cloud' => $cloudTerm,
				'otra_funcion' => $term('plan', '2026-12-16T06:30:00.000000Z', 0),
			],
		],
	),
];
// El cierre «deactivated» de la licencia con ADEL POS Cloud por plan conserva la función y su condición,
// pero una licencia revocada no tiene ninguna función activa.
$featureContents['cloud-closing-deactivated'] = array_replace($featureContents['cloud-by-plan'], $closing, [
	'status_reason' => 'deactivated',
]);

// Contenidos que el servidor nunca firma, pero que un cliente 1.1 acepta y evalúa con la regla de §4.1:
// un problema dentro de «feature_terms» solo deja inactiva esa función. «schema_valid» dice si cumplen
// license.schema.json, que describe lo que firma el servidor.
$malformedTerms = [
	// La única sana: los problemas de las demás no la afectan.
	'cloud' => ['condición bien formada', $cloudTerm, 'active'],
	'sin_grace_days' => [
		'falta «grace_days»',
		['source' => 'plan', 'until' => '2026-12-16T06:30:00.000000Z'],
		'malformed_terms',
	],
	'campo_sobrante' => ['sobra un campo', $cloudTerm + ['price' => '300.00'], 'malformed_terms'],
	'until_con_desfase' => [
		'«until» con desfase horario en lugar de UTC terminado en «Z»',
		array_replace($cloudTerm, ['until' => '2026-12-16T00:30:00.000000-06:00']),
		'malformed_terms',
	],
	'until_nulo' => ['«until» vacío (null)', array_replace($cloudTerm, ['until' => null]), 'malformed_terms'],
	'until_inexistente' => [
		'«until» en una fecha que no existe',
		array_replace($cloudTerm, ['until' => '2026-02-30T06:30:00.000000Z']),
		'malformed_terms',
	],
	'grace_31' => ['«grace_days» mayor que 30', array_replace($cloudTerm, ['grace_days' => 31]), 'malformed_terms'],
	'grace_negativo' => ['«grace_days» negativo', array_replace($cloudTerm, ['grace_days' => -1]), 'malformed_terms'],
	'grace_texto' => ['«grace_days» como texto', array_replace($cloudTerm, ['grace_days' => '5']), 'malformed_terms'],
	// Contrato §4.1 (C1 y C2): una «source» que no es texto, o que está vacía, deja la condición mal formada; un
	// texto desconocido no desactiva la función.
	'source_numero' => ['«source» que no es texto', array_replace($cloudTerm, ['source' => 1]), 'malformed_terms'],
	'source_vacia' => ['«source» vacía', array_replace($cloudTerm, ['source' => '']), 'malformed_terms'],
	'source_otro_texto' => [
		'«source» con un texto desconocido: no desactiva la función',
		array_replace($cloudTerm, ['source' => 'promocion']),
		'active',
	],
	'condicion_no_objeto' => ['la condición no es un objeto', true, 'malformed_terms'],
];
$edgeContents = [
	'v1-0-cloud-without-terms' => [
		'Licencia 1.0 con «cloud» y sin «feature_terms»: un cliente 1.1 trata las condiciones como vacías, así ' .
		'que ninguna función está activa.',
		true,
		array_replace($subscription, [
			'license_id' => '10000000-0000-4000-8000-000000000111',
			'activation_id' => '30000000-0000-4000-8000-000000000111',
			'features' => ['cloud' => true],
		]),
	],
	'v1-0-with-feature-terms' => [
		'Licencia 1.0 que trae «feature_terms»: en la 1.0 es un campo desconocido y se trata como vacío.',
		true,
		array_replace($subscription, [
			'license_id' => '10000000-0000-4000-8000-000000000112',
			'activation_id' => '30000000-0000-4000-8000-000000000112',
			'features' => ['cloud' => true],
		]) + ['feature_terms' => ['cloud' => $cloudTerm]],
	],
	'cloud-beyond-license' => [
		'La condición de «cloud» dura un mes más que la licencia. Al vencer la licencia, la función tampoco ' .
		'está activa (condición 2).',
		true,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000113',
				'activation_id' => '30000000-0000-4000-8000-000000000113',
			],
			$withCloud($term('addon', '2027-01-16T06:30:00.000000Z', 5)),
		),
	],
	'cloud-terms-without-feature' => [
		'«cloud» está en «feature_terms» pero no en «features». Un esquema no puede detectarlo.',
		true,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000114',
				'activation_id' => '30000000-0000-4000-8000-000000000114',
			],
			['feature_terms' => ['cloud' => $cloudTerm]],
		),
	],
	'cloud-feature-without-terms' => [
		'«cloud» está en «features» pero no en «feature_terms». Un esquema no puede detectarlo.',
		true,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000115',
				'activation_id' => '30000000-0000-4000-8000-000000000115',
			],
			['features' => ['cloud' => true]],
		),
	],
	'malformed-terms' => [
		'Una función por cada forma de condición mal formada, más «cloud» bien formada y una «source» con un ' .
		'texto desconocido. La licencia se acepta; cada función se evalúa por separado.',
		false,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000116',
				'activation_id' => '30000000-0000-4000-8000-000000000116',
			],
			[
				'features' => array_fill_keys(array_keys($malformedTerms), true),
				'feature_terms' => array_map(fn(array $item): mixed => $item[1], $malformedTerms),
			],
		),
	],
	// Contrato §4.1 (C1 y C2, etapa 7): el problema está en la condición de «cloud» misma. Una «source»
	// desconocida no la apaga; una vacía, un campo de más o «grace_days» fuera de rango la dejan inactiva, y la
	// licencia se acepta igual. El verificador de v1.0.0 también las acepta.
	'cloud-source-unknown' => [
		'«cloud» con una «source» que el cliente no conoce: la función se evalúa igual y está activa.',
		true,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000117',
				'activation_id' => '30000000-0000-4000-8000-000000000117',
			],
			$withCloud(array_replace($cloudTerm, ['source' => 'promocion'])),
		),
	],
	'cloud-source-empty' => [
		'«cloud» con «source» vacía: la condición está mal formada, la función queda inactiva y la licencia se acepta.',
		false,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000118',
				'activation_id' => '30000000-0000-4000-8000-000000000118',
			],
			$withCloud(array_replace($cloudTerm, ['source' => ''])),
		),
	],
	'cloud-terms-extra-field' => [
		'«cloud» con un campo de más en su condición: la condición está mal formada, la función queda inactiva y la ' .
		'licencia se acepta.',
		false,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000119',
				'activation_id' => '30000000-0000-4000-8000-000000000119',
			],
			$withCloud($cloudTerm + ['price' => '300.00']),
		),
	],
	'cloud-grace-out-of-range' => [
		'«cloud» con «grace_days» de 31, fuera de 0 a 30: la condición está mal formada, la función queda inactiva y ' .
		'la licencia se acepta.',
		false,
		array_replace(
			$version11,
			[
				'license_id' => '10000000-0000-4000-8000-000000000120',
				'activation_id' => '30000000-0000-4000-8000-000000000120',
			],
			$withCloud(array_replace($cloudTerm, ['grace_days' => 31])),
		),
	],
];

$licenseEntry = fn(string $name, array $content): array => [
	'name' => $name,
	'kid' => $kid,
	'installation' => $installationOf[$content['server_id']],
	'content' => $content,
] + jws($kid, $signingKeys[$kid], $content);
$featureLicenses = [];
foreach ($featureContents as $name => $content) {
	$featureLicenses[$name] = $licenseEntry($name, $content);
}
$edgeLicenses = [];
foreach ($edgeContents as $name => [$description, $schemaValid, $content]) {
	// El nombre primero, después su descripción y si cumple el esquema, y luego lo mismo que las demás.
	$edgeLicenses[$name] = array_merge(
		['name' => $name, 'description' => $description, 'schema_valid' => $schemaValid],
		$licenseEntry($name, $content),
	);
}

// Contenidos que se rechazan por completo: los mismos motivos de la 1.0 aplicados a las funciones.
$cloudByPlan = $featureContents['cloud-by-plan'];
$withoutTerms = $cloudByPlan;
unset($withoutTerms['feature_terms']);
$featureNegative = [
	[
		'name' => 'feature-value-false',
		'description' => '«features.cloud» vale false: tipo incorrecto, como en la 1.0.',
		'jws' => $signed(array_replace($cloudByPlan, ['features' => ['cloud' => false]])),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'feature-value-text',
		'description' => '«features.cloud» vale "true", como texto.',
		'jws' => $signed(array_replace($cloudByPlan, ['features' => ['cloud' => 'true']])),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'v1-1-without-feature-terms',
		'description' => 'Licencia 1.1 sin «feature_terms»: desde la 1.1 es obligatorio.',
		'jws' => $signed($withoutTerms),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'v1-2-without-feature-terms',
		'description' => 'Una versión posterior (1.2) sin «feature_terms»: también es obligatorio.',
		'jws' => $signed(array_replace($withoutTerms, ['schema_version' => '1.2'])),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'feature-terms-is-a-list',
		'description' => '«feature_terms» llega como lista vacía en lugar de objeto.',
		'jws' => $signed(array_replace($featureContents['without-features'], ['feature_terms' => []])),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
	[
		'name' => 'feature-terms-is-null',
		'description' => '«feature_terms» vacío (null) en lugar de objeto.',
		'jws' => $signed(array_replace($featureContents['without-features'], ['feature_terms' => null])),
		'verifier' => $testA,
		'expected_error' => 'invalid_content',
		'schema_valid' => false,
	],
];

// Evaluación de una función en un instante exacto (§4.1). «expected_reason» dice qué condición decide:
// active (antes de «until»), grace (en su tolerancia), license_revoked (1), license_expired (2),
// not_in_features, without_terms o malformed_terms (3) y expired (4). Las dos primeras son «activa».
$evaluation = fn(string $name, string $license, string $feature, string $now, string $reason): array => [
	'name' => $name,
	'license' => $license,
	'feature' => $feature,
	'now' => $now,
	'expected_active' => in_array($reason, ['active', 'grace'], true),
	'expected_reason' => $reason,
];
$featureCases = [
	// Por plan: hasta el 16 de diciembre a las 06:30 UTC, con 5 días de tolerancia, igual que la licencia.
	$evaluation(
		'por plan, un microsegundo antes de su «until»',
		'cloud-by-plan',
		'cloud',
		'2026-12-16T06:29:59.999999Z',
		'active',
	),
	$evaluation(
		'por plan, en su «until» empieza su tolerancia',
		'cloud-by-plan',
		'cloud',
		'2026-12-16T06:30:00.000000Z',
		'grace',
	),
	$evaluation(
		'por plan, un microsegundo antes de agotar su tolerancia',
		'cloud-by-plan',
		'cloud',
		'2026-12-21T06:29:59.999999Z',
		'grace',
	),
	// La licencia y la función vencen en el mismo instante: decide la condición 2.
	$evaluation(
		'por plan, al vencer la licencia',
		'cloud-by-plan',
		'cloud',
		'2026-12-21T06:30:00.000000Z',
		'license_expired',
	),
	// Agregado en una suscripción vigente hasta febrero: la función vence sola, en el borde exacto.
	$evaluation(
		'agregado en suscripción, un microsegundo antes de su corte',
		'cloud-addon-subscription',
		'cloud',
		'2026-12-16T06:29:59.999999Z',
		'active',
	),
	$evaluation(
		'agregado en suscripción, en su tolerancia',
		'cloud-addon-subscription',
		'cloud',
		'2026-12-16T06:30:00.000000Z',
		'grace',
	),
	$evaluation(
		'agregado en suscripción, un microsegundo antes de until + 5 días',
		'cloud-addon-subscription',
		'cloud',
		'2026-12-21T06:29:59.999999Z',
		'grace',
	),
	$evaluation(
		'agregado en suscripción, justo en until + 5 días: vencida',
		'cloud-addon-subscription',
		'cloud',
		'2026-12-21T06:30:00.000000Z',
		'expired',
	),
	// Agregado en una perpetua, que no vence.
	$evaluation(
		'agregado en perpetua, vigente',
		'cloud-addon-perpetual',
		'cloud',
		'2026-12-31T18:00:00.000000Z',
		'active',
	),
	$evaluation(
		'agregado en perpetua, un microsegundo antes de until + 5 días',
		'cloud-addon-perpetual',
		'cloud',
		'2027-01-06T17:59:59.999999Z',
		'grace',
	),
	$evaluation(
		'agregado en perpetua, justo en until + 5 días: vencida',
		'cloud-addon-perpetual',
		'cloud',
		'2027-01-06T18:00:00.000000Z',
		'expired',
	),
	$evaluation('sin funciones', 'without-features', 'cloud', '2026-11-20T00:00:00.000000Z', 'not_in_features'),
	$evaluation(
		'renovada con el agregado en su tolerancia',
		'cloud-in-grace',
		'cloud',
		'2026-12-18T18:00:00.000000Z',
		'grace',
	),
	$evaluation('renovada con el agregado vencido', 'cloud-expired', 'cloud', '2027-01-10T18:00:00.000000Z', 'expired'),
	$evaluation(
		'una función desconocida no cambia «cloud»',
		'unknown-feature',
		'cloud',
		'2026-11-20T00:00:00.000000Z',
		'active',
	),
	$evaluation(
		'licencia revocada con «cloud» vigente',
		'cloud-closing-deactivated',
		'cloud',
		'2026-11-21T00:00:00.000000Z',
		'license_revoked',
	),
	// Contenidos que el servidor nunca firma.
	$evaluation(
		'licencia 1.0 con «cloud» y sin condiciones',
		'v1-0-cloud-without-terms',
		'cloud',
		'2026-11-20T00:00:00.000000Z',
		'without_terms',
	),
	$evaluation(
		'licencia 1.0 que trae «feature_terms»',
		'v1-0-with-feature-terms',
		'cloud',
		'2026-11-20T00:00:00.000000Z',
		'without_terms',
	),
	$evaluation(
		'licencia en su tolerancia con «cloud» vigente',
		'cloud-beyond-license',
		'cloud',
		'2026-12-21T06:29:59.999999Z',
		'active',
	),
	$evaluation(
		'licencia vencida con «cloud» vigente',
		'cloud-beyond-license',
		'cloud',
		'2026-12-21T06:30:00.000000Z',
		'license_expired',
	),
	$evaluation(
		'«cloud» en «feature_terms» sin pareja en «features»',
		'cloud-terms-without-feature',
		'cloud',
		'2026-11-20T00:00:00.000000Z',
		'not_in_features',
	),
	$evaluation(
		'«cloud» en «features» sin pareja en «feature_terms»',
		'cloud-feature-without-terms',
		'cloud',
		'2026-11-20T00:00:00.000000Z',
		'without_terms',
	),
];
foreach ($malformedTerms as $feature => [$description, , $reason]) {
	$featureCases[] = $evaluation($description, 'malformed-terms', $feature, '2026-11-20T00:00:00.000000Z', $reason);
}
// La condición de «cloud» misma (etapa 7), en el mismo instante, dentro de su until.
foreach (
	[
		'cloud-source-unknown' => ['«cloud» con una «source» desconocida', 'active'],
		'cloud-source-empty' => ['«cloud» con «source» vacía', 'malformed_terms'],
		'cloud-terms-extra-field' => ['«cloud» con un campo de más en su condición', 'malformed_terms'],
		'cloud-grace-out-of-range' => ['«cloud» con «grace_days» fuera de rango', 'malformed_terms'],
	]
	as $license => [$description, $reason]
) {
	$featureCases[] = $evaluation($description, $license, 'cloud', '2026-11-20T00:00:00.000000Z', $reason);
}

// Compatibilidad (§13): el verificador de la etiqueta v1.0.0 acepta todas las licencias de las dos listas
// anteriores, con y sin «cloud», y rechaza por el mismo motivo lo que rechaza el verificador 1.1. Lo
// comprueba tests/Unit/LegacyVerifierCompatibilityTest.php con ese verificador, sacado de la etiqueta.
$legacy = [
	'tag' => 'v1.0.0',
	'verifier' => 'contracts/v1/verify/',
	'accepted_licenses' => [...array_keys($featureLicenses), ...array_keys($edgeLicenses)],
	'rejected_licenses' => [],
];

// ---------------------------------------------------------------------------------------------
// Desbloqueo de hora «.unlock» (secciones 3, 5.6 y 9.3)
// ---------------------------------------------------------------------------------------------

// Para la instalación a y su licencia aceptada más reciente, «cloud-by-plan». Firmado el 30 de noviembre a
// las 18:00 UTC; vale 24 horas.
$unlockContent = [
	'schema_version' => '1.1',
	'product_id' => 'adel_pos',
	'environment' => 'test',
	'unlock_id' => '77777777-7777-4777-8777-777777777701',
	'license_id' => $cloudByPlan['license_id'],
	'activation_id' => $cloudByPlan['activation_id'],
	'server_id' => $installations['a']['server_id'],
	'installation_public_key' => $installations['a']['public_key'],
	'issued_at' => '2026-11-30T18:00:00.000000Z',
	'expires_at' => '2026-12-01T18:00:00.000000Z',
];
$unlocks = [
	'valid' =>
		[
			'name' => 'valid',
			'kid' => $kid,
			'installation' => 'installation-fixture-a',
			'license' => 'cloud-by-plan',
			'content' => $unlockContent,
		] + jws($kid, $signingKeys[$kid], $unlockContent, UNLOCK_TYPE),
];
$validUnlock = $unlocks['valid']['jws'];
$signedUnlock = fn(array $content, string $withKid = 'adelpos-test-fixture-a', ?string $withKey = null): string => jws(
	$withKid,
	$signingKeys[$withKey ?? $withKid],
	$content,
	UNLOCK_TYPE,
)['jws'];
$otherUnlock = fn(string $number, array $changes): string => $signedUnlock(
	array_replace($unlockContent, ['unlock_id' => '77777777-7777-4777-8777-7777777777' . $number], $changes),
);
[$unlockHeader, $unlockSegment, $unlockSignature] = explode('.', $validUnlock);
$badUnlockSignature = sodium_base642bin($unlockSignature, SODIUM_BASE64_VARIANT_URLSAFE_NO_PADDING);
$badUnlockSignature[0] = chr(ord($badUnlockSignature[0]) ^ 1);
$withoutExpiry = $unlockContent;
unset($withoutExpiry['expires_at']);

// La instalación tiene una última hora confiable adelantada (1 de marzo de 2027). «expected_last_trusted_time»
// es la que queda: la «issued_at» del desbloqueo si se acepta, aunque sea menor, o la misma si se rechaza.
// La hora local del equipo debe estar entre issued_at − 10 minutos (incluido) y expires_at (excluido).
// «schema_valid» dice si el contenido cumple el esquema de lo que dice ser: unlock.schema.json, o
// license.schema.json si se presenta como licencia.
$unlockCase = function (
	string $name,
	string $description,
	string $jws,
	string $clock,
	string $expected,
	bool $schemaValid,
	array $changes = [],
): array {
	$trusted = '2027-03-01T00:00:00.000000Z';
	return array_replace(
		[
			'name' => $name,
			'description' => $description,
			'presented_as' => 'unlock',
			'jws' => $jws,
			'verifier' => ['environment' => 'test', 'installation' => 'installation-fixture-a'],
			'latest_license' => 'cloud-by-plan',
			'used_unlock_ids' => [],
			'local_clock' => $clock,
			'last_trusted_time' => $trusted,
			'expected' => $expected,
			'expected_last_trusted_time' => $expected === 'accepted' ? '2026-11-30T18:00:00.000000Z' : $trusted,
			'schema_valid' => $schemaValid,
		],
		$changes,
	);
};
$fiveAfter = '2026-11-30T18:05:00.000000Z';
$unlockCases = [
	$unlockCase(
		'valid',
		'Desbloqueo válido: la última hora confiable pasa a ser «issued_at», aunque sea menor que la guardada.',
		$validUnlock,
		$fiveAfter,
		'accepted',
		true,
	),
	$unlockCase(
		'local-clock-at-issued-at-minus-10-minutes',
		'La hora local está justo 10 minutos antes de «issued_at»: el extremo se incluye.',
		$validUnlock,
		'2026-11-30T17:50:00.000000Z',
		'accepted',
		true,
	),
	$unlockCase(
		'local-clock-before-issued-at-minus-10-minutes',
		'La hora local está un microsegundo antes de issued_at − 10 minutos.',
		$validUnlock,
		'2026-11-30T17:49:59.999999Z',
		'unlock_not_yet_valid',
		true,
	),
	$unlockCase(
		'local-clock-one-microsecond-before-expiry',
		'La hora local está un microsegundo antes de «expires_at».',
		$validUnlock,
		'2026-12-01T17:59:59.999999Z',
		'accepted',
		true,
	),
	$unlockCase(
		'expired',
		'La hora local llegó a «expires_at»: es exclusivo, como todos los vencimientos del contrato.',
		$validUnlock,
		'2026-12-01T18:00:00.000000Z',
		'unlock_expired',
		true,
	),
	$unlockCase(
		'altered-signature',
		'Un bit de la firma cambiado.',
		$unlockHeader . '.' . $unlockSegment . '.' . base64Url($badUnlockSignature),
		$fiveAfter,
		'invalid_signature',
		true,
	),
	$unlockCase(
		'other-installation',
		'Desbloqueo válido presentado en otra computadora: otra identidad y otra llave.',
		$validUnlock,
		$fiveAfter,
		'other_installation',
		true,
		['verifier' => ['environment' => 'test', 'installation' => 'installation-fixture-b']],
	),
	$unlockCase(
		'other-server-id',
		'La llave de la instalación con la identidad de otra computadora.',
		$otherUnlock('02', ['server_id' => $installations['b']['server_id']]),
		$fiveAfter,
		'other_installation',
		true,
	),
	$unlockCase(
		'other-installation-key',
		'La identidad de la instalación con la llave de otra computadora.',
		$otherUnlock('03', ['installation_public_key' => $installations['b']['public_key']]),
		$fiveAfter,
		'other_installation',
		true,
	),
	$unlockCase(
		'other-activation',
		'La misma licencia con otra activación, por ejemplo la anterior a una transferencia.',
		$otherUnlock('04', ['activation_id' => '30000000-0000-4000-8000-000000000199']),
		$fiveAfter,
		'other_activation',
		true,
	),
	$unlockCase(
		'other-license',
		'Otra licencia con la misma activación.',
		$otherUnlock('05', ['license_id' => '10000000-0000-4000-8000-000000000199']),
		$fiveAfter,
		'other_activation',
		true,
	),
	$unlockCase(
		'no-accepted-license',
		'La instalación no ha aceptado ninguna licencia: no hay licencia con qué compararlo.',
		$validUnlock,
		$fiveAfter,
		'other_activation',
		true,
		['latest_license' => null],
	),
	$unlockCase(
		'reused-unlock-id',
		'El mismo «unlock_id» ya se usó en esta instalación.',
		$validUnlock,
		$fiveAfter,
		'unlock_reused',
		true,
		['used_unlock_ids' => [$unlockContent['unlock_id']]],
	),
	$unlockCase(
		'test-unlock-on-production-installation',
		'Un desbloqueo de prueba presentado a una instalación de producción.',
		$validUnlock,
		$fiveAfter,
		'unknown_kid',
		true,
		['verifier' => ['environment' => 'production', 'installation' => 'installation-fixture-a']],
	),
	$unlockCase(
		'environment-does-not-match-kid',
		'El contenido dice «production» y lo firma una llave de pruebas.',
		$otherUnlock('06', ['environment' => 'production']),
		$fiveAfter,
		'environment_mismatch',
		true,
	),
	$unlockCase(
		'other-product',
		'Desbloqueo bien firmado de otro producto.',
		$otherUnlock('07', ['product_id' => 'otro_producto']),
		$fiveAfter,
		'other_product',
		false,
	),
	$unlockCase(
		'extra-field',
		'Sobra un campo: el contenido de un desbloqueo es exacto.',
		$otherUnlock('08', ['reason' => 'Equipo con la fecha adelantada']),
		$fiveAfter,
		'invalid_content',
		false,
	),
	$unlockCase(
		'missing-field',
		'Falta «expires_at».',
		$signedUnlock(array_replace($withoutExpiry, ['unlock_id' => '77777777-7777-4777-8777-777777777709'])),
		$fiveAfter,
		'invalid_content',
		false,
	),
	$unlockCase(
		'local-time-with-offset',
		'«issued_at» con desfase horario en lugar de UTC terminado en «Z».',
		$otherUnlock('10', ['issued_at' => '2026-11-30T12:00:00.000000-06:00']),
		$fiveAfter,
		'invalid_content',
		false,
	),
	$unlockCase(
		'schema-version-1-0',
		'«schema_version» 1.0: el desbloqueo existe desde la 1.1 y su contenido es exacto.',
		$otherUnlock('11', ['schema_version' => '1.0']),
		$fiveAfter,
		'invalid_content',
		false,
	),
	$unlockCase(
		'schema-version-2',
		'«schema_version» 2.0: incompatible, como en una licencia.',
		$otherUnlock('12', ['schema_version' => '2.0']),
		$fiveAfter,
		'incompatible_schema',
		false,
	),
	// El «typ» cruzado, en los dos sentidos (§3).
	$unlockCase(
		'license-presented-as-unlock',
		'Una licencia válida de la instalación presentada como desbloqueo.',
		$featureLicenses['cloud-by-plan']['jws'],
		$fiveAfter,
		'invalid_header',
		false,
	),
	$unlockCase(
		'unlock-presented-as-license',
		'Un desbloqueo válido presentado como licencia.',
		$validUnlock,
		$fiveAfter,
		'invalid_header',
		false,
		[
			'presented_as' => 'license',
			'latest_license' => null,
			'local_clock' => null,
			'last_trusted_time' => null,
			'expected_last_trusted_time' => null,
		],
	),
];
// El verificador de v1.0.0 tampoco acepta un valor de «features» distinto de true, ni un desbloqueo como licencia.
$negativeByName = array_column($featureNegative, null, 'name');
$unlockCaseByName = array_column($unlockCases, null, 'name');
$legacy['rejected_licenses'] = [
	[
		'name' => 'feature-value-false',
		'jws' => $negativeByName['feature-value-false']['jws'],
		'expected_error' => 'invalid_content',
	],
	[
		'name' => 'feature-value-text',
		'jws' => $negativeByName['feature-value-text']['jws'],
		'expected_error' => 'invalid_content',
	],
	[
		'name' => 'unlock-presented-as-license',
		'jws' => $unlockCaseByName['unlock-presented-as-license']['jws'],
		'expected_error' => 'invalid_header',
	],
];

// ---------------------------------------------------------------------------------------------
// Reintentos (sección 8.7): el mismo «request_id» con otro desafío responde 409 REQUEST_CONFLICT
// ---------------------------------------------------------------------------------------------

// El servidor compara el contenido con el guardado antes de verificar la prueba: no la verifica ni consume
// el desafío nuevo. Los desafíos los crea el servidor al azar, así que el caso no se puede repetir tal cual
// contra un servidor real: documenta los pasos y el resultado esperado. Las cuatro pruebas son válidas.
$conflictChallenge = fn(int $number, string $serverTime, string $expires): array => [
	'challenge_id' => '55555555-5555-4555-8555-55555555556' . $number,
	'nonce' => base64Url(hash('sha256', 'ADELPOS LICENSE PUBLIC TEST NONCE conflict ' . $number, true)),
	'expires_at' => $expires,
	'server_time' => $serverTime,
];
$firstChallenge = $conflictChallenge(1, '2026-11-16T06:30:00.000000Z', '2026-11-16T06:35:00.000000Z');
$secondChallenge = $conflictChallenge(2, '2026-11-16T06:31:00.000000Z', '2026-11-16T06:36:00.000000Z');
$conflictStep = function (
	string $description,
	array $challenge,
	string $requestId,
	int $status,
	?array $error,
	?int $sameAs,
) use ($installations): array {
	$request = [
		'request_id' => $requestId,
		'product_id' => 'adel_pos',
		'license_key' => 'K7M-9R3X-6TVP-8CHD',
		'server_id' => $installations['a']['server_id'],
		'installation_public_key' => $installations['a']['public_key'],
		'challenge_id' => $challenge['challenge_id'],
		'proof' => '',
		'app_version' => '0.12.0',
	];
	$message = implode("\n", [
		PROOF_PREFIX,
		'activate',
		$challenge['challenge_id'],
		$challenge['nonce'],
		'adel_pos',
		$request['server_id'],
		'-',
	]);
	$request['proof'] = sign($installations['a'], $message);
	return [
		'description' => $description,
		'challenge' => $challenge,
		'proof_message' => $message,
		'request' => $request,
		'request_json' => jsonText($request),
		'expected_status' => $status,
		'expected_error' => $error,
		'expected_same_response_as_step' => $sameAs,
	];
};
$requestConflicts = [
	[
		'name' => 'same-request-id-other-challenge',
		'description' =>
			'Dos peticiones de activate con el mismo request_id, desafíos distintos y pruebas válidas. La segunda ' .
			'recibe 409 REQUEST_CONFLICT sin verificar su prueba y sin consumir su desafío. «message» es ' .
			'informativo y no se compara. Los pasos se numeran desde 0.',
		'path' => '/v1/activations',
		'action' => 'activate',
		'installation' => 'installation-fixture-a',
		'steps' => [
			$conflictStep(
				'Primera petición con el desafío 1: activa y guarda la respuesta.',
				$firstChallenge,
				'44444444-4444-4444-8444-444444444451',
				200,
				null,
				null,
			),
			$conflictStep(
				'El mismo request_id con el desafío 2, bien firmado: otro contenido. 409 REQUEST_CONFLICT; el desafío 2 ' .
					'sigue sin usar.',
				$secondChallenge,
				'44444444-4444-4444-8444-444444444451',
				409,
				[
					'code' => 'REQUEST_CONFLICT',
					'request_id' => '44444444-4444-4444-8444-444444444451',
					'details' => new stdClass(),
				],
				null,
			),
			$conflictStep(
				'Reintento idéntico a la primera petición: la misma respuesta guardada, byte por byte.',
				$firstChallenge,
				'44444444-4444-4444-8444-444444444451',
				200,
				null,
				0,
			),
			$conflictStep(
				'Para usar el desafío 2, AD-EL POS genera un request_id nuevo: el desafío sigue disponible y la misma ' .
					'instalación recibe su revisión vigente.',
				$secondChallenge,
				'44444444-4444-4444-8444-444444444452',
				200,
				null,
				null,
			),
		],
	],
];

// ---------------------------------------------------------------------------------------------
// Cobros de ADEL POS Cloud (secciones 5.1 y 11.5). Los calcula solo el servidor: cada resultado está
// calculado a mano, como las fechas y las bonificaciones.
//
//   Suscripción: los cortes son los de la licencia (su día ancla y su hora local, cada mes).
//     Primer pago: c = primer corte cuya fecha local es posterior a la del pago; c0 = c − 1 mes;
//     días_restantes = de la fecha del pago (incluida) a la de c (excluida); días_periodo = de c0 a c;
//     monto = precio × días_restantes ÷ días_periodo, al centavo con la mitad hacia arriba; until = c.
//   Perpetua: primer pago por el mes completo; el ancla es el instante del pago; until = pago + 1 mes.
//   Pagos siguientes: límite = until + 5 × 24 h, exclusivo. Antes del límite, until + 1 mes con el ancla, por
//     el precio completo, desde el until anterior. Desde el límite: en suscripción, otra vez proporcional;
//     en perpetua, ancla nueva en el pago y until = pago + 1 mes.
//   Tope: en suscripción, un until posterior a «expires_at» de la licencia se rechaza; igual sí se permite.
//
// En un pago rechazado, los demás campos son el cálculo que lo hizo rechazar.
// Monterrey va en UTC-6 todo el año. Nueva York cambia al horario de verano el 14 de marzo de 2027 a las
// 02:00 (07:00 UTC, las 02:30 no existen) y vuelve el 7 de noviembre de 2027 a las 02:00 (06:00 UTC, la hora
// de 01:00 a 02:00 se repite).
// ---------------------------------------------------------------------------------------------

$newYork = 'America/New_York';
$subscriptionAnchor = fn(string $expires, int $day, string $time): array => [
	'license_type' => 'subscription',
	'expires_at' => $expires,
	'anchor_day' => $day,
	'anchor_local_time' => $time,
];
$perpetualLicense = ['license_type' => 'perpetual'];
$addonState = fn(string $until, int $day, string $time): array => [
	'until' => $until,
	'anchor_day' => $day,
	'anchor_local_time' => $time,
];
$cloudCharge = fn(
	string $name,
	string $description,
	string $zone,
	?string $price,
	array $license,
	?array $addon,
	string $paid,
	array $expected,
): array => [
	'name' => $name,
	'description' => $description,
	'time_zone' => $zone,
	'monthly_price' => $price,
	'license' => $license,
	'addon' => $addon,
	'paid_at' => $paid,
	'expected' => $expected,
];
// $days es [días_restantes, días_periodo] si el cobro es proporcional, o null si no.
$quote = fn(
	string $result,
	string $kind,
	?array $days,
	?string $amount,
	string $from,
	string $until,
	int $day,
	string $time,
): array => [
	'result' => $result,
	'reason' => $result === 'refused' ? 'exceeds_license_period' : null,
	'kind' => $kind,
	'prorated' => $days !== null,
	'days_remaining' => $days[0] ?? null,
	'days_period' => $days[1] ?? null,
	'amount' => $amount,
	'covers_from' => $from,
	'until' => $until,
	'anchor_day' => $day,
	'anchor_local_time' => $time,
];
// Licencias con cortes el 16 a las 10:00 de Monterrey (16:00 UTC).
$annual16 = $subscriptionAnchor('2027-11-16T16:00:00.000000Z', 16, $ten);
$leap16 = $subscriptionAnchor('2028-11-16T16:00:00.000000Z', 16, $ten);
$quarterly16 = $subscriptionAnchor('2027-02-16T16:00:00.000000Z', 16, $ten);
// Cortes el 31 a las 10:00 de Monterrey: 31 de enero, 28 de febrero, 31 de marzo…
$annual31 = $subscriptionAnchor('2028-01-31T16:00:00.000000Z', 31, $ten);
// Cortes el 14 a las 02:30 de Nueva York.
$newYork14 = $subscriptionAnchor('2027-11-14T07:30:00.000000Z', 14, '02:30:00.000000');
$noon = '12:00:00.000000';
$cloudCharges = [
	// Primer pago en suscripción, proporcional.
	$cloudCharge(
		'primer pago en suscripción, periodo de 30 días',
		'El ejemplo de §11.5. c = 16 de diciembre; c0 = 16 de noviembre: 30 días. Del 1 al 16 de diciembre: 15 ' .
			'días. 300.00 × 15 ÷ 30 = 150.00.',
		$monterrey,
		'300.00',
		$annual16,
		null,
		'2026-12-01T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[15, 30],
			'150.00',
			'2026-12-01T18:00:00.000000Z',
			'2026-12-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'primer pago en suscripción, periodo de 28 días',
		'c = 16 de marzo de 2027; c0 = 16 de febrero: 28 días. Del 3 al 16 de marzo: 13 días. 300.00 × 13 ÷ 28 ' .
			'= 139.2857… → 139.29.',
		$monterrey,
		'300.00',
		$annual16,
		null,
		'2027-03-03T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[13, 28],
			'139.29',
			'2027-03-03T18:00:00.000000Z',
			'2027-03-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'primer pago en suscripción, periodo de 29 días',
		'Año bisiesto. c = 16 de marzo de 2028; c0 = 16 de febrero: 29 días. Del 20 de febrero al 16 de marzo: 25 ' .
			'días. 300.00 × 25 ÷ 29 = 258.6206… → 258.62.',
		$monterrey,
		'300.00',
		$leap16,
		null,
		'2028-02-20T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[25, 29],
			'258.62',
			'2028-02-20T18:00:00.000000Z',
			'2028-03-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'primer pago en suscripción, periodo de 31 días',
		'c = 16 de enero de 2027; c0 = 16 de diciembre: 31 días. Del 31 de diciembre al 16 de enero: 16 días. ' .
			'300.00 × 16 ÷ 31 = 154.8387… → 154.84.',
		$monterrey,
		'300.00',
		$annual16,
		null,
		'2026-12-31T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[16, 31],
			'154.84',
			'2026-12-31T18:00:00.000000Z',
			'2027-01-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'pago el mismo día del corte, después de su hora',
		'Pagar el día del corte cubre el periodo completo: la fecha del 16 de diciembre no es posterior a la del ' .
			'pago, así que c = 16 de enero. 31 de 31 días: 300.00.',
		$monterrey,
		'300.00',
		$annual16,
		null,
		'2026-12-16T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[31, 31],
			'300.00',
			'2026-12-16T18:00:00.000000Z',
			'2027-01-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'pago el mismo día del corte, antes de su hora',
		'A las 08:00 del 16 de diciembre, antes del corte de las 10:00: se comparan fechas, no instantes, y c = ' .
			'16 de enero. 31 de 31 días: 300.00.',
		$monterrey,
		'300.00',
		$annual16,
		null,
		'2026-12-16T14:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[31, 31],
			'300.00',
			'2026-12-16T14:00:00.000000Z',
			'2027-01-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'pago el día anterior al corte',
		'c = 16 de diciembre; c0 = 16 de noviembre: 30 días. Del 15 al 16 de diciembre: 1 día. 300.00 × 1 ÷ 30 ' .
			'= 10.00.',
		$monterrey,
		'300.00',
		$annual16,
		null,
		'2026-12-15T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[1, 30],
			'10.00',
			'2026-12-15T18:00:00.000000Z',
			'2026-12-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'precio vacío',
		'El mismo cálculo del primer caso sin precio del agregado: no hay monto sugerido.',
		$monterrey,
		null,
		$annual16,
		null,
		'2026-12-01T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[15, 30],
			null,
			'2026-12-01T18:00:00.000000Z',
			'2026-12-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	// Pagos siguientes en suscripción. El agregado vale hasta el 16 de diciembre a las 10:00; el límite de su
	// tolerancia es el 21 de diciembre a las 10:00 (16:00 UTC), exclusivo.
	$cloudCharge(
		'pago siguiente en suscripción, antes del corte',
		'Antes del límite: un mes más con el ancla de la licencia, por el precio completo, desde el until anterior.',
		$monterrey,
		'300.00',
		$annual16,
		$addonState('2026-12-16T16:00:00.000000Z', 16, $ten),
		'2026-12-14T18:00:00.000000Z',
		$quote(
			'charged',
			'next',
			null,
			'300.00',
			'2026-12-16T16:00:00.000000Z',
			'2027-01-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'pago siguiente en suscripción, un microsegundo antes del límite',
		'Todavía dentro de la tolerancia: cuenta como pago en tiempo.',
		$monterrey,
		'300.00',
		$annual16,
		$addonState('2026-12-16T16:00:00.000000Z', 16, $ten),
		'2026-12-21T15:59:59.999999Z',
		$quote(
			'charged',
			'next',
			null,
			'300.00',
			'2026-12-16T16:00:00.000000Z',
			'2027-01-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'pago siguiente en suscripción, justo en el límite: fuera de tolerancia',
		'El límite es exclusivo: se cobra otra vez proporcional, con los cortes de la licencia. c = 16 de enero; ' .
			'c0 = 16 de diciembre: 31 días. Del 21 de diciembre al 16 de enero: 26 días. 300.00 × 26 ÷ 31 = ' .
			'251.6129… → 251.61.',
		$monterrey,
		'300.00',
		$annual16,
		$addonState('2026-12-16T16:00:00.000000Z', 16, $ten),
		'2026-12-21T16:00:00.000000Z',
		$quote(
			'charged',
			'late',
			[26, 31],
			'251.61',
			'2026-12-21T16:00:00.000000Z',
			'2027-01-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	// Perpetua: el ancla es el primer pago, el 1 de diciembre a las 12:00 de Monterrey.
	$cloudCharge(
		'primer pago en perpetua',
		'Mes completo. El ancla es el instante del pago: día 1 a las 12:00. until = 1 de enero a las 12:00.',
		$monterrey,
		'300.00',
		$perpetualLicense,
		null,
		'2026-12-01T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			null,
			'300.00',
			'2026-12-01T18:00:00.000000Z',
			'2027-01-01T18:00:00.000000Z',
			1,
			$noon,
		),
	),
	$cloudCharge(
		'pago siguiente en perpetua, dentro de la tolerancia',
		'Vence el 1 de enero; límite el 6 de enero a las 12:00. El 4 de enero es pago en tiempo: un mes más con ' .
			'el ancla del agregado.',
		$monterrey,
		'300.00',
		$perpetualLicense,
		$addonState('2027-01-01T18:00:00.000000Z', 1, $noon),
		'2027-01-04T18:00:00.000000Z',
		$quote(
			'charged',
			'next',
			null,
			'300.00',
			'2027-01-01T18:00:00.000000Z',
			'2027-02-01T18:00:00.000000Z',
			1,
			$noon,
		),
	),
	$cloudCharge(
		'pago siguiente en perpetua, fuera de tolerancia',
		'El 10 de enero a las 14:00 ya pasó el límite: el ancla nueva es el pago (día 10 a las 14:00) y until = ' .
			'10 de febrero a las 14:00, por el precio completo.',
		$monterrey,
		'300.00',
		$perpetualLicense,
		$addonState('2027-01-01T18:00:00.000000Z', 1, $noon),
		'2027-01-10T20:00:00.000000Z',
		$quote(
			'charged',
			'late',
			null,
			'300.00',
			'2027-01-10T20:00:00.000000Z',
			'2027-02-10T20:00:00.000000Z',
			10,
			'14:00:00.000000',
		),
	),
	// Tope de «expires_at»: la licencia trimestral vence el 16 de febrero de 2027 a las 10:00.
	$cloudCharge(
		'tope: el primer corte coincide con el vencimiento de la licencia',
		'c = 16 de febrero, igual a «expires_at»: se permite. c0 = 16 de enero: 31 días. Del 1 al 16 de febrero: ' .
			'15 días. 300.00 × 15 ÷ 31 = 145.1612… → 145.16.',
		$monterrey,
		'300.00',
		$quarterly16,
		null,
		'2027-02-01T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[15, 31],
			'145.16',
			'2027-02-01T18:00:00.000000Z',
			'2027-02-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'tope: el pago siguiente llega justo al vencimiento de la licencia',
		'De 16 de enero a 16 de febrero, igual a «expires_at»: se permite.',
		$monterrey,
		'300.00',
		$quarterly16,
		$addonState('2027-01-16T16:00:00.000000Z', 16, $ten),
		'2027-01-14T18:00:00.000000Z',
		$quote(
			'charged',
			'next',
			null,
			'300.00',
			'2027-01-16T16:00:00.000000Z',
			'2027-02-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'tope: el primer corte pasaría del vencimiento de la licencia',
		'Se paga el 16 de febrero a las 08:00, el día del corte: c = 16 de marzo, después de «expires_at». No se ' .
			'registra; primero hay que renovar la licencia.',
		$monterrey,
		'300.00',
		$quarterly16,
		null,
		'2027-02-16T14:00:00.000000Z',
		$quote(
			'refused',
			'first',
			[28, 28],
			'300.00',
			'2027-02-16T14:00:00.000000Z',
			'2027-03-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	$cloudCharge(
		'tope: el pago siguiente pasaría del vencimiento de la licencia',
		'El agregado ya llega al 16 de febrero: un mes más sería el 16 de marzo, después de «expires_at». No se ' .
			'registra.',
		$monterrey,
		'300.00',
		$quarterly16,
		$addonState('2027-02-16T16:00:00.000000Z', 16, $ten),
		'2027-02-10T18:00:00.000000Z',
		$quote(
			'refused',
			'next',
			null,
			'300.00',
			'2027-02-16T16:00:00.000000Z',
			'2027-03-16T16:00:00.000000Z',
			16,
			$ten,
		),
	),
	// Día ancla 31.
	$cloudCharge(
		'día ancla 31 en suscripción, primer pago en febrero',
		'Cortes el 31: en febrero de 2027, el 28. c = 28 de febrero; c0 = 31 de enero: 28 días. Del 10 al 28 de ' .
			'febrero: 18 días. 300.00 × 18 ÷ 28 = 192.8571… → 192.86.',
		$monterrey,
		'300.00',
		$annual31,
		null,
		'2027-02-10T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[18, 28],
			'192.86',
			'2027-02-10T18:00:00.000000Z',
			'2027-02-28T16:00:00.000000Z',
			31,
			$ten,
		),
	),
	$cloudCharge(
		'día ancla 31 en suscripción, pago siguiente vuelve al 31',
		'El ancla no se recorre: del 28 de febrero al 31 de marzo.',
		$monterrey,
		'300.00',
		$annual31,
		$addonState('2027-02-28T16:00:00.000000Z', 31, $ten),
		'2027-02-25T18:00:00.000000Z',
		$quote(
			'charged',
			'next',
			null,
			'300.00',
			'2027-02-28T16:00:00.000000Z',
			'2027-03-31T16:00:00.000000Z',
			31,
			$ten,
		),
	),
	$cloudCharge(
		'día ancla 31 en perpetua, primer pago',
		'Pago el 31 de enero a las 12:00: el ancla es el día 31 y until = 28 de febrero, el último día del mes.',
		$monterrey,
		'300.00',
		$perpetualLicense,
		null,
		'2027-01-31T18:00:00.000000Z',
		$quote(
			'charged',
			'first',
			null,
			'300.00',
			'2027-01-31T18:00:00.000000Z',
			'2027-02-28T18:00:00.000000Z',
			31,
			$noon,
		),
	),
	$cloudCharge(
		'día ancla 31 en perpetua, pago siguiente vuelve al 31',
		'Pago en tiempo el 26 de febrero: del 28 de febrero al 31 de marzo.',
		$monterrey,
		'300.00',
		$perpetualLicense,
		$addonState('2027-02-28T18:00:00.000000Z', 31, $noon),
		'2027-02-26T18:00:00.000000Z',
		$quote(
			'charged',
			'next',
			null,
			'300.00',
			'2027-02-28T18:00:00.000000Z',
			'2027-03-31T18:00:00.000000Z',
			31,
			$noon,
		),
	),
	// Cambios de horario en la zona del cliente.
	$cloudCharge(
		'cambio de horario: el corte cae en una hora que no existe',
		'Cortes el 14 a las 02:30 de Nueva York. El 14 de marzo de 2027 las 02:30 no existen: el corte es el ' .
			'primer instante después del salto, las 03:00 EDT (07:00 UTC). c0 = 14 de febrero: 28 días. Del 1 al 14 ' .
			'de marzo: 13 días. 250.00 × 13 ÷ 28 = 116.0714… → 116.07.',
		$newYork,
		'250.00',
		$newYork14,
		null,
		'2027-03-01T17:00:00.000000Z',
		$quote(
			'charged',
			'first',
			[13, 28],
			'116.07',
			'2027-03-01T17:00:00.000000Z',
			'2027-03-14T07:00:00.000000Z',
			14,
			'02:30:00.000000',
		),
	),
	$cloudCharge(
		'cambio de horario: el pago siguiente conserva la hora ancla',
		'El corte de marzo cayó a las 03:00, pero el ancla sigue siendo las 02:30: el de abril es el 14 a las ' .
			'02:30 EDT (06:30 UTC).',
		$newYork,
		'250.00',
		$newYork14,
		$addonState('2027-03-14T07:00:00.000000Z', 14, '02:30:00.000000'),
		'2027-03-15T16:00:00.000000Z',
		$quote(
			'charged',
			'next',
			null,
			'250.00',
			'2027-03-14T07:00:00.000000Z',
			'2027-04-14T06:30:00.000000Z',
			14,
			'02:30:00.000000',
		),
	),
	$cloudCharge(
		'cambio de horario: el corte cae en una hora repetida',
		'Primer pago de una perpetua el 7 de octubre de 2027 a la 01:30 EDT: el 7 de noviembre la 01:30 se repite ' .
			'y se usa la primera, en EDT (05:30 UTC).',
		$newYork,
		'250.00',
		$perpetualLicense,
		null,
		'2027-10-07T05:30:00.000000Z',
		$quote(
			'charged',
			'first',
			null,
			'250.00',
			'2027-10-07T05:30:00.000000Z',
			'2027-11-07T05:30:00.000000Z',
			7,
			'01:30:00.000000',
		),
	),
];

// ---------------------------------------------------------------------------------------------
// Archivos
// ---------------------------------------------------------------------------------------------

$publicKeys = [];
foreach ($signingKeys as $name => $key) {
	$publicKeys[] = [
		// «name» es el nombre público del que sale la semilla: sha256(prefijo + name).
		'name' => $name,
		'kid' => $name,
		'environment' => $key['environment'],
		'seed_hex' => $key['seed_hex'],
		'public_key' => $key['public_key'],
	];
}
$publicInstallations = [];
foreach ($installations as $name => $installation) {
	$publicInstallations[] = [
		'name' => 'installation-fixture-' . $name,
		'server_id' => $installation['server_id'],
		'seed_hex' => $installation['seed_hex'],
		'public_key' => $installation['public_key'],
	];
}
$vectors = [
	'fixture_version' => '1.1',
	'contract' => 'Contrato de licencias de AD-EL POS V1.1',
	'warning' => 'SOLO PARA PRUEBAS. Las llaves son públicas: nunca se debe confiar en ellas en producción.',
	'signing_keys' => $publicKeys,
	'installations' => $publicInstallations,
	'licenses' => array_values($licenses),
	'negative_licenses' => $negative,
	'revision_cases' => $revisionCases,
	'dates' => $dates,
	'credits' => $credits,
	'temporal_states' => $temporalStates,
	'proofs' => $proofs,
	'offline_requests' => $requests,
	// Nuevos en la V1.1.
	'feature_licenses' => array_values($featureLicenses),
	'feature_edge_licenses' => array_values($edgeLicenses),
	'feature_negative_licenses' => $featureNegative,
	'feature_cases' => $featureCases,
	'legacy_compatibility' => $legacy,
	'unlocks' => array_values($unlocks),
	'unlock_cases' => $unlockCases,
	'request_conflicts' => $requestConflicts,
	'cloud_charges' => $cloudCharges,
];

$directory = __DIR__ . '/fixtures';
$allLicenses = [...array_values($licenses), ...array_values($featureLicenses), ...array_values($edgeLicenses)];
foreach ($allLicenses as $license) {
	writeFixture($directory . '/licenses/' . $license['name'] . '.lic', $license['jws']);
}
foreach ($requests as $request) {
	writeFixture($directory . '/requests/' . $request['action'] . '.licreq', $request['envelope_json']);
}
foreach ($unlocks as $unlock) {
	writeFixture($directory . '/unlocks/' . $unlock['name'] . '.unlock', $unlock['jws']);
}
writeFixture(
	$directory . '/vectors.json',
	json_encode($vectors, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR) .
		"\n",
);

// Ningún archivo de una versión anterior debe quedar en la carpeta.
$expected = ['vectors.json'];
foreach ($allLicenses as $license) {
	$expected[] = 'licenses/' . $license['name'] . '.lic';
}
foreach ($requests as $request) {
	$expected[] = 'requests/' . $request['action'] . '.licreq';
}
foreach ($unlocks as $unlock) {
	$expected[] = 'unlocks/' . $unlock['name'] . '.unlock';
}
$found = [];
$files = new RecursiveIteratorIterator(new RecursiveDirectoryIterator($directory, FilesystemIterator::SKIP_DOTS));
foreach ($files as $file) {
	$found[] = substr($file->getPathname(), strlen($directory) + 1);
}
sort($expected);
sort($found);
if ($found !== $expected) {
	throw new RuntimeException(
		'La carpeta de archivos de prueba tiene archivos de más o de menos: ' .
			implode(', ', array_merge(array_diff($found, $expected), array_diff($expected, $found))),
	);
}

printf(
	'%s: %d licencias, %d casos negativos, %d casos de revisión, %d casos de fechas, %d casos de bonificación, ' .
		"%d estados temporales, %d pruebas de posesión y %d solicitudes .licreq.\n",
	in_array('--check', $argv, true) ? 'Comprobado' : 'Generado',
	count($licenses),
	count($negative),
	count($revisionCases),
	array_sum(array_map('count', $dates)),
	count($credits),
	count($temporalStates),
	count($proofs),
	count($requests),
);
printf(
	'%s, de la V1.1: %d licencias con funciones, %d licencias que solo evalúa el cliente, ' .
		'%d casos negativos de funciones, %d evaluaciones de funciones, %d licencias para el verificador v1.0.0, ' .
		'%d desbloqueo válido, %d casos de desbloqueo, %d caso de reintento y %d cobros de ADEL POS Cloud.' .
		"\n",
	in_array('--check', $argv, true) ? 'Comprobado' : 'Generado',
	count($featureLicenses),
	count($edgeLicenses),
	count($featureNegative),
	count($featureCases),
	count($legacy['accepted_licenses']),
	count($unlocks),
	count($unlockCases),
	count($requestConflicts),
	count($cloudCharges),
);
