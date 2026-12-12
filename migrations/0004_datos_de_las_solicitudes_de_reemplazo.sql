-- Migración 0004: más datos en las solicitudes de reemplazo de computadora (etapa 3, cierre;
-- D-141 y D-144).
--
-- Cada solicitud de reemplazo guarda, de la última petición del par (como app_version):
--
--   - license_revision y activation_id: los de la licencia que presentó. Una revisión mayor
--     que la de la computadora vinculada delata una transferencia de la licencia;
--   - ip: la dirección de la petición, la misma que usa el límite de intentos de la API.
--
-- Las solicitudes que ya existían quedan con los tres en NULL, y el panel muestra «sin
-- dato». El usuario de la aplicación ya puede leer, agregar y cambiar renglones de la tabla
-- (migración 0003), así que no hacen falta permisos nuevos.

ALTER TABLE core.link_replacements
    ADD COLUMN license_revision bigint,
    ADD COLUMN activation_id uuid,
    ADD COLUMN ip text;

COMMENT ON COLUMN core.link_replacements.license_revision IS
    'Revisión de la licencia presentada en la última petición. NULL en las solicitudes anteriores a la migración 0004.';

COMMENT ON COLUMN core.link_replacements.activation_id IS
    'activation_id de la licencia presentada en la última petición. NULL en las solicitudes anteriores a la migración 0004.';

COMMENT ON COLUMN core.link_replacements.ip IS
    'Dirección IP de la última petición. NULL en las solicitudes anteriores a la migración 0004.';
