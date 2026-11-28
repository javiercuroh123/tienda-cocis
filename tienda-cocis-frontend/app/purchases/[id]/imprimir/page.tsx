"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { Alert, Button, SkeletonRows } from "../../../../components/ui";
import { mensajeDeError } from "../../../../services/api";
import { obtenerOrden } from "../../../../services/purchaseService";
import { fechaHora, fechaSimple, numeroOrden, soles } from "../../../../lib/format";
import type { EstadoOrden, OrdenCompra } from "../../../../types";

interface ImprimirOrdenProps {
  params: Promise<{ id: string }>;
}

const etiquetas: Record<EstadoOrden, string> = {
  borrador: "Borrador",
  enviada: "Enviada",
  recibida: "Recibida",
  cancelada: "Cancelada",
};

/** Documento de la orden de compra para imprimir o guardar como PDF desde el navegador. */
export default function ImprimirOrdenPage({ params }: ImprimirOrdenProps) {
  const { id } = use(params);
  const [orden, setOrden] = useState<OrdenCompra | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    obtenerOrden(id)
      .then(setOrden)
      .catch((err) => setError(mensajeDeError(err)));
  }, [id]);

  if (error) return <Alert tone="danger" title="No se pudo cargar la orden">{error}</Alert>;
  if (!orden) return <SkeletonRows rows={6} cols={4} />;

  const dato = (titulo: string, valor: string) => (
    <div>
      <p className="cell-sub">{titulo}</p>
      <p style={{ fontWeight: 500 }}>{valor}</p>
    </div>
  );

  return (
    <>
      <div className="solo-pantalla" style={{ display: "flex", gap: 8 }}>
        <Link href="/purchases">
          <Button variant="secondary" icon="chevron-izquierda">
            Volver a compras
          </Button>
        </Link>
        <Button icon="imprimir" onClick={() => window.print()}>
          Imprimir
        </Button>
      </div>

      <article className="documento-impresion">
        <header style={{ display: "flex", alignItems: "flex-start", gap: 16, paddingBottom: 20, borderBottom: "2px solid var(--texto)" }}>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/logo.svg" alt="" width={44} height={44} />
          <div style={{ flex: 1 }}>
            <p style={{ fontSize: 20, fontWeight: 700 }}>TiendaCocis</p>
            <p className="cell-sub">Almacén y logística</p>
          </div>
          <div style={{ textAlign: "right" }}>
            <p style={{ fontSize: 13, textTransform: "uppercase", letterSpacing: 0.6, color: "var(--texto-2)" }}>Orden de compra</p>
            <p style={{ fontSize: 22, fontWeight: 700 }}>{numeroOrden(orden.numero)}</p>
            <p className="cell-sub">{etiquetas[orden.estado]}</p>
          </div>
        </header>

        <section style={{ display: "grid", gridTemplateColumns: "repeat(2, minmax(0, 1fr))", gap: 16, padding: "20px 0" }}>
          {dato("Proveedor", orden.nombreProveedor || "")}
          {dato("Teléfono del proveedor", orden.telefonoProveedor || "—")}
          {dato("Almacén de destino", orden.nombreAlmacen || "")}
          {dato("Fecha de emisión", fechaHora(orden.fechaCreacion))}
          {dato("Fecha esperada", orden.fechaEsperada ? fechaSimple(orden.fechaEsperada) : "Sin fecha")}
          {dato("Creada por", orden.nombreUsuario || "")}
          {orden.fechaRecepcion && dato("Recibida", `${fechaHora(orden.fechaRecepcion)} · ${orden.nombreUsuarioRecepcion}`)}
        </section>

        <table className="table">
          <thead>
            <tr>
              <th>Producto</th>
              <th className="derecha">Cantidad</th>
              <th className="derecha">Precio unitario</th>
              <th className="derecha">Subtotal</th>
            </tr>
          </thead>
          <tbody>
            {orden.detalles.map((d) => (
              <tr key={d.idProducto}>
                <td className="cell-main">{d.nombreProducto}</td>
                <td className="derecha num">{d.cantidad}</td>
                <td className="derecha num">{soles(d.precioCompra)}</td>
                <td className="derecha num">{soles(d.subtotal ?? 0)}</td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <td colSpan={3} className="derecha" style={{ fontWeight: 600 }}>
                Total
              </td>
              <td className="derecha num" style={{ fontWeight: 700 }}>
                {soles(orden.total)}
              </td>
            </tr>
          </tfoot>
        </table>

        {orden.nota && (
          <section style={{ paddingTop: 20 }}>
            <p className="cell-sub">Nota</p>
            <p>{orden.nota}</p>
          </section>
        )}
      </article>
    </>
  );
}
