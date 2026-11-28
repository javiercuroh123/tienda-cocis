import { peticionApi } from "./api";
import type { EstadoOrden, OrdenCompra, OrdenCompraEntrada } from "../types";

const RUTA = "/purchase-orders";
const deOrden = (id: string) => `${RUTA}/${encodeURIComponent(id)}`;

export async function obtenerOrdenes() {
  return (await peticionApi<OrdenCompra[] | null>(RUTA)) || [];
}

export function obtenerOrden(idOrden: string) {
  return peticionApi<OrdenCompra>(deOrden(idOrden));
}

export function crearOrden(datos: OrdenCompraEntrada) {
  return peticionApi<OrdenCompra>(RUTA, { method: "POST", body: JSON.stringify(datos) });
}

/** Reemplaza cabecera y líneas (solo en borrador). */
export function actualizarOrden(idOrden: string, datos: OrdenCompraEntrada) {
  return peticionApi<OrdenCompra>(deOrden(idOrden), { method: "PUT", body: JSON.stringify(datos) });
}

/** Solo en borrador. */
export function eliminarOrden(idOrden: string) {
  return peticionApi<{ mensaje: string }>(deOrden(idOrden), { method: "DELETE" });
}

/** Recibir suma el stock en el almacén de destino; el responsable lo pone el servidor. */
export function cambiarEstadoOrden(idOrden: string, estado: EstadoOrden) {
  return peticionApi<OrdenCompra>(`${deOrden(idOrden)}/estado`, { method: "POST", body: JSON.stringify({ estado }) });
}
