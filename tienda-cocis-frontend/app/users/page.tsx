"use client";

import { useState, type FormEvent } from "react";
import CatalogPage from "../../components/catalogPage";
import { Icon } from "../../components/icons";
import { Alert, Badge, Button, Input, Modal, useToast } from "../../components/ui";
import { mensajeDeError } from "../../services/api";
import { userService } from "../../services/userService";
import { NOMBRE_ROL } from "../../lib/permisos";
import type { Rol, Usuario } from "../../types";

const ROLES: Rol[] = ["administrador", "almacenero", "repartidor"];

/** Un usuario con movimientos no se puede borrar (la base lo impide): se sugiere desactivarlo. */
const servicio = {
  ...userService,
  eliminar: async (id: string) => {
    try {
      return await userService.eliminar(id);
    } catch (err) {
      const mensaje = mensajeDeError(err);
      throw new Error(mensaje.includes("en uso") ? `${mensaje}. Desactívalo en su lugar: conservará su historial.` : mensaje);
    }
  },
};

export default function UsersPage() {
  const toast = useToast();
  const [restableciendo, setRestableciendo] = useState<Usuario | null>(null);
  const [clave, setClave] = useState("");
  const [error, setError] = useState("");
  const [guardando, setGuardando] = useState(false);

  const cerrar = () => {
    setRestableciendo(null);
    setClave("");
    setError("");
  };

  async function restablecer(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!restableciendo) return;
    if (clave.length < 8) return setError("La contraseña debe tener al menos 8 caracteres.");
    setGuardando(true);
    try {
      await userService.restablecerClave(restableciendo.idUsuario, clave);
      toast({ titulo: "Contraseña restablecida", descripcion: `${restableciendo.nombre} deberá entrar con la nueva contraseña` });
      cerrar();
    } catch (err) {
      setError(mensajeDeError(err));
    } finally {
      setGuardando(false);
    }
  }

  return (
    <>
      <CatalogPage<Usuario>
        titulo="Usuarios"
        subtitulo="Cuentas de acceso y sus roles"
        sustantivo={["usuario", "usuarios"]}
        icono="usuarios"
        avatar
        servicio={servicio}
        clave="idUsuario"
        vacio={{ idUsuario: "", nombre: "", correo: "", rol: "almacenero", activo: true, clave: "" }}
        campos={[
          { nombre: "nombre", etiqueta: "Nombre", placeholder: "Ej. María Torres" },
          {
            nombre: "correo",
            etiqueta: "Correo",
            tipo: "email",
            placeholder: "nombre@tiendacocis.pe",
            formato: (u) => (
              <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                <Icon name="correo" size={14} />
                {u.correo}
              </span>
            ),
          },
          {
            nombre: "rol",
            etiqueta: "Rol",
            tipo: "select",
            opciones: ROLES.map((r) => ({ valor: r, etiqueta: NOMBRE_ROL[r] })),
          },
        ]}
        extraFormulario={(u, cambiar) => (
          <>
            {!u.idUsuario && (
              <Input
                id="clave"
                label="Contraseña inicial"
                type="password"
                autoComplete="new-password"
                help="Mínimo 8 caracteres. Compártela con la persona; luego puede cambiarla."
                minLength={8}
                value={u.clave || ""}
                onChange={(e) => cambiar({ ...u, clave: e.target.value })}
                required
              />
            )}
            <label style={{ display: "flex", alignItems: "center", gap: 8, fontSize: 14 }}>
              <input type="checkbox" checked={u.activo} onChange={(e) => cambiar({ ...u, activo: e.target.checked })} />
              Cuenta activa (puede iniciar sesión)
            </label>
          </>
        )}
        columnaExtra={{
          titulo: "Acceso",
          ancho: 230,
          celda: (u) => (
            <span style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
              <Badge tone={u.activo ? "success" : "neutral"} dot>
                {u.activo ? "Activo" : "Inactivo"}
              </Badge>
              <Button variant="subtle" size="sm" icon="candado" onClick={() => setRestableciendo(u)}>
                Restablecer
              </Button>
            </span>
          ),
        }}
      />

      <Modal
        abierto={Boolean(restableciendo)}
        titulo="Restablecer contraseña"
        subtitulo={restableciendo ? `${restableciendo.nombre} · se cerrarán sus sesiones abiertas` : undefined}
        onCerrar={cerrar}
        onSubmit={restablecer}
        ancho={440}
        footer={
          <>
            <Button variant="secondary" onClick={cerrar}>
              Cancelar
            </Button>
            <Button type="submit" disabled={guardando}>
              {guardando ? "Guardando…" : "Restablecer"}
            </Button>
          </>
        }
      >
        <div style={{ display: "grid", gap: 16 }}>
          {error && <Alert tone="danger">{error}</Alert>}
          <Input id="clave-restablecer" label="Contraseña nueva" type="password" autoComplete="new-password" help="Mínimo 8 caracteres." value={clave} onChange={(e) => setClave(e.target.value)} required />
        </div>
      </Modal>
    </>
  );
}
