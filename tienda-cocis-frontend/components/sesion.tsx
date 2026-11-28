"use client";

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { usePathname, useRouter } from "next/navigation";
import { cerrarSesion, obtenerSesion } from "../services/authService";
import type { Usuario } from "../types";

interface Sesion {
  usuario: Usuario;
  cerrar: () => Promise<void>;
  recargar: () => Promise<void>;
}

const ContextoSesion = createContext<Sesion | null>(null);

/** Usuario que inició sesión. Solo se usa dentro de SesionProvider (todas las páginas menos /login). */
export function useSesion(): Sesion {
  const sesion = useContext(ContextoSesion);
  if (!sesion) throw new Error("useSesion requiere SesionProvider");
  return sesion;
}

/** Consulta /api/auth/me; sin sesión manda a /login recordando la página pedida. */
export function SesionProvider({ children, cargando }: { children: ReactNode; cargando: ReactNode }) {
  const router = useRouter();
  const ruta = usePathname() || "/";
  const [usuario, setUsuario] = useState<Usuario | null>(null);

  const irAlLogin = useCallback(() => {
    const actual = window.location.pathname + window.location.search;
    router.replace(actual === "/" ? "/login" : `/login?next=${encodeURIComponent(actual)}`);
  }, [router]);

  const recargar = useCallback(async () => {
    try {
      setUsuario(await obtenerSesion());
    } catch {
      setUsuario(null);
      irAlLogin();
    }
  }, [irAlLogin]);

  // Se vuelve a consultar al cambiar de página: si el administrador desactivó la cuenta
  // o cambió el rol, se nota en la siguiente navegación.
  useEffect(() => {
    void recargar();
  }, [ruta, recargar]);

  const cerrar = useCallback(async () => {
    try {
      await cerrarSesion();
    } finally {
      setUsuario(null);
      router.replace("/login");
    }
  }, [router]);

  if (!usuario) return <>{cargando}</>;
  return <ContextoSesion.Provider value={{ usuario, cerrar, recargar }}>{children}</ContextoSesion.Provider>;
}
