import { peticionApi } from "./api";
import { crearServicioCatalogo, type ServicioCatalogo } from "./catalogService";
import type { Usuario } from "../types";

/** Cuentas de acceso (solo administrador): CRUD de /api/users más restablecer contraseña. */
export const userService: ServicioCatalogo<Usuario> & { restablecerClave: (id: string, claveNueva: string) => Promise<void> } = {
  ...crearServicioCatalogo<Usuario>("/users"),
  restablecerClave: async (id, claveNueva) => {
    await peticionApi<unknown>(`/users/${encodeURIComponent(id)}/password`, { method: "PUT", body: JSON.stringify({ claveNueva }) });
  },
};
