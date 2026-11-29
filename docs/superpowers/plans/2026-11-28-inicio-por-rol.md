# Inicio por rol — plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Que el Inicio del administrador muestre al equipo y el del almacenero su turno, sin tocar el backend.

**Architecture:** Cálculos puros en `lib/inicio.ts` (probados con el corredor de pruebas de Node, sin dependencias), dos tarjetas en `components/inicio/` y `app/page.tsx` que elige según `usuario.rol`.

**Tech Stack:** Next.js 15 / React 19 / TypeScript; `node --test` (Node 24 ejecuta TypeScript sin compilar).

**Spec:** `docs/superpowers/specs/2026-11-28-inicio-por-rol-design.md`

## Global Constraints

- No hacer commit ni push; no tocar el backend ni la base local `tienda-cocis-db`; pruebas en navegador con la base desechable (55432), backend 8090 y frontend 3010.
- Sin dependencias nuevas. Componentes de `components/ui`; textos en español.
- La lista de usuarios se pide solo si `puede(rol, "usuarios", false)`.
- «Hoy» y «últimos 7 días» en hora local del navegador (`toLocaleDateString("en-CA")`, como `claveDia`).

## Review Focus

1. Usuario con un solo nombre o con espacios extra: el saludo usa la primera palabra sin espacios. Prueba en Tarea 1 (`primerNombre`).
2. Movimientos de ayer a las 23:59 hora local que en UTC ya son de hoy: no cuentan como «hoy». Prueba en Tarea 1 (`movimientosDeHoy`).
3. Cuentas inactivas: se cuentan por rol pero no como activas. Prueba en Tarea 1 (`cuentasPorRol`).
4. Almacenero sin movimientos hoy o sin pendientes: estados vacíos claros, sin errores. Verificación en Tarea 3.
5. El administrador recibe 403 si se pide algo que no puede ver: no aplica; el almacenero nunca pide usuarios. Verificación en Tarea 3 (consola sin 403).

---

### Task 1: Cálculos del Inicio

**Files:**
- Create: `tienda-cocis-frontend/lib/inicio.ts`
- Create: `tienda-cocis-frontend/lib/inicio.test.mjs`

**Interfaces:**
- Produces:
  - `primerNombre(nombre: string): string`
  - `cuentasPorRol(usuarios: Usuario[]): { administrador: number; almacenero: number; repartidor: number; activas: number; total: number }`
  - `actividadPorUsuario(movimientos: Movimiento[], desdeClave: string): { idUsuario: string; nombre: string; movimientos: number; unidades: number }[]` — solo movimientos con `claveDia(fechaHora) >= desdeClave`, ordenado por movimientos desc y luego nombre.
  - `movimientosDeHoy(movimientos: Movimiento[], idUsuario: string, hoyClave: string): Movimiento[]`
  - `claveDia(d: Date): string` (AAAA-MM-DD local; se mueve aquí desde `app/page.tsx`).

- [ ] **Step 1: Pruebas que fallan** (`node:test` + `node:assert/strict`, importando `./inicio.ts`): `primerNombre("  Delcy Zhuel Tumbalobos ")` → `"Delcy"`, `primerNombre("Admin")` → `"Admin"`, `primerNombre("")` → `""`; `cuentasPorRol` con 1 admin activo, 2 almaceneros (uno inactivo), 1 repartidor → `{administrador:1, almacenero:2, repartidor:1, activas:3, total:4}`; `actividadPorUsuario` con movimientos de dos usuarios dentro y uno fuera del rango → solo los de dentro, con suma de unidades y orden correcto; `movimientosDeHoy` filtra por usuario y por día local (un movimiento con `fechaHora` del día anterior a las 23:59 local queda fuera).
- [ ] **Step 2:** `node --test lib/inicio.test.mjs` → FAIL (módulo inexistente).
- [ ] **Step 3:** Implementar `lib/inicio.ts` con esas firmas (solo `import type` de `../types`).
- [ ] **Step 4:** `node --test lib/inicio.test.mjs` → todas pasan; `npm run type-check` sin errores.

### Task 2: Tarjetas y Inicio por rol

**Files:**
- Create: `tienda-cocis-frontend/components/inicio/equipoCard.tsx` — `export default function EquipoCard(props: { usuarios: Usuario[]; movimientos: Movimiento[]; cargando: boolean })`
- Create: `tienda-cocis-frontend/components/inicio/turnoCard.tsx` — `export default function TurnoCard(props: { idUsuario: string; movimientos: Movimiento[]; porReponer: number; ordenesPorRecibir: number; entregasPorDespachar: number; cargando: boolean })`
- Modify: `tienda-cocis-frontend/app/page.tsx`

- [ ] **Step 1:** `EquipoCard`: título «Equipo», subtítulo «N cuentas activas de M»; tres cifras (Administradores, Almaceneros, Repartidores); botón «Ir a Usuarios» (`/users`); lista «Actividad por usuario · últimos 7 días» con avatar, nombre, «N mov · M uds» (vacío: «Sin movimientos en los últimos 7 días»).
- [ ] **Step 2:** `TurnoCard`: título «Tu turno», tres filas enlazadas «Productos por reponer» (`/inventory?filtro=bajo`), «Órdenes por recibir» (`/purchases`), «Entregas por despachar» (`/deliveries?estado=asignada`) con su número; debajo «Tus movimientos de hoy» (hasta 5, ícono entrada/salida, cantidad, producto, hora; vacío: «Aún no registras movimientos hoy»).
- [ ] **Step 3:** `app/page.tsx`: saludo `${saludo()}, ${primerNombre(usuario.nombre)}`; subtítulo «Vista general · fecha» (administrador) o «Tu turno · fecha» (almacenero); botones del encabezado según rol (admin: «Gestionar usuarios» → `/users`, «Nuevo producto»; almacenero: «Registrar movimiento», «Nueva orden» → `/purchases?nuevo=1`); cargar `userService.listar()` solo si `puede(rol,"usuarios",false)` y `obtenerOrdenes()` solo si `puede(rol,"compras",false)`; en la última fila, la tarjeta derecha es `EquipoCard` + «Actividad reciente» con el responsable (admin) o `TurnoCard` (almacenero). Para que «Nueva orden» abra el panel vacío, `/purchases` acepta `?nuevo=1` sin producto (ya lo hace: abre con `inicial` indefinido).
- [ ] **Step 4:** `npm run type-check` y `npm run build` → compilan.

### Task 3: Verificación en navegador

- [ ] **Step 1:** Base desechable con init + 001..004, backend 8090 con `ADMIN_PASSWORD_INICIAL` de prueba, frontend 3010.
- [ ] **Step 2:** Como administrador: crear un almacenero de prueba, registrar un movimiento → Inicio muestra «Buenas tardes, Administrador», «Vista general», Equipo (1 admin, 1 almacenero) y actividad por usuario; Actividad reciente con responsable.
- [ ] **Step 3:** Como almacenero: registrar una entrada → Inicio muestra su nombre, «Tu turno», pendientes con números correctos y su movimiento de hoy; sin «Gestionar usuarios»; consola sin errores (ningún 403).
- [ ] **Step 4:** Detener servidores y borrar la base desechable. Árbol sin commit.
