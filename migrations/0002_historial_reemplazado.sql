-- Migración 0002: el historial reemplazado (contrato 1.0.0-rc.2, sección 11.5).
--
-- ingest.legacy_batches guardaba solo los lotes del historial del sistema anterior que la
-- nube tenía completos. Ahora guarda el estado de CADA lote que la nube conoce de una
-- sucursal:
--
--   - completo o no: completed_at y completed_epoch_id (la época cuya carga inicial lo cerró);
--   - reemplazado o no: replaced_at, replaced_reason y replaced_epoch_id.
--
-- Un lote queda reemplazado por uno de dos motivos:
--
--   - «replaced_by_pos»: el punto de venta lo envió con status «replaced» (o borrado);
--   - «not_in_epoch»: se cerró la carga inicial de una época y su renglón no llegó en ella.
--
-- Las filas legacy_* de un lote reemplazado se conservan en facts.records. Los reportes
-- cuentan solo las filas de los lotes vigentes: los completos y no reemplazados
-- (completed_at IS NOT NULL AND replaced_at IS NULL), que son también los que el estado
-- informa en data.legacy_batches_complete.

-- La época que completó el lote. Se renombra para distinguirla de la que lo reemplazó.
ALTER TABLE ingest.legacy_batches RENAME COLUMN epoch_id TO completed_epoch_id;

-- Un lote se puede conocer antes de estar completo (su carga inicial todavía no se cierra) o
-- sin haberlo estado nunca (llegó ya reemplazado).
ALTER TABLE ingest.legacy_batches ALTER COLUMN completed_epoch_id DROP NOT NULL;

ALTER TABLE ingest.legacy_batches ALTER COLUMN completed_at DROP NOT NULL;

-- Cuándo conoció la nube el lote por primera vez.
ALTER TABLE ingest.legacy_batches ADD COLUMN first_seen_at timestamptz;

-- Cuándo quedó reemplazado, por qué y en qué época. Los tres nulos si no está reemplazado.
ALTER TABLE ingest.legacy_batches ADD COLUMN replaced_at timestamptz;

ALTER TABLE ingest.legacy_batches ADD COLUMN replaced_reason text;

ALTER TABLE ingest.legacy_batches ADD COLUMN replaced_epoch_id uuid REFERENCES ingest.epochs (id);

-- Los lotes que ya existían estaban completos: la nube los conoció, a más tardar, ese día.
UPDATE ingest.legacy_batches SET first_seen_at = completed_at;

ALTER TABLE ingest.legacy_batches ALTER COLUMN first_seen_at SET NOT NULL;

ALTER TABLE ingest.legacy_batches ADD CONSTRAINT legacy_batches_completed_check
    CHECK ((completed_at IS NULL) = (completed_epoch_id IS NULL));

ALTER TABLE ingest.legacy_batches ADD CONSTRAINT legacy_batches_replaced_check
    CHECK (
        (replaced_at IS NULL AND replaced_reason IS NULL AND replaced_epoch_id IS NULL)
        OR (replaced_at IS NOT NULL
            AND replaced_reason IN ('replaced_by_pos', 'not_in_epoch')
            AND replaced_epoch_id IS NOT NULL)
    );

-- Los lotes que la nube ya conocía por su renglón de legacy_import_batches y que no tenían
-- estado: los que llegaron sin que su carga inicial se cerrara, y los que llegaron ya
-- reemplazados. El identificador se revisa antes de convertirlo: un registro borrado se
-- guarda sin validar su contenido.
INSERT INTO ingest.legacy_batches
    (branch_id, legacy_batch_id, account_id, first_seen_at, replaced_at, replaced_reason, replaced_epoch_id)
SELECT r.branch_id,
       r.record_id::uuid,
       r.account_id,
       r.first_seen_at,
       CASE WHEN r.deleted OR r.data->>'status' = 'replaced' THEN r.updated_at END,
       CASE WHEN r.deleted OR r.data->>'status' = 'replaced' THEN 'replaced_by_pos' END,
       CASE WHEN r.deleted OR r.data->>'status' = 'replaced' THEN r.last_epoch_id END
FROM facts.records r
WHERE r.type = 'legacy_import_batches'
  AND r.record_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
ON CONFLICT (branch_id, legacy_batch_id) DO NOTHING;

-- Los lotes que estaban completos y cuyo renglón ya dice «replaced» (o está borrado).
UPDATE ingest.legacy_batches lb
SET replaced_at = r.updated_at,
    replaced_reason = 'replaced_by_pos',
    replaced_epoch_id = r.last_epoch_id
FROM facts.records r
WHERE r.branch_id = lb.branch_id
  AND r.type = 'legacy_import_batches'
  AND r.record_id = lb.legacy_batch_id::text
  AND (r.deleted OR r.data->>'status' = 'replaced')
  AND lb.replaced_at IS NULL;

-- La API ahora también cambia el estado de un lote.
GRANT UPDATE ON ingest.legacy_batches TO {{app_role}};
