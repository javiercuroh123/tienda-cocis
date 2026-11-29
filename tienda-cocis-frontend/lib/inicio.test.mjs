// Pruebas de los cálculos del Inicio. Ejecutar con: node --test lib/inicio.test.mjs
// (Node 24 ejecuta TypeScript directamente; no requiere dependencias.)
import { test } from "node:test";
import assert from "node:assert/strict";
import { actividadPorUsuario, claveDia, cuentasPorRol, movimientosDeHoy, primerNombre } from "./inicio.ts";

/** ISO de una fecha local (año, mes 1-12, día, hora, minuto). */
const local = (a, m, d, h = 12, min = 0) => new Date(a, m - 1, d, h, min).toISOString();

const mov = (id, idUsuario, nombreUsuario, fechaHora, cantidad, tipo = "entrada") => ({
  idMovimiento: id,
  idProducto: "prod-1",
  nombreProducto: "Caja",
  idAlmacen: "alm-1",
  nombreAlmacen: "Principal",
  idUsuario,
  nombreUsuario,
  tipo,
  cantidad,
  fechaHora,
  idTransferencia: null,
  idEntrega: null,
  idOrdenCompra: null,
});

test("primerNombre usa la primera palabra sin espacios", () => {
  assert.equal(primerNombre("  Delcy Zhuel Tumbalobos "), "Delcy");
  assert.equal(primerNombre("Admin"), "Admin");
  assert.equal(primerNombre(""), "");
});

test("cuentasPorRol cuenta inactivas en su rol pero no como activas", () => {
  const u = (rol, activo) => ({ idUsuario: rol + activo, nombre: "x", correo: "x@x", rol, activo });
  assert.deepEqual(cuentasPorRol([u("administrador", true), u("almacenero", true), u("almacenero", false), u("repartidor", true)]), {
    administrador: 1,
    almacenero: 2,
    repartidor: 1,
    activas: 3,
    total: 4,
  });
});

test("actividadPorUsuario suma desde la fecha indicada y ordena por movimientos", () => {
  const movimientos = [
    mov("m1", "usr-a", "Ana", local(2026, 11, 28), 4),
    mov("m2", "usr-b", "Beto", local(2026, 11, 27), 10, "salida"),
    mov("m3", "usr-b", "Beto", local(2026, 11, 26), 5),
    mov("m4", "usr-a", "Ana", local(2026, 11, 20), 99), // fuera del rango
  ];
  assert.deepEqual(actividadPorUsuario(movimientos, "2026-11-22"), [
    { idUsuario: "usr-b", nombre: "Beto", movimientos: 2, unidades: 15 },
    { idUsuario: "usr-a", nombre: "Ana", movimientos: 1, unidades: 4 },
  ]);
  assert.deepEqual(actividadPorUsuario([], "2026-11-22"), []);
});

test("actividadPorUsuario cuenta una transferencia como una sola operación", () => {
  const salida = { ...mov("t1", "usr-a", "Ana", local(2026, 11, 28), 10, "salida"), idTransferencia: "trf-1" };
  const entrada = { ...mov("t2", "usr-a", "Ana", local(2026, 11, 28), 10, "entrada"), idTransferencia: "trf-1" };
  assert.deepEqual(actividadPorUsuario([salida, entrada], "2026-11-22"), [{ idUsuario: "usr-a", nombre: "Ana", movimientos: 1, unidades: 10 }]);
});

test("movimientosDeHoy filtra por usuario y por día local", () => {
  const movimientos = [
    mov("hoy", "usr-a", "Ana", local(2026, 11, 28, 0, 5), 1),
    mov("ayer-tarde", "usr-a", "Ana", local(2026, 11, 27, 23, 59), 1),
    mov("otro", "usr-b", "Beto", local(2026, 11, 28, 10), 1),
  ];
  assert.deepEqual(
    movimientosDeHoy(movimientos, "usr-a", "2026-11-28").map((m) => m.idMovimiento),
    ["hoy"]
  );
});

test("claveDia da AAAA-MM-DD en hora local", () => {
  assert.equal(claveDia(new Date(2026, 0, 5, 23, 30)), "2026-01-05");
});
