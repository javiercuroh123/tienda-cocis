import { peticionApi } from "./api";
import type { Usuario } from "../types";

export function iniciarSesion(correo: string, clave: string) {
  return peticionApi<Usuario>("/auth/login", { method: "POST", body: JSON.stringify({ correo, clave }) });
}

export async function cerrarSesion() {
  await peticionApi<unknown>("/auth/logout", { method: "POST" });
}

export function obtenerSesion() {
  return peticionApi<Usuario>("/auth/me");
}

export async function cambiarClave(claveActual: string, claveNueva: string) {
  await peticionApi<unknown>("/auth/password", { method: "PUT", body: JSON.stringify({ claveActual, claveNueva }) });
}
