# Login con roles — plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Cada persona entra con su cuenta (correo y contraseña), el responsable sale de la sesión y la API aplica permisos fijos por rol (administrador, almacenero, repartidor).

**Architecture:** Sesión guardada en PostgreSQL (tabla `sesiones` con el hash del código; cookie `HttpOnly`). Un middleware HTTP resuelve la sesión y aplica `domain.Puede`; los servicios de `core` hacen login, sesiones y gestión de usuarios con bcrypt. El frontend consulta `/api/auth/me`, filtra el menú y manda a `/login`; Next reenvía `/api` al backend para que todo vaya por el mismo origen.

**Tech Stack:** Go 1.23 (`net/http`, `database/sql`, `lib/pq`, nuevo `golang.org/x/crypto/bcrypt`), PostgreSQL 17, Next.js 15 / React 19 / TypeScript, Caddy.

**Spec:** `docs/superpowers/specs/2026-11-28-login-roles-design.md`

## Global Constraints

- **No hacer commit ni push**: el usuario sube los cambios. Donde la plantilla diría "Commit", aquí se deja el árbol listo y se pasa a la siguiente tarea.
- No tocar la base local `tienda-cocis-db` (datos reales). Pruebas de integración solo en un contenedor desechable `postgres:17-alpine` con `init.sql` + 001 + 002 + 003 (puerto 55432, como en las pruebas de 002).
- Roles exactos: `administrador`, `almacenero`, `repartidor`.
- Cookie `cocis_sesion`: `HttpOnly`, `SameSite=Lax`, `Path=/`, vence en 12 h fijas; `Secure` si `X-Forwarded-Proto: https`, `r.TLS != nil` o `COOKIE_SECURE=true`.
- Código de sesión: 32 bytes de `crypto/rand` en base64url sin relleno; en la base, SHA-256 en hex.
- Contraseña: mínimo 8 caracteres; bcrypt con `bcrypt.DefaultCost` (las pruebas pueden bajarlo a `bcrypt.MinCost`).
- Error de login único: `correo o contraseña incorrectos` (401), también para usuario inactivo o sin contraseña.
- Variables nuevas: `ADMIN_PASSWORD_INICIAL`, `COOKIE_SECURE`, `BACKEND_URL` (solo frontend en desarrollo).
- Rutas públicas: solo `GET /api/health` y `POST /api/auth/login`.
- Sin sesión → 401; sin permiso → 403; `POST`/`PUT`/`DELETE` sin `Content-Type: application/json` → 415.
- Se quita el CORS `*`. Todo en español, con el tono y estilo actuales (tokens de `globals.css`, componentes de `components/ui`).

## Review Focus

1. Un usuario desactivado o con el rol cambiado mientras tiene la sesión abierta: su siguiente petición da 401 (desactivado) o se evalúa con el rol nuevo. Prueba en la Tarea 6.
2. Correo con mayúsculas o espacios al iniciar sesión: debe encontrar la cuenta igual que al crearla (se normaliza con `TrimSpace` + `ToLower`). Prueba en la Tarea 4.
3. Usuarios existentes sin contraseña tras la migración: el login responde el mismo error genérico, sin revelar que la cuenta existe. Prueba en la Tarea 4.
4. El último administrador activo intenta quitarse el rol, desactivarse o borrarse (o un administrador se desactiva a sí mismo): 409 y nada cambia. Prueba en la Tarea 4.
5. Un formulario de otro sitio envía `POST` sin JSON con la cookie: 415 antes de tocar nada. Prueba en la Tarea 5.

---

### Task 1: Migración 003 y montajes

**Files:**
- Create: `db/migrations/003_usuarios_acceso.sql`
- Modify: `docker-compose.yml`, `compose.ec2.yaml` (montaje en `docker-entrypoint-initdb.d`, tras 002)
- Modify: `tienda-cocis-backend/internal/adapters/outbound/database.go` (`verificarEsquema` incluye `003_usuarios_acceso`)

**Interfaces:**
- Produces: columnas `usuarios."rol"` (`VARCHAR(20) NOT NULL DEFAULT 'almacenero'`, CHECK en los tres roles), `usuarios."claveHash"` (`TEXT NULL`), `usuarios."activo"` (`BOOLEAN NOT NULL DEFAULT TRUE`); tabla `sesiones("idSesion" VARCHAR(64) PK, "idUsuario" VARCHAR(64) NOT NULL REFERENCES usuarios ON DELETE CASCADE, "creada" TIMESTAMP NOT NULL, "expira" TIMESTAMP NOT NULL)` + índice `sesiones_usuario_idx`; versión `003_usuarios_acceso`.

- [ ] **Step 1: Escribir la migración** copiando la estructura de `002_entregas_stock.sql`: comprobar que 002 está aplicada (si no, error), salir con aviso si 003 ya está, `BEGIN`…`COMMIT`, `UPDATE usuarios SET "rol"='administrador' WHERE "idUsuario"='usr-admin'`, insertar la versión. Los `TIMESTAMP` se guardan en UTC como el resto del código.
- [ ] **Step 2: Probar en contenedor desechable con datos viejos**: levantar `postgres:17-alpine` en 55432 con `init.sql` + 001 + 002, insertar un usuario extra, aplicar 003 dos veces.
  Expected: primera vez `Migración 003_usuarios_acceso aplicada.`; segunda, "ya aplicada"; `usr-admin` = administrador, el extra = almacenero con `claveHash` NULL y `activo` = true.
- [ ] **Step 3: Probar volumen nuevo** con los cuatro archivos montados en `docker-entrypoint-initdb.d`.
  Expected: `schema_migraciones` tiene 001, 002 y 003.

### Task 2: Dominio — roles, permisos y errores

**Files:**
- Create: `tienda-cocis-backend/internal/domain/auth.go`, `tienda-cocis-backend/internal/domain/auth_test.go`
- Modify: `internal/domain/errors.go`, `internal/domain/logistics.go` (`Usuario`)

**Interfaces:**
- Produces:
  - `type Rol string`; `RolAdministrador = "administrador"`, `RolAlmacenero = "almacenero"`, `RolRepartidor = "repartidor"`; `func (r Rol) Valido() bool`.
  - `type Recurso string`; `RecursoUsuarios, RecursoProductos, RecursoInventario, RecursoMovimientos, RecursoProveedores, RecursoAlmacenes, RecursoTransportes, RecursoEntregas` (valores `"usuarios"`, `"productos"`, …).
  - `func Puede(rol Rol, recurso Recurso, escribir bool) bool`.
  - `func PuedeCambiarEstado(rol Rol, hacia EstadoEntrega) bool`.
  - `Usuario` gana `Rol Rol json:"rol"`, `Activo bool json:"activo"`, `ClaveHash string json:"-"`.
  - `type SolicitudUsuario struct { Nombre, Correo string; Rol Rol; Activo *bool; Clave string }` (JSON `nombre`, `correo`, `rol`, `activo`, `clave`); `func (s *SolicitudUsuario) Normalizar(exigirClave bool) error`.
  - `func ValidarClave(clave string) error` (mínimo 8 → `Invalido("la contraseña debe tener al menos 8 caracteres")`).
  - `errors.go`: `ErrorNoAutorizado`, `ErrorProhibido` en `TipoError`; `func NoAutorizado(m string) error`, `func Prohibido(m string) error`.

- [ ] **Step 1: Escribir las pruebas que fallan** en `auth_test.go`:
  - `TestPuedePorRol`: tabla con todos los recursos × {lectura, escritura} × 3 roles. Administrador: todo `true`. Almacenero: todo `true` salvo `RecursoUsuarios` (lectura y escritura `false`). Repartidor: solo `(RecursoEntregas, false)` `true`; el resto `false`. Un rol desconocido (`Rol("x")`): todo `false`.
  - `TestPuedeCambiarEstado`: repartidor solo `Entregada` → `true` (`EnTransito`, `Cancelada`, `Asignada` → `false`); almacenero y administrador → `true` para todos; rol desconocido → `false`.
  - `TestSolicitudUsuarioNormalizar`: `"  Ana@X.PE "` queda `"ana@x.pe"`; nombre vacío → error de validación; rol `"jefe"` → error; rol vacío → `RolAlmacenero`; `exigirClave=true` con clave de 7 caracteres → error; `exigirClave=false` con clave vacía → sin error.
- [ ] **Step 2: Correr** `go test ./internal/domain/ -run 'TestPuede|TestSolicitudUsuario'`. Expected: FAIL (no compila: tipos sin definir).
- [ ] **Step 3: Implementar** los tipos y funciones de arriba. `Usuario.Normalizar` existente sigue normalizando nombre y correo.
- [ ] **Step 4: Correr** `go test ./internal/domain/`. Expected: PASS (incluidas las pruebas anteriores).

### Task 3: Puertos y repositorios SQL de usuarios y sesiones

**Files:**
- Modify: `internal/ports/inbound.go`, `internal/ports/outbound.go`
- Create: `internal/adapters/outbound/userRepository.go`, `internal/adapters/outbound/sessionRepository.go`
- Modify: `internal/adapters/outbound/catalogRepository.go` (se elimina `NuevoRepositorioUsuario`)

**Interfaces:**
- Consumes: `domain.Usuario`, `domain.Rol` (Tarea 2); `traducirError`, `exigirFila` (existentes).
- Produces (outbound):
  ```go
  type UsuarioRepository interface {
      ListarUsuarios() ([]domain.Usuario, error)              // sin ClaveHash
      BuscarUsuario(idUsuario string) (*domain.Usuario, error) // NoEncontrado si no existe
      BuscarPorCorreo(correo string) (*domain.Usuario, error)  // incluye ClaveHash; NoEncontrado si no existe
      GuardarUsuario(u domain.Usuario) error                   // inserta con ClaveHash
      ModificarUsuario(u domain.Usuario) error                 // nombre, correo, rol, activo
      CambiarClave(idUsuario, claveHash string) error
      BorrarUsuario(idUsuario string) error
      ContarAdministradoresActivos() (int, error)
      HayAdministradorConClave() (bool, error)                 // activo y con claveHash no nulo
  }
  type SesionRepository interface {
      CrearSesion(idSesion, idUsuario string, creada, expira time.Time) error
      UsuarioDeSesion(idSesion string, ahora time.Time) (*domain.Usuario, error) // no vencida y usuario activo; NoAutorizado si no
      BorrarSesion(idSesion string) error
      BorrarSesionesDe(idUsuario string) error
      BorrarVencidas(ahora time.Time) error
  }
  ```
- Produces (inbound):
  ```go
  type AuthService interface {
      IniciarSesion(correo, clave string) (token string, usuario *domain.Usuario, err error)
      CerrarSesion(token string) error
      UsuarioDeSesion(token string) (*domain.Usuario, error)
      CambiarClave(idUsuario, claveActual, claveNueva string) error
      AsegurarAdministrador(claveInicial string) error
  }
  type UserService interface {
      Listar() ([]domain.Usuario, error)
      Crear(s domain.SolicitudUsuario) (*domain.Usuario, error)
      Actualizar(idActor, idUsuario string, s domain.SolicitudUsuario) (*domain.Usuario, error)
      RestablecerClave(idUsuario, claveNueva string) error
      Eliminar(idActor, idUsuario string) error
  }
  ```
- Constructores: `outbound.NuevoRepositorioUsuarios(db *DatabaseConnection) ports.UsuarioRepository`, `outbound.NuevoRepositorioSesiones(db *DatabaseConnection) ports.SesionRepository`.

- [ ] **Step 1: Implementar** ambos repositorios con consultas parametrizadas. `claveHash` NULL se lee con `sql.NullString`. Correo duplicado → conflicto vía `traducirError` (como hoy).
- [ ] **Step 2: Compilar** `go build ./... && go vet ./...`. Expected: sin errores (el uso real y las pruebas llegan en las Tareas 4–6; `main.go` y la prueba de integración se ajustan en las Tareas 5 y 6, así que si `go build` falla solo por `NuevoRepositorioUsuario` en esos dos archivos, se deja anotado y se resuelve allí).

### Task 4: Servicios de autenticación y usuarios (core)

**Files:**
- Create: `internal/core/authService.go`, `internal/core/userService.go`, `internal/core/authService_test.go`, `internal/core/userService_test.go`
- Modify: `internal/core/fakes_test.go` (fakes en memoria de `UsuarioRepository` y `SesionRepository`)
- Modify: `go.mod`/`go.sum` (`go get golang.org/x/crypto/bcrypt`)

**Interfaces:**
- Consumes: puertos de la Tarea 3; `domain.*` de la Tarea 2; `generarIdentificador("usr")`.
- Produces: `core.NuevoServicioAuth(usuarios ports.UsuarioRepository, sesiones ports.SesionRepository, ahora func() time.Time) ports.AuthService`; `core.NuevoServicioUsuarios(usuarios ports.UsuarioRepository, sesiones ports.SesionRepository) ports.UserService`; `const DuracionSesion = 12 * time.Hour`; `var costoBcrypt = bcrypt.DefaultCost`; `func hashToken(token string) string` (SHA-256 hex).

- [ ] **Step 1: Escribir las pruebas que fallan** (con `costoBcrypt = bcrypt.MinCost` en un `init` de prueba y reloj fijo):
  - `TestIniciarSesionCorrecta`: usuario activo con clave `"clave123"` → token no vacío, la sesión guardada tiene `idSesion == hashToken(token)` (≠ token) y `expira == ahora + 12h`.
  - `TestIniciarSesionNormalizaCorreo`: login con `"  ADMIN@TiendaCocis.local "` encuentra `admin@tiendacocis.local`.
  - `TestIniciarSesionErrorGenerico`: clave incorrecta, correo inexistente, usuario inactivo y usuario sin `ClaveHash` → los cuatro devuelven `NoAutorizado` con mensaje exacto `correo o contraseña incorrectos`.
  - `TestIniciarSesionBorraVencidas`: el fake registra la llamada a `BorrarVencidas(ahora)`.
  - `TestCerrarSesionBorraPorHash`.
  - `TestCambiarClave`: actual incorrecta → `Invalido`; nueva de 7 caracteres → `Invalido`; correcta → el hash cambia y la vieja ya no sirve.
  - `TestAsegurarAdministrador`: sin admin con clave y `claveInicial` no vacía → `usr-admin` queda con hash válido y `Activo = true`; si ya hay admin con clave → no cambia nada; `claveInicial` vacía → no cambia nada y no da error.
  - `TestCrearUsuario`: sin clave → `Invalido`; correcto → id con prefijo `usr-`, hash bcrypt guardado, `Activo = true` por defecto.
  - `TestUltimoAdministradorProtegido`: con un solo admin activo, `Actualizar` a rol almacenero, `Actualizar` con `Activo=false` y `Eliminar` → `Conflicto` y el repositorio no cambia; con dos admins, quitarle el rol a uno funciona.
  - `TestAdministradorNoSeDesactivaASiMismo`: `Actualizar(idActor == idUsuario, Activo=false)` → `Conflicto` aunque haya otros admins.
  - `TestDesactivarYRestablecerBorranSesiones`: `Actualizar` con `Activo=false` y `RestablecerClave` llaman a `BorrarSesionesDe(id)`.
- [ ] **Step 2: Correr** `go test ./internal/core/`. Expected: FAIL (no compila).
- [ ] **Step 3: Implementar** ambos servicios. El token se genera con `crypto/rand` (32 bytes, `base64.RawURLEncoding`). `Actualizar` conserva la clave (la `Clave` de la solicitud se ignora). `Activo == nil` en `Actualizar` conserva el valor actual.
- [ ] **Step 4: Correr** `go test ./internal/core/`. Expected: PASS (incluidas las pruebas existentes de entregas y movimientos).

### Task 5: Adaptador HTTP — middleware, rutas nuevas y responsable de la sesión

**Files:**
- Create: `internal/adapters/inbound/authHandler.go` (middleware, login/logout/me/password, health, contexto)
- Create: `internal/adapters/inbound/userHandler.go`
- Create: `internal/adapters/inbound/authHandler_test.go`
- Modify: `internal/adapters/inbound/http.go` (`responderErrorDe` mapea `ErrorNoAutorizado`→401 y `ErrorProhibido`→403)
- Modify: `internal/adapters/inbound/logisticsHandler.go` (movimientos y estado usan el usuario de la sesión; estado comprueba `PuedeCambiarEstado`)
- Modify: `cmd/server/main.go`

**Interfaces:**
- Consumes: `ports.AuthService`, `ports.UserService` (Tarea 3), `domain.Puede`, `domain.PuedeCambiarEstado`.
- Produces:
  - `func ProtegerAPI(siguiente http.Handler, auth ports.AuthService) http.Handler`
  - `func UsuarioDe(r *http.Request) (*domain.Usuario, bool)`
  - `func RegistrarAuth(mux *http.ServeMux, auth ports.AuthService)` → `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/me`, `PUT /api/auth/password`
  - `func RegistrarUsuarios(mux *http.ServeMux, servicio ports.UserService)` → `GET/POST /api/users`, `PUT/DELETE /api/users/{id}`, `PUT /api/users/{id}/password`
  - `func RegistrarSalud(mux *http.ServeMux, ping func() error)` → `GET /api/health` → 200 `{"estado":"ok"}` o 503 `{"estado":"sin base de datos"}`
- Comportamiento de `ProtegerAPI`, en este orden:
  1. Rutas fuera de `/api/` pasan sin tocar.
  2. `POST`/`PUT`/`DELETE` sin `Content-Type` que empiece por `application/json` → 415 `{"error":"se requiere JSON"}`.
  3. `GET /api/health` y `POST /api/auth/login` pasan.
  4. Sin cookie o `UsuarioDeSesion` con error → 401 `{"error":"inicia sesión para continuar"}`.
  5. Recurso por prefijo: `/api/products`→productos, `/api/inventory`→inventario, `/api/movements`→movimientos, `/api/suppliers`→proveedores, `/api/warehouses`→almacenes, `/api/transports`→transportes, `/api/deliveries`→entregas, `/api/users`→usuarios; `/api/auth/*` solo exige sesión. `escribir = método != GET`. Excepción: `POST /api/deliveries/{id}/estado` se evalúa con `escribir=false` (lo decide el handler con `PuedeCambiarEstado`). Sin permiso → 403 `{"error":"no tienes permiso para esta acción"}`.
  6. Guarda el usuario en el `context` y sigue.
- Login: pone la cookie (Global Constraints) y responde 200 con el usuario. Logout: borra la sesión y responde con la cookie `MaxAge: -1`. `PUT /api/auth/password` usa el usuario del contexto.
- `main.go`: se quita `habilitarCORS`; se registran salud, auth y usuarios; `http.ListenAndServe(":"+puerto, inbound.ProtegerAPI(enrutador, servicioAuth))`; al arrancar, `servicioAuth.AsegurarAdministrador(os.Getenv("ADMIN_PASSWORD_INICIAL"))` y, si sigue sin haber admin con clave, `log.Printf("Aviso: ningún administrador tiene contraseña; define ADMIN_PASSWORD_INICIAL")`.

- [ ] **Step 1: Escribir las pruebas que fallan** con `httptest` y un `AuthService` falso que acepta el token `"t-admin"`, `"t-alm"` y `"t-rep"`:
  - `TestSinCookieDa401`: `GET /api/products` → 401.
  - `TestHealthYLoginSonPublicos`: `GET /api/health` → 200; `POST /api/auth/login` sin cookie llega al handler (no 401).
  - `TestPostSinJSONDa415`: `POST /api/movements` con cookie de admin y `Content-Type: application/x-www-form-urlencoded` → 415, y el servicio falso de movimientos no recibió nada.
  - `TestRepartidorNoRegistraMovimientos`: `POST /api/movements` con `t-rep` → 403.
  - `TestRepartidorSoloMarcaEntregada`: `POST /api/deliveries/e1/estado` con `t-rep` y `{"estado":"entregada"}` → 200; con `{"estado":"en_transito"}` → 403.
  - `TestAlmaceneroNoVeUsuarios`: `GET /api/users` con `t-alm` → 403; con `t-admin` → 200.
  - `TestResponsableSaleDeLaSesion`: `POST /api/movements` con `t-alm` y cuerpo `{"idUsuario":"usr-otro",...}` → el servicio falso recibe `IdUsuario` del usuario de `t-alm`; igual para `POST /api/deliveries/e1/estado`.
  - `TestLoginPoneCookie`: la respuesta trae `Set-Cookie` `cocis_sesion` con `HttpOnly`, `SameSite=Lax`, `Path=/` y `Max-Age=43200`; con `X-Forwarded-Proto: https` además `Secure`.
- [ ] **Step 2: Correr** `go test ./internal/adapters/inbound/`. Expected: FAIL.
- [ ] **Step 3: Implementar** lo descrito y ajustar `main.go`.
- [ ] **Step 4: Correr** `go build ./... && go vet ./... && go test ./internal/...` (sin `TEST_DATABASE_URL`). Expected: PASS.

### Task 6: Pruebas de integración con PostgreSQL

**Files:**
- Modify: `internal/adapters/outbound/integration_test.go` (el `entorno` cambia `usuarios` a `ports.UserService` y suma `auth ports.AuthService`; `TestCorreoDuplicadoEsConflicto` usa `UserService.Crear`)

**Interfaces:**
- Consumes: constructores de las Tareas 3 y 4.

- [ ] **Step 1: Escribir las pruebas nuevas**:
  - `TestLoginYSesionConBaseReal`: crear usuario almacenero con clave, `IniciarSesion` → `UsuarioDeSesion(token)` devuelve su id y rol; en `sesiones` no aparece el token en claro.
  - `TestSesionVencidaSeRechaza`: servicio con reloj `ahora` adelantado 13 h → `UsuarioDeSesion` da `NoAutorizado`.
  - `TestDesactivarCortaLaSesion`: tras `UserService.Actualizar(..., Activo=false)`, `UsuarioDeSesion(token)` da `NoAutorizado`.
  - `TestCambioDeRolRigeEnLaSiguientePeticion`: sesión abierta como almacenero; se cambia a repartidor; `UsuarioDeSesion(token).Rol == RolRepartidor`.
- [ ] **Step 2: Levantar** la base desechable (Tarea 1, Step 3) y correr `TEST_DATABASE_URL=postgres://...:55432/... go test ./internal/adapters/outbound/ -count=1`. Expected: PASS de las 12 pruebas anteriores y de las 4 nuevas. Apagar el contenedor.

### Task 7: Frontend — sesión, login, menú y permisos

**Files:**
- Modify: `tienda-cocis-frontend/next.config.ts` (`rewrites`)
- Modify: `services/api.ts` (`API_URL` por defecto `"/api"`; ante 401 manda a `/login?next=<ruta actual>` salvo si ya está en `/login`)
- Modify: `types/index.ts` (`Rol`, `Usuario` con `rol`, `activo`, `clave?`)
- Create: `services/authService.ts`, `lib/permisos.ts`, `components/sesion.tsx`, `app/login/page.tsx`
- Modify: `components/shell.tsx`, `services/catalogService.ts` (quita `usuarioService`; pasa a `services/userService.ts` con `restablecerClave`)

**Interfaces:**
- Produces:
  - `type Rol = "administrador" | "almacenero" | "repartidor"`.
  - `authService`: `iniciarSesion(correo: string, clave: string): Promise<Usuario>`, `cerrarSesion(): Promise<void>`, `obtenerSesion(): Promise<Usuario>`, `cambiarClave(claveActual: string, claveNueva: string): Promise<void>`.
  - `userService`: `ServicioCatalogo<Usuario>` sobre `/users` + `restablecerClave(id: string, claveNueva: string): Promise<void>`.
  - `lib/permisos.ts`: `puedeVerRuta(rol: Rol, ruta: string): boolean` y `puedeEscribir(rol: Rol, recurso: Recurso): boolean`, espejo de `domain.Puede` (repartidor solo `/deliveries`; `/users` solo administrador).
  - `components/sesion.tsx`: `SesionProvider` y `useSesion(): { usuario: Usuario; cerrar: () => Promise<void>; recargar: () => Promise<void> }`.
- `next.config.ts`: `async rewrites() { return [{ source: "/api/:path*", destination: \`${process.env.BACKEND_URL ?? "http://localhost:8080"}/api/:path*\` }]; }`.
- `AppShell`: en `/login` muestra solo `children`; en el resto envuelve en `SesionProvider` (mientras carga, esqueleto; sin sesión, `/login?next=`). El menú se filtra con `puedeVerRuta`; si la ruta actual no está permitida muestra `EmptyState` "No tienes permiso para ver esta página"; el repartidor en `/` va a `/deliveries` (`router.replace`); el contador de stock bajo solo se pide si `puedeVerRuta(rol, "/inventory")`. Barra superior: nombre, rol, "Cambiar contraseña" (`Modal` con actual, nueva y repetir; valida 8 caracteres y que coincidan) y "Cerrar sesión".
- `/login`: correo, contraseña, botón "Ingresar", error de la API en `Alert`; al entrar, `router.replace(next || "/")`.

- [ ] **Step 1: Implementar** lo anterior.
- [ ] **Step 2: Correr** `npm run type-check`. Expected: sin errores (las páginas de la Tarea 8 pueden fallar solo por `usuarioService`; se resuelven allí, en el mismo paso de verificación).

### Task 8: Frontend — páginas por rol

**Files:**
- Modify: `app/movements/page.tsx`, `app/deliveries/page.tsx`, `app/users/page.tsx`

**Interfaces:**
- Consumes: `useSesion`, `puedeEscribir`, `userService` (Tarea 7).

- [ ] **Step 1: Movimientos**: quitar el `Select` de responsable y la carga de usuarios; mostrar "Se registrará a nombre de {usuario.nombre}"; dejar de enviar `idUsuario`.
- [ ] **Step 2: Entregas**: quitar el selector de responsable del modal de despacho/devolución y la carga de usuarios (mostrar "Se registrará a nombre de …"). Si `!puedeEscribir(rol, "entregas")`: cargar solo `obtenerEntregas()`, ocultar "Nueva entrega", edición y demás transiciones, y mostrar solo "Marcar entregada" en las que están `en_transito`.
- [ ] **Step 3: Usuarios**: `CatalogPage` con `userService`; subtítulo "Cuentas de acceso y sus roles"; campo `rol` tipo `select` (Administrador, Almacenero, Repartidor); `extraFormulario` con "Contraseña inicial" (solo al crear, `type="password"`, mínimo 8) y casilla "Activo"; `columnaExtra` con `Badge` Activo/Inactivo y botón "Restablecer contraseña" (modal con la nueva contraseña). Si eliminar devuelve conflicto (tiene movimientos), el aviso sugiere desactivarlo.
- [ ] **Step 4: Correr** `npm run type-check && npm run build`. Expected: sin errores.

### Task 9: Despliegue y documentación

**Files:**
- Modify: `deploy/Caddyfile` (quitar `basic_auth`), `compose.ec2.yaml` (proxy sin `DEMO_*`; backend con `ADMIN_PASSWORD_INICIAL: ${ADMIN_PASSWORD_INICIAL:-}` y `COOKIE_SECURE: ${COOKIE_SECURE:-false}`; healthcheck a `/api/health`), `.env.ec2.example`, `deploy/AWS.md`, `README.md`

- [ ] **Step 1: Editar** los archivos. `AWS.md`: reemplazar la sección del hash de Caddy por `ADMIN_PASSWORD_INICIAL`, explicar que la página de login queda visible con la URL, sumar 003 a las migraciones y actualizar la tabla de problemas (401 = sesión). `README.md`: roles y permisos, endpoints de auth y usuarios, migración 003, variables nuevas, `BACKEND_URL` y cómo arrancar en local con `ADMIN_PASSWORD_INICIAL`.
- [ ] **Step 2: Validar** `docker compose --env-file .env.ec2.example -f compose.ec2.yaml config --quiet`. Expected: sin errores.

### Task 10: Verificación completa en el navegador

- [ ] **Step 1:** Base desechable con 001–003 en 55432; backend `go run ./cmd/server` con `DATABASE_URL` a esa base, `PORT=8091` y `ADMIN_PASSWORD_INICIAL` de prueba; frontend `BACKEND_URL=http://localhost:8091 npx next dev -p 3010`.
- [ ] **Step 2:** En el navegador del panel: entrar como admin; crear un almacenero y un repartidor; comprobar el menú de cada rol; como almacenero registrar una entrada y despachar una entrega (el movimiento muestra su nombre); como repartidor marcarla entregada y abrir `/movements` a mano (aviso de permiso); desactivar al repartidor desde el admin y comprobar que su pestaña vuelve a `/login`; cerrar sesión.
- [ ] **Step 3:** Apagar backend, frontend y contenedor; actualizar la memoria del proyecto (`tienda-cocis-logistica.md`) con el estado (sin commit, 003 sin aplicar en la base local ni en EC2).
