-- Migración 003: cuentas de acceso con rol y sesiones.
--
-- Ejecutar con psql después de 002 (no requiere framework):
--   psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis -f db/migrations/003_usuarios_acceso.sql
--
-- * Cada usuario tiene un rol (administrador, almacenero o repartidor), una contraseña
--   cifrada con bcrypt ("claveHash") y un estado activo/inactivo.
-- * usr-admin pasa a administrador. El resto queda como almacenero y SIN contraseña:
--   no puede entrar hasta que un administrador le asigne una. La contraseña del primer
--   administrador la pone el backend al arrancar con ADMIN_PASSWORD_INICIAL.
-- * "sesiones" guarda el hash SHA-256 del código de sesión (nunca el código en claro).
-- * Es idempotente y corre en una transacción, igual que 001 y 002.

\set ON_ERROR_STOP on

SELECT EXISTS (SELECT 1 FROM schema_migraciones WHERE "version" = '002_entregas_stock') AS tiene_002 \gset
\if :tiene_002
\else
\echo 'Falta aplicar 002_entregas_stock.sql antes de 003_usuarios_acceso.sql.'
SELECT 1/0 AS falta_migracion_002;
\endif

SELECT EXISTS (SELECT 1 FROM schema_migraciones WHERE "version" = '003_usuarios_acceso') AS ya_aplicada \gset

\if :ya_aplicada
\echo 'Migración 003_usuarios_acceso ya aplicada; no hay cambios.'
\else

BEGIN;

-- 1. Rol, contraseña y estado de cada usuario.
ALTER TABLE usuarios
    ADD COLUMN "rol" VARCHAR(20) NOT NULL DEFAULT 'almacenero'
        CHECK ("rol" IN ('administrador', 'almacenero', 'repartidor')),
    ADD COLUMN "claveHash" TEXT,
    ADD COLUMN "activo" BOOLEAN NOT NULL DEFAULT TRUE;

UPDATE usuarios SET "rol" = 'administrador' WHERE "idUsuario" = 'usr-admin';

-- 2. Sesiones abiertas (fechas en UTC, como el resto del esquema).
CREATE TABLE sesiones (
    "idSesion"  VARCHAR(64) PRIMARY KEY,
    "idUsuario" VARCHAR(64) NOT NULL REFERENCES usuarios("idUsuario") ON DELETE CASCADE,
    "creada"    TIMESTAMP   NOT NULL,
    "expira"    TIMESTAMP   NOT NULL
);
CREATE INDEX sesiones_usuario_idx ON sesiones ("idUsuario");

INSERT INTO schema_migraciones ("version") VALUES ('003_usuarios_acceso');

COMMIT;

\echo 'Migración 003_usuarios_acceso aplicada.'
\endif
