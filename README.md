# TiendaCocis

Aplicación web Full Stack para la gestión de **productos**, **inventario por almacén** y **logística** (movimientos, proveedores, transportes y entregas) de **TiendaCocis**. Backend en Go con **Arquitectura Hexagonal (Puertos y Adaptadores)** y frontend con **React + Next.js (App Router) + TypeScript + Tailwind CSS**.

---

## 1. Estructura del Proyecto

```text
├── docker-compose.yml               # PostgreSQL 17 local (puerto 5434)
├── compose.ec2.yaml                 # db + backend + frontend + Caddy (despliegue)
├── db/
│   ├── init.sql                     # Esquema original (productos, almacen) + datos semilla
│   └── migrations/
│       ├── 001_logistica.sql        # Migración versionada al modelo logístico
│       ├── 002_entregas_stock.sql   # Almacén de origen en entregas; movimientos vinculados a la entrega
│       ├── 003_usuarios_acceso.sql  # Rol, contraseña y estado de cada usuario; tabla de sesiones
│       └── 004_ordenes_compra.sql   # Órdenes de compra a proveedores; movimientos vinculados a la orden
├── deploy/                          # Guía de EC2, Caddyfile y scripts de instalación
├── docs/
│   ├── diagrama-clases.md           # Diagramas de clases (Mermaid + PNG/SVG)
│   └── exposicion/                  # Diapositivas y guion de la exposición
├── tienda-cocis-backend/            # Go 1.26, net/http, database/sql, lib/pq, x/crypto/bcrypt
│   ├── cmd/server/main.go           # Arranque: Singleton -> repositorios -> servicios -> rutas
│   └── internal/
│       ├── domain/                  # Entidades, Strategy, estados de entrega (State), errores de negocio
│       ├── ports/                   # inbound.go (casos de uso), outbound.go (Repository, Unit of Work)
│       ├── core/                    # Servicios: productos, inventario, catálogos, movimientos, entregas
│       └── adapters/
│           ├── inbound/             # Rutas HTTP y traducción de errores a 400/404/409
│           └── outbound/            # SQL: Singleton, repositorios, Unit of Work, pruebas de integración
└── tienda-cocis-frontend/
    ├── app/                         # /, /products, /inventory, /movements, /deliveries,
    │                                # /warehouses, /suppliers, /transports, /users
    ├── components/                  # ui/, catalogPage.tsx (CRUD genérico), productTable, inventoryForm
    └── services/                    # api.ts, productService, inventoryService, catalogService, logisticsService
```

---

## 2. Modelo de datos (PostgreSQL)

Todas las claves son `VARCHAR(64)` con prefijo (`prod-…`, `alm-…`), igual que el modelo original.

| Tabla | Campos principales | Reglas |
|---|---|---|
| `productos` | idProducto, nombreProducto, precioUnidad, categoria | Catálogo original, sin cambios |
| `usuarios` | idUsuario, nombre, correo, rol, claveHash, activo | Correo único. Cuentas de acceso: el responsable de cada movimiento es quien inició sesión |
| `sesiones` | idSesion, idUsuario, creada, expira | `idSesion` es el hash SHA-256 del código de la cookie (nunca el código en claro); vence a las 12 h |
| `proveedores` | idProveedor, nombre, telefono | — |
| `producto_proveedor` | idProducto, idProveedor | PK compuesta; se borra en cascada con el producto o proveedor |
| `almacenes` | idAlmacen, nombre, direccion | Nombre único |
| `inventario` | idInventorio, idProducto, idAlmacen, cantidad, stockMin | **Una fila por producto y almacén**; `cantidad >= 0` |
| `movimientos` | idMovimiento, idProducto, idAlmacen, idUsuario, tipo, cantidad, fechaHora, idTransferencia, idEntrega, idOrdenCompra | `tipo` entrada/salida; `cantidad > 0`; una transferencia = salida + entrada con el mismo `idTransferencia`; `idEntrega` marca las salidas del despacho y las entradas de una devolución; `idOrdenCompra` marca las entradas de una recepción de compra |
| `transportes` | idTransporte, placa, conductor, tipo | Placa única; tipo camion/furgoneta/moto |
| `entregas` | idEntrega, idTransporte (opcional), idAlmacen, destinatario, direccion, fecha, estado | Estado pendiente/asignada/en_transito/entregada/cancelada; transporte obligatorio salvo en pendiente o cancelada; `idAlmacen` es el almacén de origen |
| `detalle_entrega` | idEntrega, idProducto, cantidad | `cantidad > 0`; un producto por entrega |
| `ordenes_compra` | idOrden, numero, idProveedor, idAlmacen, estado, fechaCreacion, fechaEsperada, nota, idUsuario, fechaRecepcion, idUsuarioRecepcion | Estado borrador/enviada/recibida/cancelada; `numero` correlativo (OC-0001); `idAlmacen` es el almacén de destino; `fechaRecepcion` solo en recibida |
| `detalle_orden_compra` | idOrden, idProducto, cantidad, precioCompra | `cantidad > 0`; `precioCompra` NUMERIC(12,2) ≥ 0; un producto por orden |
| `almacen` | (tabla original) | **Se conserva intacta como respaldo** de los datos de origen |

Las claves foráneas usan `RESTRICT`: eliminar un registro en uso devuelve **409** con el motivo, y la interfaz lo muestra.

### Decisiones documentadas

- **Almacén principal.** El modelo anterior no registraba ubicación física. La migración crea `alm-principal` («Almacén principal») y le asigna todas las existencias, conservando `idInventorio`, la cantidad y el stock mínimo.
- **Usuario inicial.** La migración 001 crea `usr-admin` («Administrador»). La 003 lo convierte en administrador; su contraseña la pone el backend al arrancar con `ADMIN_PASSWORD_INICIAL`, solo si ningún administrador tiene contraseña todavía. Los demás usuarios existentes quedan como almaceneros **sin contraseña** hasta que el administrador les asigne una.
- **Login y roles (migración 003).** Cada persona entra con correo y contraseña (bcrypt). La sesión se guarda en la base y viaja en la cookie `cocis_sesion` (`HttpOnly`, `SameSite=Lax`, 12 h fijas). La API aplica los permisos en cada petición (sin sesión: 401; sin permiso: 403), así que cerrar sesión, desactivar una cuenta o cambiarle el rol rige en la siguiente petición. Las escrituras exigen `Content-Type: application/json` (415 si no), como freno contra CSRF.

  | Rol | Puede |
  |---|---|
  | Administrador | Todo, incluido gestionar usuarios y roles |
  | Almacenero | Productos, inventario, movimientos, proveedores, almacenes, transportes, órdenes de compra y entregas (crear, editar, asignar, despachar y devolver) |
  | Repartidor | Ver las entregas y marcarlas como *Entregada* |

  Siempre queda al menos un administrador activo, y nadie puede desactivarse ni eliminarse a sí mismo. Un usuario con movimientos no se puede borrar: se desactiva.
- **Despacho y stock (migración 002).** Cada entrega tiene un **almacén de origen**. Al pasar a *En tránsito* se registra una salida por producto (vinculada con `idEntrega`) en la misma transacción que el cambio de estado: si falta stock de cualquier producto, no cambia nada y la API responde 409 indicando cuál. Cancelar una entrega *En tránsito* (devolución) reingresa exactamente esas salidas. Cancelar antes de despachar no toca el stock. Las entregas despachadas antes de la migración no tienen salidas vinculadas, así que cancelarlas tampoco altera el stock. El **responsable** de ambas es el usuario de la sesión.
- **Órdenes de compra (migración 004).** Una orden tiene proveedor, almacén de destino y líneas con precio de compra (`NUMERIC(12,2)`; no cambia el precio del producto). Solo pasar a *Recibida* mueve stock: entra exactamente lo pedido (sin la bonificación por volumen), en la misma transacción que el cambio de estado. Cancelar una orden enviada no toca el stock porque nunca entró nada. El repartidor no ve las compras.
- **Cantidades.** Solo cambian mediante entradas, salidas y transferencias. `PUT /api/inventory/{id}` edita únicamente `stockMin`.

---

## 3. Patrones de diseño

- **Singleton:** `outbound/database.go` (`ObtenerInstancia` con `sync.Once`) comparte un único `*sql.DB`, que se pasa a todos los adaptadores desde `main.go`.
- **Repository:** `ports/outbound.go`. `CatalogRepository[T]` es un repositorio genérico (almacenes y transportes reutilizan `tablaCatalogo`; proveedores además gestiona `producto_proveedor`), junto con los repositorios de inventario, movimientos, entregas, usuarios y sesiones.
- **Unit of Work:** `ports.UnitOfWork` y `outbound/movementRepository.go`. Entradas, salidas y transferencias actualizan `inventario` y registran `movimientos` en una sola `sql.Tx`: si algo falla, se revierte todo. El despacho y la devolución de entregas usan la misma transacción para el cambio de estado (`ports.Transaccion` = `InventarioTx` + `EntregaTx`). La salida usa `UPDATE … WHERE cantidad >= $n`, así dos solicitudes concurrentes no pueden dejar un saldo negativo.
- **Strategy:** `domain/inventoryStrategy.go`, con las estrategias estándar, liquidación y volumen. Valoran el inventario y, en una **entrada**, la estrategia por volumen bonifica +10 % de unidades en lotes de 20 o más.
- **State (versión básica):** `domain/delivery.go` define el tipo `EstadoEntrega`, la tabla de transiciones (`ValidarTransicion`) y qué transiciones mueven stock (`MueveStock`). El repositorio actualiza solo si el estado almacenado sigue siendo el previo.
- **Observer:** en esta versión básica se reduce al indicador de stock bajo y al estado visible de la entrega. Se incorporarán eventos cuando exista una reacción concreta, y se publicarán después del `COMMIT`.

---

## 4. API

Formato JSON; los errores tienen la forma `{"error": "mensaje"}` con código 400 (validación), 401 (sin sesión o credenciales incorrectas), 403 (el rol no lo permite), 404 (no encontrado), 409 (conflicto: stock insuficiente, registro en uso, transición inválida, duplicado o último administrador) o 415 (escritura sin JSON). Todas las rutas exigen sesión salvo `GET /api/health` y `POST /api/auth/login`.

| Método y ruta | Uso |
|---|---|
| `GET/POST /api/products`, `GET/PUT/DELETE /api/products/{id}` | Productos (contrato original) |
| `GET /api/inventory?estrategia=&idAlmacen=` | Existencias con valoración Strategy |
| `GET/PUT/DELETE /api/inventory/{id}` | Consultar, editar `stockMin` y eliminar (solo si la cantidad es 0) |
| `GET /api/health` | Pública. `{"estado":"ok"}` si la base responde (healthchecks) |
| `POST /api/auth/login` | Pública. `{correo, clave}` → abre la sesión (cookie) y devuelve el usuario |
| `POST /api/auth/logout`, `GET /api/auth/me` | Cerrar sesión; usuario de la sesión `{idUsuario, nombre, correo, rol, activo}` |
| `PUT /api/auth/password` | `{claveActual, claveNueva}` (mínimo 8 caracteres) |
| `GET/POST /api/users`, `PUT/DELETE /api/users/{id}` | Solo administrador. Crear `{nombre, correo, rol, clave, activo?}`; editar nombre, correo, rol y activo |
| `PUT /api/users/{id}/password` | Solo administrador. `{claveNueva}`; cierra las sesiones de ese usuario |
| `GET/POST /api/{suppliers,warehouses,transports}`, `PUT/DELETE …/{id}` | Catálogos |
| `GET /api/movements?idProducto=&idAlmacen=` | Historial (últimos 200) |
| `POST /api/movements` | `{tipo: entrada\|salida\|transferencia, idProducto, idAlmacen, idAlmacenDestino?, cantidad, estrategia?}`. El responsable es el usuario de la sesión |
| `GET/POST /api/deliveries` | Listar y crear `{destinatario, direccion, fecha, idAlmacen, detalles:[{idProducto, cantidad}]}`. Cada detalle devuelve `disponible` (stock en el almacén de origen) |
| `PUT /api/deliveries/{id}/items` | `{idAlmacen?, detalles}`: reemplazar productos y, opcionalmente, el almacén de origen (solo en pendiente o asignada) |
| `GET/POST /api/purchase-orders`, `GET/PUT/DELETE /api/purchase-orders/{id}` | Órdenes de compra. Crear y editar `{idProveedor, idAlmacen, fechaEsperada?, nota?, detalles:[{idProducto, cantidad, precioCompra}]}`; editar y eliminar solo en borrador (si no, 409). Cada orden devuelve `numero`, subtotales y `total`. El creador es el usuario de la sesión |
| `POST /api/purchase-orders/{id}/estado` | `{estado}`: borrador → enviada → recibida, o cancelada desde borrador o enviada. Recibir suma cada línea al almacén de destino y registra entradas con `idOrdenCompra`, en una sola transacción y a nombre del usuario de la sesión; recibir dos veces da 409 |
| `POST /api/deliveries/{id}/estado` | `{estado, idTransporte?}`. Asignar requiere vehículo. Despachar (`en_transito`) y cancelar en ruta mueven stock a nombre del usuario de la sesión. El repartidor solo puede pedir `entregada` |

---

## 5. Instalación desde cero (local)

Requisitos: Docker, Go 1.26 o superior y Node 22 o superior.

```bash
# 1. PostgreSQL 17. En un volumen vacío ejecuta db/init.sql y luego las migraciones montadas
docker compose up -d

# 2. Backend (http://localhost:8080). La primera vez, la contraseña del administrador
#    (admin@tiendacocis.local) se toma de ADMIN_PASSWORD_INICIAL (mínimo 8 caracteres).
cd tienda-cocis-backend
ADMIN_PASSWORD_INICIAL='elige-una-clave' go run ./cmd/server

# 3. Frontend (http://localhost:3000)
cd tienda-cocis-frontend
npm install
npm run dev
```

Entra en http://localhost:3000/login con `admin@tiendacocis.local` y esa contraseña, y crea las demás cuentas en *Usuarios*. El frontend llama a `/api` en su mismo origen y Next lo reenvía al backend (`BACKEND_URL`, por defecto `http://localhost:8080`), así la cookie de sesión funciona igual que detrás de Caddy. Si el backend está en otro puerto: `BACKEND_URL=http://localhost:8090 npm run dev`.

## 6. Migrar una base que ya tiene datos

Los scripts de `/docker-entrypoint-initdb.d` **solo se ejecutan con un volumen vacío**. Si tu volumen ya existía, aplica la migración manualmente. La migración no borra la tabla `almacen` ni el volumen.

```bash
# Respaldo previo (recomendado)
docker exec tienda-cocis-db pg_dump -U cocis -d tiendacocis -Fc > respaldo-antes-001.dump

# Aplicar (local)
docker exec -i tienda-cocis-db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis < db/migrations/001_logistica.sql
```

PowerShell:

```powershell
Get-Content -Raw db/migrations/001_logistica.sql | docker exec -i tienda-cocis-db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis
```

- Es **idempotente**: registra su versión en `schema_migraciones` y, si se ejecuta otra vez, solo informa que ya fue aplicada.
- Corre en **una transacción**. Antes de copiar valida los datos y se detiene con un error que identifica los registros afectados si encuentra filas de `almacen` con producto inexistente, productos duplicados o cantidades negativas. Después de copiar compara cantidad y stock mínimo por producto.
- Al arrancar, el backend avisa en el log si falta aplicar la migración.

Después de 001, aplica `002_entregas_stock.sql` de la misma forma (exige que 001 ya esté aplicada; asigna las entregas existentes al Almacén principal):

```bash
docker exec -i tienda-cocis-db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis < db/migrations/002_entregas_stock.sql
```

Después, `003_usuarios_acceso.sql` (exige 002; convierte a `usr-admin` en administrador y deja a los demás usuarios sin contraseña):

```bash
docker exec -i tienda-cocis-db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis < db/migrations/003_usuarios_acceso.sql
```

Después, `004_ordenes_compra.sql` (exige 003; solo crea tablas y una columna, no modifica datos):

```bash
docker exec -i tienda-cocis-db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis < db/migrations/004_ordenes_compra.sql
```

Para nuevas migraciones, agrega `db/migrations/005_….sql` siguiendo el mismo patrón (`schema_migraciones` y `\if`) y móntalo en Compose después del 004.

## 7. Pruebas

```bash
cd tienda-cocis-backend
go test ./...                       # unitarias (dominio, casos de uso con dobles y capa HTTP con httptest)
```

Las pruebas de integración usan PostgreSQL real y **modifican datos**, así que deben ejecutarse sobre una base desechable:

```bash
docker run -d --name cocis-test -e POSTGRES_USER=cocis -e POSTGRES_PASSWORD=cocis123 -e POSTGRES_DB=tiendacocis -p 55432:5432 \
  -v "$PWD/db/init.sql:/docker-entrypoint-initdb.d/000_init.sql:ro" \
  -v "$PWD/db/migrations/001_logistica.sql:/docker-entrypoint-initdb.d/001_logistica.sql:ro" \
  -v "$PWD/db/migrations/002_entregas_stock.sql:/docker-entrypoint-initdb.d/002_entregas_stock.sql:ro" \
  -v "$PWD/db/migrations/003_usuarios_acceso.sql:/docker-entrypoint-initdb.d/003_usuarios_acceso.sql:ro" \
  -v "$PWD/db/migrations/004_ordenes_compra.sql:/docker-entrypoint-initdb.d/004_ordenes_compra.sql:ro" postgres:17-alpine
cd tienda-cocis-backend
TEST_DATABASE_URL="postgres://cocis:cocis123@localhost:55432/tiendacocis?sslmode=disable" go test -count=1 ./...
docker rm -f cocis-test
```

Cubren lo siguiente: la migración conserva cantidades y stock mínimo; una entrada suma y registra un movimiento; una salida sin stock se rechaza sin alterar el saldo; un fallo al registrar el movimiento revierte el stock; una transferencia actualiza ambos almacenes de forma atómica; las salidas concurrentes nunca dejan saldo negativo; una entrega guarda sus productos, acepta un vehículo y rechaza transiciones inválidas; despachar descuenta el stock y registra la salida vinculada; despachar sin stock no cambia ni el estado ni el saldo; cancelar en ruta devuelve el stock; eliminar registros en uso devuelve conflicto; el login abre una sesión que guarda solo el hash del código; una sesión vencida, o de un usuario desactivado, se rechaza; un cambio de rol rige en la siguiente petición.

Las pruebas de la capa HTTP (sin base) comprueban: 401 sin sesión, 403 por rol (el repartidor no registra movimientos y solo puede marcar *Entregada*), 415 en escrituras sin JSON, que el responsable sale de la sesión aunque el cuerpo traiga otro `idUsuario` y los atributos de la cookie.

Frontend: `npm run type-check` y `npm run build`.

## 8. Despliegue en AWS

Consulta [la guía de EC2](deploy/AWS.md). En una instancia nueva basta con `up -d --build`. En una instancia que ya tiene datos, haz un respaldo y aplica la migración antes de levantar el código nuevo:

```bash
sudo docker compose --env-file .env.ec2 -f compose.ec2.yaml exec -T db pg_dump -U cocis -d tiendacocis -Fc > "backups/antes-001-$(date +%Y%m%d-%H%M%S).dump"
sudo docker compose --env-file .env.ec2 -f compose.ec2.yaml up -d db
sudo docker compose --env-file .env.ec2 -f compose.ec2.yaml exec -T db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis -f /migraciones/001_logistica.sql
sudo docker compose --env-file .env.ec2 -f compose.ec2.yaml exec -T db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis -f /migraciones/002_entregas_stock.sql
sudo docker compose --env-file .env.ec2 -f compose.ec2.yaml exec -T db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis -f /migraciones/003_usuarios_acceso.sql
sudo docker compose --env-file .env.ec2 -f compose.ec2.yaml exec -T db psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis -f /migraciones/004_ordenes_compra.sql
sudo docker compose --env-file .env.ec2 -f compose.ec2.yaml up -d --build --wait --wait-timeout 180
```

`compose.ec2.yaml` monta `db/migrations` en `/migraciones` dentro del contenedor de PostgreSQL. **No uses `down -v`**: borra los volúmenes y los datos.
