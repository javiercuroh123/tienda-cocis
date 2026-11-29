// Cálculos del Inicio por rol. Funciones puras: se prueban con node --test (lib/inicio.test.mjs).
import type { Movimiento, Usuario } from "../types";

/** Clave local AAAA-MM-DD de una fecha (toISOString daría el día UTC). */
export function claveDia(d: Date): string {
  return d.toLocaleDateString("en-CA");
}

/** Primera palabra del nombre, para el saludo. */
export function primerNombre(nombre: string): string {
  return nombre.trim().split(/\s+/)[0] || "";
}

export interface CuentasPorRol {
  administrador: number;
  almacenero: number;
  repartidor: number;
  activas: number;
  total: number;
}

/** Cuentas por rol; las inactivas cuentan en su rol pero no como activas. */
export function cuentasPorRol(usuarios: Usuario[]): CuentasPorRol {
  const cuentas: CuentasPorRol = { administrador: 0, almacenero: 0, repartidor: 0, activas: 0, total: usuarios.length };
  for (const u of usuarios) {
    cuentas[u.rol] += 1;
    if (u.activo) cuentas.activas += 1;
  }
  return cuentas;
}

export interface ActividadUsuario {
  idUsuario: string;
  nombre: string;
  movimientos: number;
  unidades: number;
}

/** Movimientos y unidades por responsable desde el día local indicado (inclusive). */
export function actividadPorUsuario(movimientos: Movimiento[], desdeClave: string): ActividadUsuario[] {
  const porUsuario = new Map<string, ActividadUsuario>();
  for (const m of movimientos) {
    if (claveDia(new Date(m.fechaHora)) < desdeClave) continue;
    // Una transferencia son dos filas (salida y entrada): se cuenta una vez, por su salida.
    if (m.idTransferencia && m.tipo === "entrada") continue;
    const a = porUsuario.get(m.idUsuario) || { idUsuario: m.idUsuario, nombre: m.nombreUsuario || m.idUsuario, movimientos: 0, unidades: 0 };
    a.movimientos += 1;
    a.unidades += m.cantidad;
    porUsuario.set(m.idUsuario, a);
  }
  return [...porUsuario.values()].sort((a, b) => b.movimientos - a.movimientos || a.nombre.localeCompare(b.nombre, "es"));
}

/** Movimientos del usuario registrados en el día local indicado. */
export function movimientosDeHoy(movimientos: Movimiento[], idUsuario: string, hoyClave: string): Movimiento[] {
  return movimientos.filter((m) => m.idUsuario === idUsuario && claveDia(new Date(m.fechaHora)) === hoyClave);
}
