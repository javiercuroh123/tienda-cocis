# Login con roles — diseño

Fecha: 2026-11-28. Estado: pendiente de aprobación.

## Intención

Hoy todos entran a TiendaCocis con una sola cuenta de Caddy (Basic Auth) y el
"responsable" de cada movimiento o despacho se elige en una lista. Cualquiera
puede registrar a nombre de otro, así que el historial no es confiable. Se
quiere que cada persona entre con su propia cuenta, que el sistema registre
quién hizo cada cosa y que cada rol solo pueda hacer lo suyo. Es además lo que
más se nota en la revisión del seminario.

## Objetivos

- Ingreso con correo y contraseña; contraseña guardada con bcrypt.
- Tres roles con permisos fijos (tabla abajo), comprobados en la API, no solo
  ocultando botones.
- El responsable de movimientos, despachos y devoluciones sale de la sesión.
  Desaparecen los selectores de "Responsable".
- Cerrar sesión, desactivar a un usuario o cambiarle el rol tiene efecto en su
  siguiente petición.
- El administrador gestiona usuarios: crear, editar, rol, activar/desactivar y
  restablecer contraseña.

## No objetivos

- Registro libre, recuperación de contraseña por correo, 2FA, inicio con Google.
- Permisos configurables desde la interfaz (los permisos son fijos en código).
- Auditoría de cambios en catálogos (quién editó un producto).
- Limitar intentos de login por IP. Se acepta el costo de bcrypt como freno.
- Asignar entregas a un repartidor concreto: todos los repartidores ven todas
  las entregas (las entregas se ligan a un vehículo, no a una persona).

## Antiobjetivos (sería un fracaso aunque "funcione")

- Que un rol pueda hacer por la API lo que la interfaz le oculta.
- Que alguien registre un movimiento a nombre de otro enviando `idUsuario`.
- Quedarse sin ningún administrador activo.
- Pedir dos ingresos (Caddy + aplicación).
- Romper el despliegue: el healthcheck del backend hoy consulta
  `/api/products`, que pasará a exigir sesión.

## Permisos (aprobados)

| Rol | Puede |
|---|---|
| `administrador` | Todo, incluido gestionar usuarios y roles |
| `almacenero` | Productos, inventario, movimientos, proveedores, almacenes, transportes y entregas (crear, editar, asignar, despachar y devolver) |
| `repartidor` | Ver entregas y pasarlas de *En tránsito* a *Entregada*; nada más |

Detalle para la API (decisión mía):

- `GET /api/users` y todo `/api/users/*`: solo administrador.
- Lecturas (`GET`) del resto: administrador y almacenero. El repartidor solo
  lee `GET /api/deliveries`: la respuesta ya trae placa, nombre del almacén y
  nombre de cada producto, así que no necesita los catálogos.
- Escrituras: administrador y almacenero, salvo `POST
  /api/deliveries/{id}/estado` con `estado = entregada`, que también puede el
  repartidor. Cualquier otro estado devuelve 403 al repartidor.
- Sin sesión: 401. Con sesión pero sin permiso: 403.

## Enfoque elegido: sesión guardada en la base

Opciones consideradas:

- **A. Sesión en la base (elegida por el usuario).** Código aleatorio en una
  cookie `HttpOnly`; en la tabla `sesiones` se guarda su hash. Cerrar sesión la
  borra; desactivar o cambiar el rol rige al instante porque cada petición
  vuelve a leer al usuario. Encaja con los repositorios y puertos existentes.
  Costo: una consulta extra por petición.
- **B. JWT firmado en cookie.** Sin tabla; nombre conocido para la exposición.
  Pero cerrar sesión o cambiar el rol no rige hasta que el token vence, y hay
  que guardar y rotar una clave secreta.
- **C. Token en `localStorage`.** Descartada: cualquier script de la página
  puede leerlo.

## Diseño

### Base de datos: `db/migrations/003_usuarios_acceso.sql`

Mismo patrón que 001/002 (`schema_migraciones`, `\if`, una transacción,
idempotente; exige 002).

- `usuarios`: agrega `"rol"` (`VARCHAR(20) NOT NULL DEFAULT 'almacenero'`,
  CHECK en los tres valores), `"claveHash"` (`TEXT NULL`) y `"activo"`
  (`BOOLEAN NOT NULL DEFAULT TRUE`).
- `usr-admin` pasa a `administrador`. Los demás usuarios existentes quedan como
  `almacenero` y sin contraseña: no pueden entrar hasta que el administrador
  les asigne una.
- Nueva tabla `sesiones`: `"idSesion"` (hash SHA-256 en hex del código, PK),
  `"idUsuario"` (FK a usuarios, `ON DELETE CASCADE`), `"creada"`, `"expira"`;
  índice por `idUsuario`.
- Montarla en `docker-compose.yml` y `compose.ec2.yaml` como las anteriores;
  `verificarEsquema` del backend exige 003.

### Primer administrador

Al arrancar, si ningún administrador activo tiene contraseña y existe la
variable `ADMIN_PASSWORD_INICIAL`, el backend guarda su hash en `usr-admin`
(y lo reactiva si hiciera falta). Si no hay variable, registra una advertencia
en el log y sigue. Con un administrador con contraseña, la variable se ignora.

### Sesión y cookie

- Código: 32 bytes de `crypto/rand`, en base64url. En la base solo va su hash.
- Cookie `cocis_sesion`: `HttpOnly`, `SameSite=Lax`, `Path=/`, vence en 12 h
  (vencimiento fijo, sin renovación). `Secure` cuando la petición llegó por
  HTTPS (`X-Forwarded-Proto: https` de Caddy) o si `COOKIE_SECURE=true`.
- Cada petición busca la sesión no vencida unida a un usuario **activo** y
  carga su rol actual. Las sesiones vencidas se borran al iniciar sesión (no
  hace falta un proceso aparte).
- Restablecer la contraseña de alguien o desactivarlo borra sus sesiones.
- Contra CSRF: `SameSite=Lax` y exigir `Content-Type: application/json` en
  `POST`/`PUT`/`DELETE` (un formulario de otro sitio no puede enviarlo sin
  preflight). Se elimina el CORS abierto (`*`): todo va por el mismo origen.

### API nueva

| Ruta | Acceso | Qué hace |
|---|---|---|
| `GET /api/health` | pública | `{"estado":"ok"}` si la base responde; la usan los healthchecks |
| `POST /api/auth/login` | pública | `{correo, clave}` → crea la sesión, pone la cookie, devuelve el usuario. Error genérico "correo o contraseña incorrectos" (401) también si está inactivo o sin contraseña |
| `POST /api/auth/logout` | con sesión | Borra la sesión y la cookie |
| `GET /api/auth/me` | con sesión | `{idUsuario, nombre, correo, rol}` |
| `PUT /api/auth/password` | con sesión | `{claveActual, claveNueva}`; mínimo 8 caracteres |
| `GET/POST /api/users`, `PUT /api/users/{id}` | administrador | Listar (sin hash), crear con `{nombre, correo, rol, clave}`, editar nombre/correo/rol/activo |
| `PUT /api/users/{id}/password` | administrador | `{claveNueva}`; borra las sesiones de ese usuario |
| `DELETE /api/users/{id}` | administrador | Se mantiene; si tiene movimientos, la base da conflicto y la interfaz sugiere desactivar |

Reglas de usuarios: no se puede quitar el rol de administrador, desactivar ni
borrar al **último administrador activo**, y un administrador no puede
desactivarse a sí mismo. Correo único (ya existe).

Cambios en rutas existentes:

- `POST /api/movements` y `POST /api/deliveries/{id}/estado` ignoran cualquier
  `idUsuario` del cuerpo y usan el de la sesión.
- Healthcheck del backend en `compose.ec2.yaml`: `/api/health`.

### Backend (arquitectura hexagonal actual)

- `domain`: tipo `Rol` con sus tres valores, `Usuario` gana `Rol` y `Activo`
  (el hash no se serializa a JSON), y una función de permisos pura y probada
  por tabla (por ejemplo `Puede(rol, accion)`), para que la regla viva en el
  dominio y no en el adaptador HTTP.
- `ports`: puerto de autenticación (inbound) y repositorios de sesiones y de
  usuarios con acceso (outbound).
- `core`: servicio de autenticación (login, logout, sesión actual, cambio y
  restablecimiento de contraseña, alta del primer administrador) y servicio de
  usuarios con las reglas del último administrador. Usuarios deja de ser un
  catálogo genérico.
- `adapters/inbound`: handler de auth, middleware que resuelve la sesión y la
  guarda en el `context`, y un envoltorio por ruta que exige roles. Las rutas
  públicas son solo `/api/health` y `/api/auth/login`.
- `adapters/outbound`: repositorio de sesiones y de usuarios (SQL).
- Dependencia nueva: `golang.org/x/crypto/bcrypt` (costo por defecto).

### Frontend

- `next.config.ts`: `rewrites` de `/api/:path*` a
  `${BACKEND_URL ?? "http://localhost:8080"}/api/:path*`, y `API_URL` por
  defecto `/api`. Así la cookie funciona igual en local y en EC2 (en EC2 Caddy
  ya enruta `/api` al backend).
- Página `/login` fuera del menú lateral: correo, contraseña, botón "Ingresar"
  y el error de la API. Con el estilo actual (tokens de `globals.css`).
- Un proveedor de sesión consulta `/api/auth/me` al cargar. Sin sesión, manda a
  `/login`; después de entrar, vuelve a la página que se pidió. `peticionApi`
  manda a `/login` ante un 401.
- El menú lateral muestra solo lo del rol. El repartidor ve solo Entregas, y
  esa página le muestra solo la acción "Marcar entregada" en las que están en
  tránsito. Para él, la página carga únicamente `GET /api/deliveries` (hoy
  también pide inventario, productos y catálogos, que le darían 403), el
  Inicio (`/`) lo lleva a `/deliveries` y el menú no pide el contador de stock
  bajo (decisión mía). Si alguien abre a mano una ruta que no le toca, ve un aviso "No
  tienes permiso" en lugar de la página.
- Barra superior: nombre y rol del usuario, con "Cambiar contraseña" y "Cerrar
  sesión".
- Movimientos y Entregas: se quitan los selectores de "Responsable"; se muestra
  "Se registrará a nombre de <tu nombre>".
- Usuarios (solo administrador): columnas de rol y estado; el formulario agrega
  rol y, al crear, contraseña inicial; acciones "Restablecer contraseña" y
  "Desactivar/Activar". El subtítulo deja de decir "responsables" y pasa a
  "Cuentas de acceso y sus roles".

### Despliegue

- `deploy/Caddyfile`: se quita `basic_auth`. `compose.ec2.yaml`: se quitan
  `DEMO_USER`/`DEMO_PASSWORD_HASH` y el backend recibe `ADMIN_PASSWORD_INICIAL`
  y `COOKIE_SECURE`. `.env.ec2.example` y `deploy/AWS.md` se actualizan.
- Consecuencia: en EC2 la página de login queda visible para quien tenga la
  URL (antes la tapaba Caddy). Los datos siguen protegidos por la sesión.
- Desplegar en EC2 no es parte de este trabajo; se hace después, a pedido.

### Pruebas

- Dominio: tabla de permisos completa (rol × acción).
- Core con dobles: login correcto, contraseña incorrecta, usuario inactivo o sin
  contraseña (mismo error), último administrador protegido, restablecer borra
  sesiones, alta del primer administrador.
- HTTP con `httptest`: sin cookie → 401; repartidor en `POST /api/movements` →
  403; repartidor marcando *Entregada* → permitido; repartidor con otro estado
  → 403; el `idUsuario` del cuerpo se ignora.
- Integración (contenedor desechable con 001–003): sesión vencida rechazada,
  usuario desactivado pierde la sesión, cambio de rol rige en la siguiente
  petición, el movimiento queda a nombre del usuario de la sesión.
- Navegador: entrar con cada rol, revisar el menú, despachar como almacenero,
  marcar entregada como repartidor, cerrar sesión.

## Restricciones

- No hacer commit ni push; el usuario sube los cambios.
- La base local `tienda-cocis-db` tiene datos reales: probar en contenedores
  desechables; aplicar 003 en local solo con respaldo previo y si el usuario lo
  pide.
- Mantener la arquitectura hexagonal y los patrones ya presentados.

## Decisiones que quedan al implementador

- Nombres exactos de tipos, archivos y funciones.
- Cómo expresar las acciones para `Puede` (constantes por ruta o por caso de uso).
- Texto exacto de mensajes de error y de la interfaz, en el tono actual.
