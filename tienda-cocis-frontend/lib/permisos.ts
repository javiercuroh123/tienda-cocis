import type { Rol } from "../types";

/** Espejo de domain.Puede (backend). La API es la que realmente aplica los permisos. */
export type Recurso =
  | "usuarios"
  | "productos"
  | "inventario"
  | "movimientos"
  | "proveedores"
  | "almacenes"
  | "transportes"
  | "entregas"
  | "compras";

export function puede(rol: Rol, recurso: Recurso, escribir: boolean): boolean {
  if (rol === "administrador") return true;
  if (rol === "almacenero") return recurso !== "usuarios";
  if (rol === "repartidor") return recurso === "entregas" && !escribir;
  return false;
}

export const puedeEscribir = (rol: Rol, recurso: Recurso) => puede(rol, recurso, true);

const RECURSO_DE_RUTA: [string, Recurso][] = [
  ["/products", "productos"],
  ["/inventory", "inventario"],
  ["/movements", "movimientos"],
  ["/suppliers", "proveedores"],
  ["/warehouses", "almacenes"],
  ["/transports", "transportes"],
  ["/deliveries", "entregas"],
  ["/purchases", "compras"],
  ["/users", "usuarios"],
];

/** Indica si el rol puede abrir la página. El Inicio usa inventario y movimientos, así que el repartidor no lo ve. */
export function puedeVerRuta(rol: Rol, ruta: string): boolean {
  if (ruta === "/") return rol !== "repartidor";
  const par = RECURSO_DE_RUTA.find(([prefijo]) => ruta === prefijo || ruta.startsWith(prefijo + "/"));
  return par ? puede(rol, par[1], false) : true;
}

/** Página de inicio de cada rol después de entrar. */
export const inicioDe = (rol: Rol) => (rol === "repartidor" ? "/deliveries" : "/");

export const NOMBRE_ROL: Record<Rol, string> = {
  administrador: "Administrador",
  almacenero: "Almacenero",
  repartidor: "Repartidor",
};
