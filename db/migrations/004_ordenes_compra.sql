-- Migración 004: órdenes de compra a proveedores.
--
-- Ejecutar con psql después de 003 (no requiere framework):
--   psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis -f db/migrations/004_ordenes_compra.sql
--
-- * Una orden pasa por borrador -> enviada -> recibida, o se cancela antes de recibirse.
--   Al recibirla, el backend registra una entrada por línea en el almacén de destino,
--   en la misma transacción que el cambio de estado.
-- * "numero" es un correlativo legible (se muestra como OC-0001).
-- * Los movimientos guardan la orden que los generó ("idOrdenCompra"); NULL en los demás.
-- * No modifica datos existentes: solo crea tablas y una columna que acepta NULL.
-- * Es idempotente y corre en una transacción, igual que 001, 002 y 003.

\set ON_ERROR_STOP on

SELECT EXISTS (SELECT 1 FROM schema_migraciones WHERE "version" = '003_usuarios_acceso') AS tiene_003 \gset
\if :tiene_003
\else
\echo 'Falta aplicar 003_usuarios_acceso.sql antes de 004_ordenes_compra.sql.'
SELECT 1/0 AS falta_migracion_003;
\endif

SELECT EXISTS (SELECT 1 FROM schema_migraciones WHERE "version" = '004_ordenes_compra') AS ya_aplicada \gset

\if :ya_aplicada
\echo 'Migración 004_ordenes_compra ya aplicada; no hay cambios.'
\else

BEGIN;

-- 1. Cabecera de la orden. Las claves foráneas usan RESTRICT (por defecto): un proveedor,
--    almacén o usuario con órdenes no se puede eliminar.
CREATE TABLE ordenes_compra (
    "idOrden"            VARCHAR(64) PRIMARY KEY,
    "numero"             SERIAL UNIQUE,
    "idProveedor"        VARCHAR(64) NOT NULL REFERENCES proveedores("idProveedor"),
    "idAlmacen"          VARCHAR(64) NOT NULL REFERENCES almacenes("idAlmacen"),
    "estado"             VARCHAR(10) NOT NULL DEFAULT 'borrador'
                         CHECK ("estado" IN ('borrador', 'enviada', 'recibida', 'cancelada')),
    "fechaCreacion"      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "fechaEsperada"      DATE,
    "nota"               VARCHAR(250) NOT NULL DEFAULT '',
    "idUsuario"          VARCHAR(64) NOT NULL REFERENCES usuarios("idUsuario"),
    "fechaRecepcion"     TIMESTAMP,
    "idUsuarioRecepcion" VARCHAR(64) REFERENCES usuarios("idUsuario"),
    CHECK (("estado" = 'recibida') = ("fechaRecepcion" IS NOT NULL))
);

-- 2. Líneas: un producto por orden.
CREATE TABLE detalle_orden_compra (
    "idOrden"      VARCHAR(64) NOT NULL REFERENCES ordenes_compra("idOrden") ON DELETE CASCADE,
    "idProducto"   VARCHAR(64) NOT NULL REFERENCES productos("idProducto"),
    "cantidad"     INTEGER NOT NULL CHECK ("cantidad" > 0),
    "precioCompra" NUMERIC(12,2) NOT NULL CHECK ("precioCompra" >= 0),
    PRIMARY KEY ("idOrden", "idProducto")
);

-- 3. Orden que originó cada movimiento (NULL para los demás).
ALTER TABLE movimientos ADD COLUMN "idOrdenCompra" VARCHAR(64) REFERENCES ordenes_compra("idOrden");
CREATE INDEX movimientos_orden_idx ON movimientos ("idOrdenCompra") WHERE "idOrdenCompra" IS NOT NULL;

INSERT INTO schema_migraciones ("version") VALUES ('004_ordenes_compra');

COMMIT;

\echo 'Migración 004_ordenes_compra aplicada.'
\endif
