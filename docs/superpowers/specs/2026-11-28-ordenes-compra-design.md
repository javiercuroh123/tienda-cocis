# Órdenes de compra — diseño

Fecha: 2026-11-28 · Estado: propuesto, pendiente de aprobación

## 1. Intención

TiendaCocis ya avisa qué productos están bajo el mínimo («Reponer pronto»), pero la reposición se hace con una entrada manual. Este cambio agrega **órdenes de compra a proveedores**: se pide mercadería, se envía la orden y, al recibirla, el stock sube solo, en una única transacción y con cada entrada vinculada a la orden.

**Para qué:** es para el seminario y la exposición. El flujo debe entenderse y mostrarse de punta a punta en un minuto: producto en rojo → *Pedir* → orden enviada → *Recibir* → producto en verde, con los movimientos que lo prueban. También debe servir para explicar los patrones que el proyecto ya usa (State, Unit of Work, Repository).

## 2. Objetivos, no objetivos y antiobjetivos

**Objetivos**
- Crear, editar y eliminar órdenes en borrador, con proveedor, almacén de destino, fecha esperada opcional, nota opcional y líneas (producto, cantidad y precio de compra), con subtotales y total.
- Flujo de estados: *Borrador → Enviada → Recibida*, y *Cancelada* desde Borrador o Enviada.
- Al recibir: una entrada por línea en el almacén de destino, en la misma transacción que el cambio de estado, a nombre del usuario de la sesión y vinculada a la orden.
- Atajo **Pedir** en «Reponer pronto» del Inicio, con producto, almacén, cantidad faltante y proveedor ya llenados.
- Vista imprimible de la orden.
- Contador de órdenes por recibir en el menú lateral.

**No objetivos** (quedan fuera a propósito)
- Recepciones parciales y cierre con faltante (era el enfoque B, descartado).
- Enviar la orden por correo, facturas y pagos al proveedor.
- Actualizar el precio del producto o calcular el costo promedio con el precio de compra.
- Aprobaciones por niveles.
- Un PDF generado en el servidor (se usa la impresión del navegador).

**Antiobjetivos** (fallaría aunque funcione)
- Que el stock cambie fuera de la transacción de recepción, o que una orden se pueda recibir dos veces.
- Que la migración ponga en riesgo los datos existentes (local y EC2 tienen datos reales).
- Que la demo requiera más pasos o explicaciones que el flujo de arriba.

## 3. Restricciones

- Se sigue la arquitectura existente: `domain` → `ports` → `core` → `adapters`, nombres en español y errores de negocio (`domain.Invalido`, `Conflicto`, `NoEncontrado`) traducidos a 400/404/409.
- Migración psql idempotente con `schema_migraciones` y `\if`, igual que 001–003; exige 003.
- Permisos en `domain.Puede` (backend) y su espejo `lib/permisos.ts` (frontend).
- Fechas y horas en UTC, como el resto del backend.
- Sin dependencias nuevas, ni en Go ni en npm.

## 4. Enfoques considerados

| Enfoque | Qué implica | Resultado |
|---|---|---|
| **A. Orden con recepción completa** | Cuatro estados; al recibir entra todo lo pedido en una transacción | **Elegido.** Es el que se muestra más claro en la demo y reutiliza el patrón del despacho de entregas |
| B. Con recepciones parciales | Estado *Recibida parcialmente*, varias recepciones por orden y cierre con faltante | Descartado: duplica la interfaz y las pruebas de recepción y alarga la explicación |
| C. «Compra» sin estados | Un documento que solo agrupa entradas | Descartado: no tiene flujo que mostrar y es casi una entrada manual |

## 5. Diseño

### 5.1 Base de datos — `db/migrations/004_ordenes_compra.sql`

```sql
CREATE TABLE ordenes_compra (
    "idOrden"            VARCHAR(64) PRIMARY KEY,              -- 'oc-…'
    "numero"             SERIAL UNIQUE,                        -- se muestra como OC-0001
    "idProveedor"        VARCHAR(64) NOT NULL REFERENCES proveedores("idProveedor"),
    "idAlmacen"          VARCHAR(64) NOT NULL REFERENCES almacenes("idAlmacen"),
    "estado"             VARCHAR(10) NOT NULL DEFAULT 'borrador'
                         CHECK ("estado" IN ('borrador', 'enviada', 'recibida', 'cancelada')),
    "fechaCreacion"      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,  -- UTC; la interfaz muestra la fecha local
    "fechaEsperada"      DATE,
    "nota"               VARCHAR(250) NOT NULL DEFAULT '',
    "idUsuario"          VARCHAR(64) NOT NULL REFERENCES usuarios("idUsuario"),  -- quien la creó
    "fechaRecepcion"     TIMESTAMP,
    "idUsuarioRecepcion" VARCHAR(64) REFERENCES usuarios("idUsuario"),
    CHECK (("estado" = 'recibida') = ("fechaRecepcion" IS NOT NULL))
);

CREATE TABLE detalle_orden_compra (
    "idOrden"      VARCHAR(64) NOT NULL REFERENCES ordenes_compra("idOrden") ON DELETE CASCADE,
    "idProducto"   VARCHAR(64) NOT NULL REFERENCES productos("idProducto"),
    "cantidad"     INTEGER NOT NULL CHECK ("cantidad" > 0),
    "precioCompra" NUMERIC(12,2) NOT NULL CHECK ("precioCompra" >= 0),
    PRIMARY KEY ("idOrden", "idProducto")
);

ALTER TABLE movimientos ADD COLUMN "idOrdenCompra" VARCHAR(64) REFERENCES ordenes_compra("idOrden");
CREATE INDEX movimientos_orden_idx ON movimientos ("idOrdenCompra") WHERE "idOrdenCompra" IS NOT NULL;
```

- Las claves foráneas a proveedores, almacenes y productos son `RESTRICT` (por defecto): borrar un proveedor con órdenes devuelve 409, como el resto del sistema.
- No toca datos existentes: solo crea tablas y una columna que acepta NULL.
- Se monta en `compose.ec2.yaml` como `004_ordenes_compra.sql` y se agrega al README (migración, pruebas de integración y despliegue).

### 5.2 Dominio — `internal/domain/purchase.go`

- `EstadoOrden` (`borrador`, `enviada`, `recibida`, `cancelada`) con la tabla `transicionesOrden`: borrador → {enviada, cancelada}; enviada → {recibida, cancelada}. `ValidarTransicionOrden` devuelve `Conflicto` si no está permitida, y `Siguientes()` alimenta los botones de la interfaz (igual que las entregas).
- `OrdenCompra`: id, número, proveedor (id y nombre), almacén (id y nombre), estado, siguientes, fechas, nota, creador, receptor, `Detalles []DetalleOrden` y `Total` (calculado en el servicio, no se guarda).
- `DetalleOrden`: idProducto, nombreProducto, cantidad, precioCompra y subtotal (calculado).
- `Normalizar()`: proveedor y almacén obligatorios; `fechaEsperada` vacía o en formato AAAA-MM-DD; nota de 250 caracteres como máximo; al menos una línea, sin productos repetidos, con cantidad > 0 y precio ≥ 0.
- La recepción **no** aplica la estrategia por volumen: entra exactamente lo pedido.

### 5.3 Puertos

- `OrdenCompraRepository`: `ListarOrdenes()`, `BuscarOrden(id)`, `GuardarOrden(o)`, `ModificarBorrador(o)` (cabecera y líneas, solo si sigue en borrador; si no, `Conflicto`), `BorrarBorrador(id)` (solo en borrador), y `CambiarEstadoOrden(id, desde, hacia)` (solo si el estado guardado sigue siendo `desde`; rechaza `hacia = recibida`, que solo ocurre dentro de la Unit of Work).
- `CompraTx`, dentro de la Unit of Work: `RecibirOrden(id, idUsuario, ahora)` pasa de enviada a recibida con `UPDATE … WHERE estado = 'enviada'` (bloquea la fila y devuelve `Conflicto` si ya no está enviada) y guarda la fecha y el usuario de la recepción. `ProductosOrden(id)` devuelve el almacén de destino y las líneas leídas dentro de la transacción.
- `ports.Transaccion` pasa a ser `InventarioTx + EntregaTx + CompraTx`. Hay que actualizar los dobles de prueba de `fakes_test.go`.
- `PurchaseService` en `ports/inbound.go`.

### 5.4 Caso de uso — `internal/core/purchaseService.go`

- `Crear`: normaliza, genera `oc-…`, estado borrador, creador = usuario de la sesión.
- `Actualizar` y `Eliminar`: solo en borrador.
- `CambiarEstado(id, estado, idUsuario)`:
  - a `enviada` o `cancelada`: `CambiarEstadoOrden` sin tocar stock. Cancelar una orden enviada no mueve stock porque nunca entró nada.
  - a `recibida`: `uow.Ejecutar` → `RecibirOrden` (primero el estado, que bloquea la orden) → `ProductosOrden` → por cada línea, `Sumar(idProducto, idAlmacen, cantidad)` y `RegistrarMovimiento` de tipo entrada con `IdOrdenCompra`. Si algo falla, se revierte todo. `Sumar` ya crea la fila de inventario si el producto no existía en ese almacén.
- `domain.Movimiento` gana `IdOrdenCompra *string` y `NumeroOrden` (para mostrar «OC-0003» en el historial). `ListarMovimientos` lo trae con un `LEFT JOIN`.

### 5.5 API — `internal/adapters/inbound/purchaseHandler.go`

| Método y ruta | Uso |
|---|---|
| `GET /api/purchase-orders` | Lista con líneas y total, la más reciente primero |
| `GET /api/purchase-orders/{id}` | Una orden (la usa la vista imprimible) |
| `POST /api/purchase-orders` | Crear `{idProveedor, idAlmacen, fechaEsperada?, nota?, detalles:[{idProducto, cantidad, precioCompra}]}` |
| `PUT /api/purchase-orders/{id}` | Editar cabecera y líneas (solo en borrador; si no, 409) |
| `DELETE /api/purchase-orders/{id}` | Eliminar (solo en borrador; si no, 409) |
| `POST /api/purchase-orders/{id}/estado` | `{estado}`. El responsable lo pone el servidor desde la sesión |

- Recurso nuevo `domain.RecursoCompras` y prefijo `/api/purchase-orders` en `recursos` (`authHandler.go`). Con la regla actual de `Puede`, el administrador y el almacenero pueden todo y el repartidor recibe 403. Las escrituras siguen exigiendo JSON (415).

### 5.6 Frontend

- **Menú:** «Compras» (`/purchases`) en el grupo LOGÍSTICA, antes de Entregas, con contador `ordenesPorRecibir` (órdenes enviadas), calculado en `shell.tsx` a partir de `GET /api/purchase-orders`, igual que `entregasPendientes`. Se agrega a `RECURSO_DE_RUTA` y a `puede()` en `lib/permisos.ts`, así el repartidor no la ve.
- **`/purchases`**, con la misma estructura que `/deliveries`:
  - Pestañas por estado (Todas, Borrador, Enviada, Recibida, Cancelada), búsqueda por proveedor, paginación y exportar CSV.
  - Columnas: N.º (OC-0001), proveedor, almacén, fecha esperada (insignia «Atrasada» si está enviada y la fecha ya pasó), total en S/, estado y acciones.
  - Panel de crear y editar: proveedor, almacén, fecha esperada, nota y líneas (producto, cantidad, precio de compra prellenado con `precioUnidad` y editable, subtotal) con el total abajo.
  - Al elegir proveedor, el selector de productos muestra los que ese proveedor vende (`producto_proveedor`). Si no tiene ninguno asociado, muestra todos con un aviso.
  - Acciones según `siguientes`: *Enviar*, *Recibir* (un modal confirma qué entra y a qué almacén), *Cancelar*, *Editar* y *Eliminar* (solo borrador), e *Imprimir*.
- **`/purchases/[id]/imprimir`:** documento limpio con logo, N.º, fecha de emisión, fecha esperada, proveedor (nombre y teléfono), almacén de destino, tabla de líneas, total y nota. Tiene un botón *Imprimir* (`window.print()`) y estilos `@media print` que ocultan el menú.
- **Inicio («Reponer pronto»):** el botón *Registrar entrada* se reemplaza por **Pedir**, que lleva a `/purchases?nuevo=1&producto=…&almacen=…&cantidad=<faltante>`. El panel se abre prellenado, con el primer proveedor (por nombre) que vende ese producto, si existe.
- **Movimientos:** las entradas con `idOrdenCompra` muestran la etiqueta «Compra OC-0003», como hoy se marcan las de entregas.
- Tipos en `types/index.ts` y funciones en `services/purchaseService.ts`.

### 5.7 Pruebas

- **Dominio:** transiciones permitidas y prohibidas; validación de líneas (vacías, repetidas, cantidad 0, precio negativo, fecha mal formada).
- **Casos de uso (con dobles):** recibir suma cada línea y registra movimientos vinculados; un error al sumar revierte; cancelar una orden enviada no toca el stock; editar o eliminar fuera de borrador da conflicto; el responsable es el usuario de la sesión.
- **Integración (PostgreSQL desechable):** la migración 004 se aplica sobre 001–003 y es idempotente; recibir sube el stock y deja entradas con `idOrdenCompra`; recibir dos veces da 409 sin duplicar stock; un producto sin fila en el almacén de destino se crea al recibir; borrar un proveedor con órdenes da 409.
- **HTTP:** repartidor 403 en `/api/purchase-orders`; escritura sin JSON 415.
- **Frontend:** `npm run type-check` y `npm run build`; recorrido en el navegador contra la base desechable (puertos 8090/3010): Pedir desde el Inicio → enviar → recibir → stock actualizado y movimientos etiquetados → imprimir.

### 5.8 Patrones que se pueden explicar en la exposición

- **State:** tabla de transiciones de la orden, la misma forma que en las entregas.
- **Unit of Work:** el cambio a *Recibida* y todas las entradas se confirman o se revierten juntos.
- **Repository:** `OrdenCompraRepository` aísla el SQL del caso de uso.

## 6. Decisiones tomadas por Claude (revisar)

1. La fecha de emisión se guarda como `fechaCreacion TIMESTAMP` en UTC, no como `DATE`: con `CURRENT_DATE` en UTC, una orden creada después de las 19:00 en Lima quedaría con la fecha del día siguiente.
2. Se agrega un número correlativo legible (`numero` SERIAL → OC-0001) además del id con prefijo, para la orden impresa y la demo.
3. La fecha esperada es opcional y solo sirve para mostrar «Atrasada»; no genera alertas.
4. La recepción ingresa exactamente lo pedido, sin la bonificación por volumen.
5. El precio de compra se prellena con `precioUnidad` y se puede editar; no modifica el producto. Se guarda como `NUMERIC(12,2)`.
6. El backend acepta cualquier producto en la orden; el filtro por proveedor está solo en la interfaz, con un aviso si el proveedor no tiene productos asociados.
7. En «Reponer pronto», *Pedir* reemplaza a *Registrar entrada* (la entrada manual sigue en Movimientos).
8. Una orden enviada ya no se edita: se cancela y se crea otra.
9. «Compras» va en el grupo LOGÍSTICA del menú.

## 7. Lo que queda a criterio de quien implemente

- La organización interna de los componentes de `/purchases` (se puede reutilizar lo de `deliveries/page.tsx` y `components/ui`).
- Los textos exactos de botones, avisos y mensajes de error, en el mismo tono que el resto de la app.
- Agregar o no una orden de ejemplo en los datos de demostración: **no** en la migración; si hace falta para la exposición, se crea desde la interfaz.
- El despliegue en EC2 no forma parte de este trabajo; se hace después, con respaldo, como en 002 y 003.
