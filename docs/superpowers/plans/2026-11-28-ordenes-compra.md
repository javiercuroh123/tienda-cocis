# Órdenes de compra — plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pedir mercadería a un proveedor con una orden de compra (Borrador → Enviada → Recibida / Cancelada) y que, al recibirla, el stock suba en una sola transacción con entradas vinculadas a la orden.

**Architecture:** Migración 004 con `ordenes_compra`, `detalle_orden_compra` y `movimientos."idOrdenCompra"`. Dominio con tabla de transiciones (State), servicio en `core` que recibe dentro de la Unit of Work existente (`ports.Transaccion` gana `CompraTx`), repositorio SQL y rutas `/api/purchase-orders` protegidas por el recurso `compras`. En el frontend: página `/purchases`, vista imprimible, botón *Pedir* en el Inicio, contador en el menú y etiqueta en Movimientos.

**Tech Stack:** Go 1.26 (`net/http`, `database/sql`, `lib/pq`), PostgreSQL 17, Next.js 15 / React 19 / TypeScript, Tailwind v4 y los componentes de `components/ui`.

**Spec:** `docs/superpowers/specs/2026-11-28-ordenes-compra-design.md`

## Global Constraints

- **No hacer commit ni push**: el usuario sube los cambios. Donde la plantilla diría "Commit", se deja el árbol listo y se pasa a la siguiente tarea.
- No tocar la base local `tienda-cocis-db` ni EC2 (tienen datos reales). Las pruebas de integración se corren solo en un contenedor desechable `postgres:17-alpine` en el puerto 55432 con `init.sql` + 001 + 002 + 003 + 004. Los puertos 3000 y 8080 están ocupados: usar 8090 (backend) y 3010 (frontend).
- Sin dependencias nuevas (ni Go ni npm). Los íconos nuevos se dibujan en línea en `components/icons.tsx`, como los demás (trazos de Lucide).
- Estados exactos: `borrador`, `enviada`, `recibida`, `cancelada`. Transiciones: borrador → {enviada, cancelada}; enviada → {recibida, cancelada}.
- La recepción ingresa exactamente la cantidad pedida (sin estrategia por volumen), en el almacén de destino, con el usuario de la sesión como responsable.
- Precio de compra `NUMERIC(12,2)`, ≥ 0; subtotal y total redondeados a 2 decimales. El precio se prellena con `precioUnidad` y no modifica el producto.
- Fechas y horas en UTC (`time.Now().UTC()`); `fechaCreacion` es `TIMESTAMP` y la interfaz muestra la fecha local. `fechaEsperada` es `DATE` opcional ("" en JSON = sin fecha).
- Número visible `OC-` + 4 dígitos (`OC-0001`) a partir de la columna `numero SERIAL`.
- Permisos: recurso `compras`; administrador y almacenero sí, repartidor 403 y sin entrada en el menú. Las escrituras siguen exigiendo JSON (415).
- Errores de negocio con `domain.Invalido` / `NoEncontrado` / `Conflicto` → 400 / 404 / 409. Mensajes en español, sin tildes en el backend (como los actuales) y con tildes en la interfaz.

## Review Focus

1. Dos personas pulsan *Recibir* sobre la misma orden a la vez: solo una lo logra, la otra recibe 409 y el stock sube una sola vez. Prueba en la Tarea 4 (`TestRecibirConcurrenteSumaUnaSolaVez`).
2. Se recibe un producto que no tiene fila de inventario en el almacén de destino: la fila se crea con la cantidad recibida. Prueba en la Tarea 4 (`TestRecibirCreaFilaDeInventarioSiNoExiste`).
3. Alguien edita o elimina una orden que otra persona acaba de enviar (pantalla desactualizada): 409 con mensaje claro, sin sobrescribir. Prueba en la Tarea 4 (`TestEditarOEliminarOrdenEnviadaEsConflicto`).
4. Se intenta eliminar un proveedor o un almacén usado en una orden: 409 «en uso». Prueba en la Tarea 4 (`TestEliminarProveedorConOrdenEsConflicto`).
5. Precios con decimales (4.50 × 3; 0.10 × 3): subtotales y total exactos a 2 decimales en la API y la interfaz. Prueba en la Tarea 2 (`TestCalcularTotalesRedondeaADosDecimales`).

---

### Task 1: Migración 004

**Files:**
- Create: `db/migrations/004_ordenes_compra.sql`
- Modify: `compose.ec2.yaml` (montar `004_ordenes_compra.sql` en `/docker-entrypoint-initdb.d/` después del 003)
- Modify: `README.md` (tabla del modelo de datos, sección 6 «Migrar una base…», comando `docker run` de la sección 7 y bloque de despliegue de la sección 8)

**Interfaces:**
- Produces: tablas `ordenes_compra`, `detalle_orden_compra`, columna `movimientos."idOrdenCompra"` e índice `movimientos_orden_idx`, exactamente como en la sección 5.1 del spec; versión `004_ordenes_compra` en `schema_migraciones`.

- [ ] **Step 1: Escribir `004_ordenes_compra.sql`** con la misma estructura que `002_entregas_stock.sql`: comprobar que existe `003_usuarios_acceso` (si no, `\echo` + `SELECT 1/0`), `\if :ya_aplicada` → mensaje «ya aplicada», y si no, `BEGIN` → DDL de la sección 5.1 del spec → `INSERT INTO schema_migraciones` → `COMMIT`. Comentario de cabecera en el mismo tono que 002.

- [ ] **Step 2: Levantar la base desechable con las cinco migraciones**

Run (Git Bash, desde la raíz del repo):
```bash
MSYS_NO_PATHCONV=1 docker run -d --name cocis-test -e POSTGRES_USER=cocis -e POSTGRES_PASSWORD=cocis123 -e POSTGRES_DB=tiendacocis -p 55432:5432 \
  -v "$PWD/db/init.sql:/docker-entrypoint-initdb.d/000_init.sql:ro" \
  -v "$PWD/db/migrations/001_logistica.sql:/docker-entrypoint-initdb.d/001_logistica.sql:ro" \
  -v "$PWD/db/migrations/002_entregas_stock.sql:/docker-entrypoint-initdb.d/002_entregas_stock.sql:ro" \
  -v "$PWD/db/migrations/003_usuarios_acceso.sql:/docker-entrypoint-initdb.d/003_usuarios_acceso.sql:ro" \
  -v "$PWD/db/migrations/004_ordenes_compra.sql:/docker-entrypoint-initdb.d/004_ordenes_compra.sql:ro" postgres:17-alpine
docker logs cocis-test 2>&1 | grep -E "Migración 00[1-4]|ERROR"
```
Expected: las cuatro líneas «Migración 00N … aplicada.» y ningún `ERROR`.

- [ ] **Step 3: Comprobar que se puede repetir**

Run: `docker exec -i cocis-test psql -v ON_ERROR_STOP=1 -U cocis -d tiendacocis < db/migrations/004_ordenes_compra.sql`
Expected: `Migración 004_ordenes_compra ya aplicada; no hay cambios.` y código de salida 0.

- [ ] **Step 4: Actualizar `compose.ec2.yaml` y `README.md`** (montaje del 004; filas `ordenes_compra` y `detalle_orden_compra` en la tabla del modelo y `idOrdenCompra` en `movimientos`; comando del 004 en las secciones 6 y 8; montaje del 004 en el `docker run` de la sección 7). Dejar la base `cocis-test` corriendo para las tareas 4 y 9.

---

### Task 2: Dominio de la orden de compra

**Files:**
- Create: `tienda-cocis-backend/internal/domain/purchase.go`
- Create: `tienda-cocis-backend/internal/domain/purchase_test.go`
- Modify: `tienda-cocis-backend/internal/domain/logistics.go` (campos de `Movimiento`)
- Modify: `tienda-cocis-backend/internal/domain/auth.go` (recurso nuevo)
- Modify: `tienda-cocis-backend/internal/domain/auth_test.go`

**Interfaces:**
- Produces:
  - `type EstadoOrden string` con `OrdenBorrador = "borrador"`, `OrdenEnviada = "enviada"`, `OrdenRecibida = "recibida"`, `OrdenCancelada = "cancelada"`.
  - `func ValidarTransicionOrden(actual, nuevo EstadoOrden) error` → `Conflicto("transicion no permitida: <actual> -> <nuevo>")`.
  - `func (e EstadoOrden) Siguientes() []EstadoOrden` (nunca nil).
  - `type DetalleOrden struct { IdProducto string "idProducto"; NombreProducto string "nombreProducto,omitempty"; Cantidad int "cantidad"; PrecioCompra float64 "precioCompra"; Subtotal float64 "subtotal" }`
  - `type OrdenCompra struct` con etiquetas JSON en camelCase: `IdOrden string`, `Numero int`, `IdProveedor string`, `NombreProveedor string (omitempty)`, `TelefonoProveedor string (omitempty)`, `IdAlmacen string`, `NombreAlmacen string (omitempty)`, `Estado EstadoOrden`, `Siguientes []EstadoOrden`, `FechaCreacion time.Time`, `FechaEsperada string` (AAAA-MM-DD o ""), `Nota string`, `IdUsuario string`, `NombreUsuario string (omitempty)`, `FechaRecepcion *time.Time`, `NombreUsuarioRecepcion string (omitempty)`, `Detalles []DetalleOrden`, `Total float64`.
  - `func (o *OrdenCompra) Normalizar() error`: recorta `IdProveedor`, `IdAlmacen`, `FechaEsperada` y `Nota`, y valida con estos mensajes: `"el proveedor y el almacen de destino son obligatorios"`, `"la fecha esperada debe tener el formato AAAA-MM-DD"`, `"la nota admite hasta 250 caracteres"` (cuenta runas), `"la orden necesita al menos un producto"`, `"cada producto necesita una cantidad mayor a cero"`, `"el precio de compra no puede ser negativo"`, `"un producto aparece dos veces en la orden"`. Todos con `Invalido`.
  - `func (o *OrdenCompra) CalcularTotales()`: `Subtotal = redondear(Cantidad × PrecioCompra)` por línea y `Total = redondear(suma de subtotales)`, con `redondear(x) = math.Round(x*100)/100`. También pone `Siguientes = Estado.Siguientes()` y `Detalles = []DetalleOrden{}` si viene nil.
  - `type SolicitudEstadoOrden struct { Estado EstadoOrden "estado"; IdUsuario string "idUsuario" }`
  - En `Movimiento`: `IdOrdenCompra *string "idOrdenCompra"` y `NumeroOrden int "numeroOrden,omitempty"`.
  - `RecursoCompras Recurso = "compras"` (sin cambiar `Puede`).

- [ ] **Step 1: Escribir las pruebas que fallan** en `purchase_test.go` y `auth_test.go`:

```go
func TestTransicionesDeOrden(t *testing.T) {
	permitidas := [][2]EstadoOrden{{OrdenBorrador, OrdenEnviada}, {OrdenBorrador, OrdenCancelada},
		{OrdenEnviada, OrdenRecibida}, {OrdenEnviada, OrdenCancelada}}
	for _, p := range permitidas { if err := ValidarTransicionOrden(p[0], p[1]); err != nil { t.Errorf("%v: %v", p, err) } }
	prohibidas := [][2]EstadoOrden{{OrdenBorrador, OrdenRecibida}, {OrdenRecibida, OrdenCancelada},
		{OrdenCancelada, OrdenEnviada}, {OrdenEnviada, OrdenBorrador}}
	for _, p := range prohibidas { if err := ValidarTransicionOrden(p[0], p[1]); err == nil { t.Errorf("%v deberia rechazarse", p) } }
	if s := OrdenRecibida.Siguientes(); s == nil || len(s) != 0 { t.Errorf("recibida.Siguientes() = %v", s) }
}

func TestNormalizarOrdenValidaCamposYLineas(t *testing.T) {
	base := func() OrdenCompra {
		return OrdenCompra{IdProveedor: " prov-1 ", IdAlmacen: "alm-principal", FechaEsperada: "2026-12-05",
			Detalles: []DetalleOrden{{IdProducto: "prod-004", Cantidad: 4, PrecioCompra: 28}}}
	}
	o := base()
	if err := o.Normalizar(); err != nil || o.IdProveedor != "prov-1" { t.Fatalf("valida: %v %q", err, o.IdProveedor) }
	casos := map[string]func(*OrdenCompra){
		"sin proveedor":   func(o *OrdenCompra) { o.IdProveedor = "" },
		"fecha invalida":  func(o *OrdenCompra) { o.FechaEsperada = "05/12/2026" },
		"nota larga":      func(o *OrdenCompra) { o.Nota = strings.Repeat("ñ", 251) },
		"sin lineas":      func(o *OrdenCompra) { o.Detalles = nil },
		"cantidad cero":   func(o *OrdenCompra) { o.Detalles[0].Cantidad = 0 },
		"precio negativo": func(o *OrdenCompra) { o.Detalles[0].PrecioCompra = -1 },
		"repetido":        func(o *OrdenCompra) { o.Detalles = append(o.Detalles, o.Detalles[0]) },
	}
	for nombre, romper := range casos {
		o := base(); romper(&o)
		var negocio *ErrorNegocio
		if err := o.Normalizar(); !errors.As(err, &negocio) || negocio.Tipo != ErrorValidacion { t.Errorf("%s: %v", nombre, err) }
	}
	sinFecha := base(); sinFecha.FechaEsperada = "  "
	if err := sinFecha.Normalizar(); err != nil || sinFecha.FechaEsperada != "" { t.Errorf("fecha vacia: %v %q", err, sinFecha.FechaEsperada) }
}

func TestCalcularTotalesRedondeaADosDecimales(t *testing.T) {
	o := OrdenCompra{Estado: OrdenBorrador, Detalles: []DetalleOrden{
		{IdProducto: "a", Cantidad: 3, PrecioCompra: 4.5}, {IdProducto: "b", Cantidad: 3, PrecioCompra: 0.1}}}
	o.CalcularTotales()
	if o.Detalles[0].Subtotal != 13.5 || o.Detalles[1].Subtotal != 0.3 || o.Total != 13.8 { t.Fatalf("%+v total=%v", o.Detalles, o.Total) }
	if len(o.Siguientes) != 2 { t.Errorf("siguientes = %v", o.Siguientes) }
}
```

En `auth_test.go`, agregar:
```go
func TestComprasSoloAdministradorYAlmacenero(t *testing.T) {
	if !Puede(RolAlmacenero, RecursoCompras, true) || !Puede(RolAdministrador, RecursoCompras, true) { t.Error("almacenero y admin deben poder") }
	if Puede(RolRepartidor, RecursoCompras, false) { t.Error("el repartidor no debe ver compras") }
}
```

- [ ] **Step 2: Correr y ver que fallan**

Run: `cd tienda-cocis-backend && go test ./internal/domain/`
Expected: FAIL de compilación (`undefined: EstadoOrden`, `RecursoCompras`…).

- [ ] **Step 3: Implementar `purchase.go`**, los dos campos de `Movimiento` y `RecursoCompras` con las firmas del bloque Interfaces. La tabla de transiciones sigue la forma de `delivery.go`.

- [ ] **Step 4: Correr y ver que pasan**

Run: `go test ./internal/domain/` → Expected: `ok`. Luego `go vet ./...` → sin salida. (`go build ./...` todavía compila porque nada usa los tipos nuevos.)

---

### Task 3: Puertos y caso de uso

**Files:**
- Modify: `tienda-cocis-backend/internal/ports/outbound.go`
- Modify: `tienda-cocis-backend/internal/ports/inbound.go`
- Create: `tienda-cocis-backend/internal/core/purchaseService.go`
- Create: `tienda-cocis-backend/internal/core/purchaseService_test.go`
- Modify: `tienda-cocis-backend/internal/core/fakes_test.go` (`fakeTx` implementa `CompraTx`; nuevo `fakeRepoOrden`)

**Interfaces:**
- Consumes: tipos de la Tarea 2.
- Produces:
  ```go
  // ports/outbound.go
  type OrdenCompraRepository interface {
      ListarOrdenes() ([]domain.OrdenCompra, error)          // más reciente primero, con líneas
      BuscarOrden(idOrden string) (*domain.OrdenCompra, error) // NoEncontrado("orden de compra no encontrada")
      GuardarOrden(orden domain.OrdenCompra) error            // cabecera + líneas; numero lo pone la base
      ModificarBorrador(orden domain.OrdenCompra) error       // Conflicto si ya no está en borrador
      BorrarBorrador(idOrden string) error                    // Conflicto si ya no está en borrador
      CambiarEstadoOrden(idOrden string, desde, hacia domain.EstadoOrden) error // rechaza hacia = recibida
  }
  type CompraTx interface {
      RecibirOrden(idOrden, idUsuario string, ahora time.Time) error // enviada -> recibida; Conflicto si no estaba enviada
      ProductosOrden(idOrden string) (idAlmacen string, detalles []domain.DetalleOrden, err error)
  }
  type Transaccion interface { InventarioTx; EntregaTx; CompraTx }

  // ports/inbound.go
  type PurchaseService interface {
      Listar() ([]domain.OrdenCompra, error)
      Obtener(idOrden string) (*domain.OrdenCompra, error)
      Crear(orden domain.OrdenCompra) (*domain.OrdenCompra, error) // orden.IdUsuario = creador (lo pone el handler)
      Actualizar(idOrden string, orden domain.OrdenCompra) (*domain.OrdenCompra, error)
      Eliminar(idOrden string) error
      CambiarEstado(idOrden string, solicitud domain.SolicitudEstadoOrden) (*domain.OrdenCompra, error)
  }
  ```
  `func NuevoServicioCompra(repo ports.OrdenCompraRepository, uow ports.UnitOfWork) ports.PurchaseService` en `core/purchaseService.go`. Todo lo que devuelve pasa por `CalcularTotales()`.

- [ ] **Step 1: Extender los dobles en `fakes_test.go`.** `fakeTx` gana `almacenOrden string`, `detallesOrden []domain.DetalleOrden` y `falloSumar bool` (si es true, `Sumar` devuelve `errors.New("fallo simulado")`). `RecibirOrden` anota `"recibir"` en `llamadas`; `ProductosOrden` devuelve `almacenOrden, detallesOrden`. `fakeRepoOrden` guarda una sola `domain.OrdenCompra` en memoria y anota en `cambiosSinTx` los estados de `CambiarEstadoOrden`.

- [ ] **Step 2: Escribir las pruebas que fallan** en `purchaseService_test.go`:

```go
func TestRecibirSumaCadaLineaYVinculaLaOrden(t *testing.T) {
	repo := &fakeRepoOrden{orden: domain.OrdenCompra{IdOrden: "oc-1", Estado: domain.OrdenEnviada}}
	tx := &fakeTx{almacenOrden: "alm-1", detallesOrden: []domain.DetalleOrden{{IdProducto: "p1", Cantidad: 4}, {IdProducto: "p2", Cantidad: 2}}}
	s := NuevoServicioCompra(repo, &fakeUoW{tx: tx})
	if _, err := s.CambiarEstado("oc-1", domain.SolicitudEstadoOrden{Estado: domain.OrdenRecibida, IdUsuario: "usr-1"}); err != nil { t.Fatal(err) }
	want := []string{"recibir", "sumar:alm-1", "mov:entrada", "sumar:alm-1", "mov:entrada"}
	if !reflect.DeepEqual(tx.llamadas, want) { t.Fatalf("llamadas = %v", tx.llamadas) }
	for _, m := range tx.movimientos {
		if m.IdOrdenCompra == nil || *m.IdOrdenCompra != "oc-1" || m.IdUsuario != "usr-1" { t.Errorf("movimiento %+v", m) }
	}
	if tx.movimientos[0].Cantidad != 4 { t.Errorf("sin bonificacion: cantidad = %d", tx.movimientos[0].Cantidad) }
}

func TestRecibirSinResponsableNoAbreTransaccion(t *testing.T) { /* IdUsuario "" -> ErrorValidacion y uow.usada == false */ }

func TestRecibirConFalloDevuelveError(t *testing.T) { /* falloSumar -> CambiarEstado devuelve error */ }

func TestEnviarYCancelarNoTocanStock(t *testing.T) {
	// borrador -> enviada y enviada -> cancelada: uow.usada == false y repo.cambiosSinTx == ["enviada", "cancelada"]
}

func TestTransicionInvalidaEsConflicto(t *testing.T) { /* borrador -> recibida: ErrorConflicto, uow.usada == false */ }

func TestCrearPoneBorradorIdYCreador(t *testing.T) {
	// Crear con IdUsuario "usr-1", Estado "recibida" en la entrada:
	// guardada.Estado == OrdenBorrador, strings.HasPrefix(guardada.IdOrden, "oc-"), guardada.IdUsuario == "usr-1", Total calculado
}
```
Las pruebas con comentario siguen el mismo estilo que la primera; las aserciones son las que indica el comentario.

- [ ] **Step 3: Correr y ver que fallan**

Run: `go test ./internal/core/` → Expected: FAIL de compilación (`undefined: NuevoServicioCompra`).

- [ ] **Step 4: Implementar los puertos y `purchaseService.go`.**
  - `Crear`: `Normalizar` → `IdOrden = generarIdentificador("oc")`, `Estado = OrdenBorrador` → `GuardarOrden` → `Obtener`. Si `IdUsuario` viene vacío: `Invalido("indica quien crea la orden")`.
  - `Actualizar`: `Normalizar` → `IdOrden = id` → `ModificarBorrador` → `Obtener`.
  - `Eliminar`: `BorrarBorrador`.
  - `CambiarEstado`: `BuscarOrden` → `ValidarTransicionOrden`. Si va a `recibida`: exige `IdUsuario` (`Invalido("indica el responsable de la recepcion")`) y luego `uow.Ejecutar` con `RecibirOrden(id, idUsuario, ahora)` primero, después `ProductosOrden` y, por cada línea, `Sumar` + `RegistrarMovimiento` (tipo `entrada`, `IdOrdenCompra: &id`, `FechaHora: ahora`, id `generarIdentificador("mov")`). Si no: `CambiarEstadoOrden(id, actual, nuevo)`. Al final devuelve `Obtener(id)`.
  - Antes de devolver una orden, llamar a `CalcularTotales()`.

- [ ] **Step 5: Correr y ver que pasan**

Run: `go test ./internal/core/ ./internal/domain/` → Expected: `ok` en ambos. `go build ./...` falla en `outbound` (a `inventarioTx` le falta `CompraTx`); lo resuelve la Tarea 4.

---

### Task 4: Repositorio SQL y recepción en la Unit of Work

**Files:**
- Create: `tienda-cocis-backend/internal/adapters/outbound/purchaseRepository.go`
- Modify: `tienda-cocis-backend/internal/adapters/outbound/movementRepository.go` (`RecibirOrden`, `ProductosOrden` en `inventarioTx`; `idOrdenCompra` en `RegistrarMovimiento`; `LEFT JOIN ordenes_compra` en `ListarMovimientos` para `numeroOrden`)
- Modify: `tienda-cocis-backend/internal/adapters/outbound/integration_test.go`

**Interfaces:**
- Consumes: puertos de la Tarea 3.
- Produces: `func NuevoRepositorioOrdenCompra(db *DatabaseConnection) ports.OrdenCompraRepository`.

- [ ] **Step 1: Escribir las pruebas de integración que fallan.** Agregar `compras ports.PurchaseService` y `proveedores ports.CatalogService[domain.Proveedor]` a `entorno` (y en `preparar`: `core.NuevoServicioCompra(outbound.NuevoRepositorioOrdenCompra(db), outbound.NuevaUnidadDeTrabajo(db))` y `core.NuevoServicioCatalogo[domain.Proveedor](outbound.NuevoRepositorioProveedor(db), "prov")`). Helper `(e *entorno) nuevaOrden(t, producto, almacen string, cantidad int, precio float64) (*domain.OrdenCompra, string /*idUsuario*/)`, que crea un proveedor propio y una orden en borrador a nombre de `usr-admin`. Pruebas:

```go
func TestRecibirOrdenSubeStockYVinculaEntradas(t *testing.T)
	// escenario(); entrada previa de 5 en origen; orden de 4 a 28.50 en origen; enviar; recibir
	// cantidad(origen) == 9; movimientos con "idOrdenCompra" = orden == 1, tipo entrada, cantidad 4
	// Obtener: Estado recibida, FechaRecepcion != nil, NombreUsuarioRecepcion != "", Total == 114
	// compras.Listar() contiene la orden con Numero > 0
	// movimientos.Listar(producto, "")[0].NumeroOrden == orden.Numero
func TestRecibirCreaFilaDeInventarioSiNoExiste(t *testing.T)
	// orden al almacén destino, sin fila previa (cantidad == -1); recibir -> cantidad(destino) == cantidad pedida
func TestRecibirDosVecesEsConflictoYNoDuplica(t *testing.T)
	// recibir, recibir otra vez -> esConflicto(err); cantidad sin cambio; un solo movimiento vinculado
func TestRecibirConcurrenteSumaUnaSolaVez(t *testing.T)
	// 5 goroutines reciben la misma orden enviada -> exactamente 1 éxito, 4 conflictos; stock sumado una vez
func TestEditarOEliminarOrdenEnviadaEsConflicto(t *testing.T)
	// enviar; Actualizar -> esConflicto; Eliminar -> esConflicto; la orden sigue con sus líneas originales
func TestEditarBorradorReemplazaLineasYFechaVaciaEsNull(t *testing.T)
	// Actualizar con otra cantidad y FechaEsperada "" -> Obtener devuelve la línea nueva y FechaEsperada == ""
	// SELECT "fechaEsperada" IS NULL == true
func TestEliminarBorradorBorraLineas(t *testing.T)
	// Eliminar -> Obtener da NoEncontrado; count(*) en detalle_orden_compra de esa orden == 0
func TestEliminarProveedorConOrdenEsConflicto(t *testing.T)
	// proveedores.Eliminar(idProveedor de la orden) -> esConflicto; almacenes.Eliminar(almacen) -> esConflicto
func TestCancelarOrdenEnviadaNoTocaStock(t *testing.T)
	// enviar; cancelar -> cantidad sin cambio y 0 movimientos vinculados
```

- [ ] **Step 2: Correr y ver que fallan**

Run (Git Bash): `cd tienda-cocis-backend && TEST_DATABASE_URL="postgres://cocis:cocis123@localhost:55432/tiendacocis?sslmode=disable" go test -count=1 ./internal/adapters/outbound/`
Expected: FAIL de compilación (`undefined: outbound.NuevoRepositorioOrdenCompra`).

- [ ] **Step 3: Implementar el repositorio y la parte de la transacción.**
  - `consultar(idOrden string)` con dos consultas, como `RepositorioEntrega.consultar`: cabecera con `JOIN` a proveedores, almacenes y usuarios (`LEFT JOIN` para el receptor), `COALESCE(to_char("fechaEsperada", 'YYYY-MM-DD'), '')`, `ORDER BY "numero" DESC`; luego las líneas con `p."nombreProducto"` y `"precioCompra"` (escaneado a `float64`), ordenadas por nombre de producto.
  - `GuardarOrden` y `ModificarBorrador` en una `sql.Tx`. `ModificarBorrador` hace `SELECT "estado" … FOR UPDATE`: si no hay fila, `NoEncontrado("orden de compra no encontrada")`; si no es `borrador`, `Conflicto("solo se puede editar una orden en borrador")`. Luego `UPDATE` de la cabecera, `DELETE` de las líneas e `INSERT` de las nuevas. `FechaEsperada` "" → `NULL`. Los errores pasan por `traducirError`.
  - `BorrarBorrador`: `DELETE … WHERE "idOrden" = $1 AND "estado" = 'borrador'`; si afecta 0 filas, distinguir con `BuscarOrden` entre `NoEncontrado` y `Conflicto("solo se puede eliminar una orden en borrador")`.
  - `CambiarEstadoOrden`: si `hacia == OrdenRecibida`, `Invalido("la recepcion se registra con su Unit of Work")`. Si no, `UPDATE … WHERE "estado" = desde`; 0 filas → `Conflicto("la orden cambio de estado; vuelve a consultarla")`.
  - En `inventarioTx`: `RecibirOrden` hace un solo `UPDATE ordenes_compra SET "estado"='recibida', "fechaRecepcion"=$2, "idUsuarioRecepcion"=$3 WHERE "idOrden"=$1 AND "estado"='enviada'`; 0 filas → `Conflicto("la orden ya no esta enviada; vuelve a consultarla")`. `ProductosOrden` lee `"idAlmacen"` y las líneas con `t.tx`. `RegistrarMovimiento` agrega `"idOrdenCompra"` como décimo parámetro. `ListarMovimientos` agrega `m."idOrdenCompra", COALESCE(oc."numero", 0)` con `LEFT JOIN ordenes_compra oc ON oc."idOrden" = m."idOrdenCompra"`.

- [ ] **Step 4: Correr y ver que pasan**

Run: el mismo comando del Step 2, y después `go test ./...` sin `TEST_DATABASE_URL`.
Expected: `ok` en todos los paquetes; las pruebas de integración anteriores siguen pasando.

---

### Task 5: API HTTP, permisos y arranque

**Files:**
- Create: `tienda-cocis-backend/internal/adapters/inbound/purchaseHandler.go`
- Modify: `tienda-cocis-backend/internal/adapters/inbound/authHandler.go` (entrada `{"/api/purchase-orders", domain.RecursoCompras}` en `recursos`)
- Modify: `tienda-cocis-backend/internal/adapters/inbound/authHandler_test.go` (`fakeCompras` y registro en `nuevoServidorPrueba`)
- Modify: `tienda-cocis-backend/cmd/server/main.go`
- Modify: `tienda-cocis-backend/internal/adapters/outbound/database.go` (`verificarEsquema`)
- Modify: `README.md` (filas de `/api/purchase-orders` en la tabla de la API y fila de Compras en la tabla de roles)

**Interfaces:**
- Consumes: `ports.PurchaseService` (Tarea 3) y `outbound.NuevoRepositorioOrdenCompra` (Tarea 4).
- Produces: `func RegistrarCompras(mux *http.ServeMux, servicio ports.PurchaseService)` con estas rutas: `GET /api/purchase-orders`, `GET /api/purchase-orders/{id}`, `POST /api/purchase-orders` (201), `PUT /api/purchase-orders/{id}`, `DELETE /api/purchase-orders/{id}` (`{"mensaje":"orden eliminada"}`) y `POST /api/purchase-orders/{id}/estado`. En `POST` (crear) y en `…/estado`, `IdUsuario` sale de `usuarioODenegar` e ignora lo que traiga el cuerpo.

- [ ] **Step 1: Escribir las pruebas que fallan** en `authHandler_test.go`:

```go
func TestRepartidorNoVeCompras(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("GET", "/api/purchase-orders", "t-rep", ""); w.Code != http.StatusForbidden { t.Fatalf("codigo = %d, se esperaba 403", w.Code) }
}
func TestCompraSinJSONDa415(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("POST", "/api/purchase-orders/oc-1/estado", "t-alm", "x", "Content-Type", "text/plain"); w.Code != http.StatusUnsupportedMediaType { t.Fatalf("codigo = %d", w.Code) }
}
func TestCreadorYResponsableDeCompraSalenDeLaSesion(t *testing.T) {
	s := nuevoServidorPrueba()
	s.pedir("POST", "/api/purchase-orders", "t-alm", `{"idUsuario":"otro","idProveedor":"p","idAlmacen":"a","detalles":[]}`)
	s.pedir("POST", "/api/purchase-orders/oc-1/estado", "t-alm", `{"estado":"recibida","idUsuario":"otro"}`)
	// s.compras.creada.IdUsuario == "usr-alm" && s.compras.solicitud.IdUsuario == "usr-alm"
}
```
(`t-alm` corresponde a `usr-alm` en `usuariosPorToken`; `fakeCompras` guarda la última orden creada en `creada` y la última solicitud en `solicitud`.)

- [ ] **Step 2: Correr y ver que fallan**

Run: `go test ./internal/adapters/inbound/` → Expected: FAIL de compilación (`undefined: RegistrarCompras`).

- [ ] **Step 3: Implementar `purchaseHandler.go`** con el mismo esquema que `RegistrarEntregas`, agregar la entrada en `recursos` y conectarlo en `main.go`: `inbound.RegistrarCompras(enrutador, core.NuevoServicioCompra(outbound.NuevoRepositorioOrdenCompra(conexionDB), unidadDeTrabajo))`. En `outbound/database.go`, agregar `"004_ordenes_compra"` al arreglo de `verificarEsquema`.

- [ ] **Step 4: Correr y ver que pasan**

Run: `go vet ./... && go test ./...` y luego, con `TEST_DATABASE_URL`, `go test -count=1 ./...`.
Expected: `ok` en todos los paquetes.

---

### Task 6: Base del frontend (tipos, servicio, permisos, menú e íconos)

**Files:**
- Modify: `tienda-cocis-frontend/types/index.ts`
- Create: `tienda-cocis-frontend/services/purchaseService.ts`
- Modify: `tienda-cocis-frontend/lib/permisos.ts`
- Modify: `tienda-cocis-frontend/lib/format.ts`
- Modify: `tienda-cocis-frontend/components/icons.tsx`
- Modify: `tienda-cocis-frontend/components/shell.tsx`

**Interfaces:**
- Consumes: el JSON de la Tarea 5.
- Produces:
  - Tipos: `EstadoOrden = "borrador" | "enviada" | "recibida" | "cancelada"`, `DetalleOrden { idProducto; nombreProducto?; cantidad; precioCompra; subtotal? }`, `OrdenCompra` (los mismos campos que el struct de Go; `fechaCreacion: string`, `fechaRecepcion: string | null`), `OrdenCompraEntrada = { idProveedor; idAlmacen; fechaEsperada: string; nota: string; detalles: { idProducto; cantidad; precioCompra }[] }`. En `Movimiento`: `idOrdenCompra: string | null; numeroOrden?: number`.
  - `services/purchaseService.ts`: `obtenerOrdenes(): Promise<OrdenCompra[]>` (null → []), `obtenerOrden(id)`, `crearOrden(datos: OrdenCompraEntrada)`, `actualizarOrden(id, datos)`, `eliminarOrden(id)`, `cambiarEstadoOrden(id, estado: EstadoOrden)`. Todas usan `peticionApi` y `encodeURIComponent(id)`, como `logisticsService.ts`.
  - `lib/format.ts`: `numeroOrden(n: number): string` → `"OC-" + String(n).padStart(4, "0")`.
  - `lib/permisos.ts`: `"compras"` en `Recurso` y `["/purchases", "compras"]` en `RECURSO_DE_RUTA`.
  - Íconos `compras` (Lucide `clipboard-list`) e `imprimir` (Lucide `printer`).
  - `shell.tsx`: contador `"ordenesPorRecibir"`. En el grupo Logística, antes de Entregas: `{ ruta: "/purchases", texto: "Compras", icono: "compras", contador: "ordenesPorRecibir" }`. El resumen pide `obtenerOrdenes()` solo si `puede(rol, "compras", false)` y cuenta `estado === "enviada"`.

- [ ] **Step 1: Implementar los seis archivos** con las firmas de arriba.

- [ ] **Step 2: Verificar los tipos**

Run: `cd tienda-cocis-frontend && npm run type-check`
Expected: sin errores. (`/purchases` todavía no existe; el enlace del menú daría 404 hasta la Tarea 7.)

---

### Task 7: Página de Compras

**Files:**
- Create: `tienda-cocis-frontend/app/purchases/page.tsx` (lista, pestañas, acciones)
- Create: `tienda-cocis-frontend/components/purchaseForm.tsx` (`Drawer` de crear y editar)

**Interfaces:**
- Consumes: Tarea 6, `components/ui` (`PageHeader`, `Card`, `Segmented`, `Input`, `Select`, `Badge`, `Button`, `IconButton`, `Drawer`, `ConfirmModal`, `Pagination`/`usePaginacion`, `EmptyState`, `SkeletonRows`, `useToast`), `useResumen().recargar`, `soles`, `fechaSimple`, `fechaHora`, `descargarCSV`, `obtenerProductos` (`services/productService.ts`) y `proveedorService.listar()` / `almacenService.listar()` (`services/catalogService.ts`).
- Produces: `export default function PurchaseForm(props: { abierto: boolean; orden: OrdenCompra | null; inicial?: { idProducto: string; idAlmacen: string; cantidad: number }; productos: Producto[]; proveedores: Proveedor[]; almacenes: Almacen[]; onCerrar: () => void; onGuardada: (o: OrdenCompra) => void })`.

- [ ] **Step 1: Implementar `purchaseForm.tsx`.** Campos: proveedor, almacén de destino, fecha esperada (`type="date"`), nota (máx. 250) y líneas (producto, cantidad, precio de compra prellenado con `precioUnidad` al elegir el producto, subtotal), con el total con `soles()`. El selector de productos muestra los de `proveedor.productos`; si está vacío, muestra todos con el `Alert` «Este proveedor no tiene productos asociados; se muestran todos». Si llega `inicial`, se preselecciona el primer proveedor por nombre cuyo `productos` incluya ese producto, más el almacén y una línea con esa cantidad. Al guardar, llama a `crearOrden` o a `actualizarOrden` y muestra el error de la API en el panel.

- [ ] **Step 2: Implementar `app/purchases/page.tsx`** con la misma estructura que `app/deliveries/page.tsx`:
  - `PageHeader` «Órdenes de compra» con los botones *Exportar* (CSV: N.º, fecha, proveedor, almacén, estado, total) y *Nueva orden*.
  - `Segmented` con Todas / Borrador / Enviada / Recibida / Cancelada y su cantidad, búsqueda por proveedor y paginación de 10.
  - Columnas: N.º (`numeroOrden`), proveedor, almacén, fecha esperada (`Badge` «Atrasada» si está enviada y la fecha es anterior a hoy local), total, estado (`Badge`: borrador neutro, enviada info, recibida éxito, cancelada peligro) y acciones.
  - Acciones según `siguientes` y estado: *Enviar*; *Recibir* (`ConfirmModal` que lista «N unidades de X» y el almacén); *Cancelar* (`ConfirmModal`); *Editar* y *Eliminar* solo en borrador; *Imprimir* (enlace a `/purchases/{id}/imprimir`).
  - Después de cada cambio: `toast`, volver a cargar la lista y llamar a `recargar()` del resumen.
  - Al cargar, si la URL trae `?nuevo=1&producto=…&almacen=…&cantidad=…`, abre el formulario con `inicial` (cantidad mínima 1).

- [ ] **Step 3: Verificar**

Run: `npm run type-check && npm run build`
Expected: compila; `/purchases` aparece en la lista de rutas del build.

---

### Task 8: Vista imprimible, botón Pedir y etiqueta en Movimientos

**Files:**
- Create: `tienda-cocis-frontend/app/purchases/[id]/imprimir/page.tsx`
- Modify: `tienda-cocis-frontend/app/globals.css` (bloque `@media print`)
- Modify: `tienda-cocis-frontend/app/page.tsx` (botón *Pedir* en «Reponer pronto», hoy en la línea ~158)
- Modify: `tienda-cocis-frontend/app/movements/page.tsx` (etiqueta y columna CSV)

**Interfaces:**
- Consumes: `obtenerOrden`, `numeroOrden`, `soles`, el ícono `imprimir` y `public/logo.svg`.

- [ ] **Step 1: Vista imprimible.** Con `params: Promise<{ id: string }>` y `use(params)`, como `app/inventory/[id]/page.tsx`. Muestra el logo y «TiendaCocis», «Orden de compra OC-0001», fecha de emisión (local), fecha esperada, estado, proveedor (nombre y teléfono), almacén de destino, tabla (producto, cantidad, precio, subtotal), total, nota y «Creada por». Botones *Imprimir* (`window.print()`) y *Volver* dentro de un contenedor con la clase `solo-pantalla`.

- [ ] **Step 2: `@media print` en `globals.css`:** ocultar `.sidebar`, `.sidebar-backdrop`, `.topbar` y `.solo-pantalla`; `.app-main` sin margen ni relleno lateral; fondo blanco.

- [ ] **Step 3: Botón Pedir.** En «Reponer pronto», reemplazar el `Link` de *Registrar entrada* por *Pedir* (ícono `compras`) hacia `/purchases?nuevo=1&producto=${i.idProducto}&almacen=${i.idAlmacen}&cantidad=${Math.max(1, i.stockMin - i.stock)}`. Mostrarlo solo si `puede(rol, "compras", true)`.

- [ ] **Step 4: Movimientos.** Si `m.idOrdenCompra`, el texto descriptivo dice `Compra ${numeroOrden(m.numeroOrden ?? 0)} · ${m.nombreAlmacen}`, con el ícono `compras` en el lugar del de entrega. Agregar la columna `idOrdenCompra` al CSV.

- [ ] **Step 5: Verificar**

Run: `npm run type-check && npm run build` → Expected: compila, con `/purchases/[id]/imprimir` entre las rutas.

---

### Task 9: Verificación de punta a punta

**Files:** ninguno nuevo (solo se corrige lo que falle).

- [ ] **Step 1: Todas las pruebas del backend contra la base desechable**

Run: `cd tienda-cocis-backend && TEST_DATABASE_URL="postgres://cocis:cocis123@localhost:55432/tiendacocis?sslmode=disable" go test -count=1 ./...`
Expected: `ok` en `domain`, `core`, `adapters/inbound` y `adapters/outbound`.

- [ ] **Step 2: Levantar backend y frontend en puertos alternativos** (en segundo plano)

```bash
cd tienda-cocis-backend && PORT=8090 DATABASE_URL="postgres://cocis:cocis123@localhost:55432/tiendacocis?sslmode=disable" ADMIN_PASSWORD_INICIAL='<clave de prueba de 8+ caracteres>' go run ./cmd/server
cd tienda-cocis-frontend && BACKEND_URL=http://localhost:8090 npx next dev -p 3010
```
Expected: el log del backend no avisa de migraciones pendientes; `curl -s localhost:8090/api/health` → `{"estado":"ok"}`.

- [ ] **Step 3: Recorrido en el navegador del panel** (`http://localhost:3010`, entrando como `admin@tiendacocis.local`):
  1. En Proveedores, asociar `Rollo de Film Stretch Embalaje 50cm` a un proveedor de prueba.
  2. En el Inicio, «Reponer pronto» → *Pedir* en el film stretch → el formulario abre con el proveedor, el almacén y la cantidad 4 → guardar.
  3. Menú «Compras» con la orden OC-0001 en Borrador → *Enviar* → el contador del menú muestra 1.
  4. *Imprimir* → la vista se ve limpia y la vista previa de impresión no muestra el menú.
  5. *Recibir* → toast; el contador vuelve a 0; en el Inicio, el film stretch sale de «Reponer pronto» (stock 10 ≥ 10); en Movimientos aparece «Compra OC-0001 · Almacén principal».
  6. Una segunda orden en Borrador → *Eliminar*; una tercera Enviada → *Cancelar* → el stock no cambia.
  7. Entrar con un repartidor de prueba: «Compras» no aparece y `/purchases` muestra la página sin permiso.
  8. La consola del navegador no muestra errores.

- [ ] **Step 4: Limpiar.** Detener los procesos de 8090 y 3010, y `docker rm -f cocis-test`. El árbol queda sin confirmar en git, para que el usuario lo suba.
