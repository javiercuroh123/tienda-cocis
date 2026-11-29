"use client";

import Link from "next/link";
import { Card, SkeletonRows } from "../ui";
import { Icon, type NombreIcono } from "../icons";
import { claveDia, movimientosDeHoy } from "../../lib/inicio";
import { hora } from "../../lib/format";
import type { Movimiento } from "../../types";

interface TurnoCardProps {
  idUsuario: string;
  movimientos: Movimiento[];
  porReponer: number;
  ordenesPorRecibir: number;
  entregasPorDespachar: number;
  cargando: boolean;
}

/**
 * Inicio del almacenero: lo que tiene pendiente y lo que registró hoy.
 * Devuelve dos tarjetas para ocupar las dos columnas de la fila.
 */
export default function TurnoCard({ idUsuario, movimientos, porReponer, ordenesPorRecibir, entregasPorDespachar, cargando }: TurnoCardProps) {
  const deHoy = movimientosDeHoy(movimientos, idUsuario, claveDia(new Date()));
  const pendientes: { etiqueta: string; n: number; href: string; icono: NombreIcono }[] = [
    { etiqueta: "Productos por reponer", n: porReponer, href: "/inventory?filtro=bajo", icono: "alerta" },
    { etiqueta: "Órdenes por recibir", n: ordenesPorRecibir, href: "/purchases", icono: "compras" },
    { etiqueta: "Entregas por despachar", n: entregasPorDespachar, href: "/deliveries?estado=asignada", icono: "entregas" },
  ];
  const total = pendientes.reduce((t, p) => t + p.n, 0);

  return (
    <>
      <Card title="Tu turno" subtitle={cargando ? "Revisando pendientes…" : total === 0 ? "No tienes pendientes por ahora" : `${total} ${total === 1 ? "pendiente" : "pendientes"} por atender`}>
        {cargando ? (
          <SkeletonRows rows={3} cols={2} />
        ) : (
          pendientes.map((p) => (
            <Link key={p.etiqueta} href={p.href} style={{ display: "flex", alignItems: "center", gap: 12, padding: "10px 12px", border: "1px solid var(--borde)", borderRadius: 10 }}>
              <span className="activity-icon" style={{ background: p.n > 0 ? "var(--adv-bg)" : "var(--hover)", color: p.n > 0 ? "var(--adv-fg)" : "var(--texto-3)" }}>
                <Icon name={p.icono} size={16} />
              </span>
              <span style={{ flex: 1, color: "var(--texto-2)" }}>{p.etiqueta}</span>
              <strong className="num" style={{ fontSize: 18, fontWeight: 600 }}>
                {p.n}
              </strong>
              <Icon name="chevron-derecha" size={16} />
            </Link>
          ))
        )}
      </Card>

      <Card title="Tus movimientos de hoy" subtitle={cargando ? undefined : `${deHoy.length} ${deHoy.length === 1 ? "registro" : "registros"} a tu nombre`}>
        {cargando ? (
          <SkeletonRows rows={3} cols={1} />
        ) : deHoy.length === 0 ? (
          <p style={{ color: "var(--texto-2)" }}>Aún no registras movimientos hoy.</p>
        ) : (
          deHoy.slice(0, 5).map((m) => {
            const entrada = m.tipo === "entrada";
            return (
              <div key={m.idMovimiento} style={{ display: "flex", alignItems: "center", gap: 12 }}>
                <span className="activity-icon" style={{ background: entrada ? "var(--exito-bg)" : "var(--adv-bg)", color: entrada ? "var(--exito-fg)" : "var(--adv-fg)" }}>
                  <Icon name={entrada ? "entrada" : "salida"} size={16} />
                </span>
                <div style={{ flex: 1, minWidth: 0 }}>
                  <p style={{ fontSize: 13, fontWeight: 500 }}>
                    {entrada ? "Entrada" : "Salida"} de {m.cantidad} uds
                  </p>
                  <p className="cell-sub">
                    {m.nombreProducto} · {m.nombreAlmacen}
                  </p>
                </div>
                <span className="cell-sub" style={{ whiteSpace: "nowrap" }}>
                  {hora(m.fechaHora)}
                </span>
              </div>
            );
          })
        )}
      </Card>
    </>
  );
}
