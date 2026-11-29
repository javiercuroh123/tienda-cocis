"use client";

import Link from "next/link";
import { Avatar, Button, Card, SkeletonRows } from "../ui";
import { actividadPorUsuario, claveDia, cuentasPorRol } from "../../lib/inicio";
import type { Movimiento, Usuario } from "../../types";

interface EquipoCardProps {
  usuarios: Usuario[];
  movimientos: Movimiento[];
  cargando: boolean;
}

/** Inicio del administrador: cuentas por rol y actividad de cada persona en los últimos 7 días. */
export default function EquipoCard({ usuarios, movimientos, cargando }: EquipoCardProps) {
  const cuentas = cuentasPorRol(usuarios);
  const desde = new Date();
  desde.setDate(desde.getDate() - 6);
  const actividad = actividadPorUsuario(movimientos, claveDia(desde));
  const rolDe = (idUsuario: string) => usuarios.find((u) => u.idUsuario === idUsuario)?.rol;
  const nombresRol = { administrador: "Administrador", almacenero: "Almacenero", repartidor: "Repartidor" } as const;

  return (
    <Card
      title="Equipo"
      subtitle={cargando ? "Cargando cuentas…" : `${cuentas.activas} ${cuentas.activas === 1 ? "cuenta activa" : "cuentas activas"} de ${cuentas.total}`}
      actions={
        <Link href="/users">
          <Button variant="secondary" size="sm" icon="usuarios">
            Ir a Usuarios
          </Button>
        </Link>
      }
    >
      {cargando ? (
        <SkeletonRows rows={3} cols={2} />
      ) : (
        <>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(3, minmax(0, 1fr))", gap: 12 }}>
            {(
              [
                ["Administradores", cuentas.administrador],
                ["Almaceneros", cuentas.almacenero],
                ["Repartidores", cuentas.repartidor],
              ] as const
            ).map(([etiqueta, n]) => (
              <div key={etiqueta} style={{ padding: "12px 14px", border: "1px solid var(--borde)", borderRadius: 10 }}>
                <p className="num" style={{ fontSize: 22, fontWeight: 600 }}>
                  {n}
                </p>
                <p className="cell-sub">{etiqueta}</p>
              </div>
            ))}
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 10, paddingTop: 4 }}>
            <p style={{ fontWeight: 600, fontSize: 13 }}>Actividad por usuario · últimos 7 días</p>
            {actividad.length === 0 ? (
              <p className="cell-sub">Sin movimientos en los últimos 7 días.</p>
            ) : (
              actividad.map((a) => {
                const rol = rolDe(a.idUsuario);
                return (
                  <div key={a.idUsuario} style={{ display: "flex", alignItems: "center", gap: 12 }}>
                    <Avatar nombre={a.nombre} />
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <p className="cell-main">{a.nombre}</p>
                      {rol && <p className="cell-sub">{nombresRol[rol]}</p>}
                    </div>
                    <span className="num" style={{ fontSize: 13, whiteSpace: "nowrap" }}>
                      <strong style={{ fontWeight: 600 }}>{a.movimientos}</strong> mov · {a.unidades} uds
                    </span>
                  </div>
                );
              })
            )}
          </div>
        </>
      )}
    </Card>
  );
}
