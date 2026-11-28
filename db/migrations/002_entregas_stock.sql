-- Migración 002: las entregas descuentan stock.
--
-- Ejecutar con psql después de 001 (no requiere framework):
--   psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis -f db/migrations/002_entregas_stock.sql
--
-- * Cada entrega indica su almacén de origen ("idAlmacen"). Las entregas que ya existían
--   se asignan al Almacén principal (o, si no existe, al primer almacén por nombre).
-- * Los movimientos guardan la entrega que los generó ("idEntrega"): al despachar se
--   registra una salida por producto, y si la entrega en ruta se cancela, se devuelve
--   exactamente lo que salió. Las entregas despachadas antes de esta migración no tienen
--   salidas vinculadas, así que cancelarlas no altera el stock.
-- * Es idempotente y corre en una transacción, igual que 001.

\set ON_ERROR_STOP on

SELECT EXISTS (SELECT 1 FROM schema_migraciones WHERE "version" = '001_logistica') AS tiene_001 \gset
\if :tiene_001
\else
\echo 'Falta aplicar 001_logistica.sql antes de 002_entregas_stock.sql.'
SELECT 1/0 AS falta_migracion_001;
\endif

SELECT EXISTS (SELECT 1 FROM schema_migraciones WHERE "version" = '002_entregas_stock') AS ya_aplicada \gset

\if :ya_aplicada
\echo 'Migración 002_entregas_stock ya aplicada; no hay cambios.'
\else

BEGIN;

-- 1. Almacén de origen de cada entrega.
ALTER TABLE entregas ADD COLUMN "idAlmacen" VARCHAR(64) REFERENCES almacenes("idAlmacen");

UPDATE entregas
   SET "idAlmacen" = COALESCE(
         (SELECT "idAlmacen" FROM almacenes WHERE "idAlmacen" = 'alm-principal'),
         (SELECT "idAlmacen" FROM almacenes ORDER BY "nombre" LIMIT 1));

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM entregas WHERE "idAlmacen" IS NULL) THEN
        RAISE EXCEPTION 'Migración detenida: hay entregas pero ningún almacén registrado. Crea un almacén y vuelve a ejecutarla.';
    END IF;
END $$;

ALTER TABLE entregas ALTER COLUMN "idAlmacen" SET NOT NULL;

-- 2. Entrega que originó cada movimiento (NULL para los registrados a mano).
ALTER TABLE movimientos ADD COLUMN "idEntrega" VARCHAR(64) REFERENCES entregas("idEntrega");
CREATE INDEX movimientos_entrega_idx ON movimientos ("idEntrega") WHERE "idEntrega" IS NOT NULL;

INSERT INTO schema_migraciones ("version") VALUES ('002_entregas_stock');

COMMIT;

\echo 'Migración 002_entregas_stock aplicada.'
\endif
