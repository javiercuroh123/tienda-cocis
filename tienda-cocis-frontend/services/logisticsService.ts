import { peticionApi } from "./api";
import type {
  DetalleEntrega,
  Entrega,
  EntregaEntrada,
  Movimiento,
  MovimientoEntrada,
  SolicitudEstado,
} from "../types";

export async function obtenerMovimientos(filtro: { idProducto?: string; idAlmacen?: string } = {}) {
  const parametros = new URLSearchParams();
  if (filtro.idProducto) parametros.set("idProducto", filtro.idProducto);
  if (filtro.idAlmacen) parametros.set("idAlmacen", filtro.idAlmacen);
  const consulta = parametros.toString();
  return (await peticionApi<Movimiento[] | null>(`/movements${consulta ? `?${consulta}` : ""}`)) || [];
}

export function registrarMovimiento(datos: MovimientoEntrada) {
  return peticionApi<Movimiento[]>("/movements", { method: "POST", body: JSON.stringify(datos) });
}

export async function obtenerEntregas() {
  return (await peticionApi<Entrega[] | null>("/deliveries")) || [];
}

export function crearEntrega(datos: EntregaEntrada) {
  return peticionApi<Entrega>("/deliveries", { method: "POST", body: JSON.stringify(datos) });
}

/** Reemplaza los productos y, si se indica, el almacén de origen (solo en pendiente o asignada). */
export function actualizarDetallesEntrega(idEntrega: string, idAlmacen: string, detalles: DetalleEntrega[]) {
  return peticionApi<Entrega>(`/deliveries/${encodeURIComponent(idEntrega)}/items`, {
    method: "PUT",
    body: JSON.stringify({ idAlmacen, detalles }),
  });
}

/** Despachar (en_transito) descuenta stock; cancelar en ruta lo devuelve. Ambos piden idUsuario. */
export function cambiarEstadoEntrega(idEntrega: string, solicitud: SolicitudEstado) {
  return peticionApi<Entrega>(`/deliveries/${encodeURIComponent(idEntrega)}/estado`, {
    method: "POST",
    body: JSON.stringify(solicitud),
  });
}
