"use client";

import { useEffect, useMemo, useState, type FormEvent } from "react";
import {
  Alert,
  Badge,
  Button,
  Card,
  ConfirmModal,
  EmptyState,
  IconButton,
  Input,
  Modal,
  PageHeader,
  Pagination,
  SkeletonRows,
  usePaginacion,
  useToast,
  type TonoBadge,
} from "../../components/ui";
import { Icon } from "../../components/icons";
import { useResumen } from "../../components/shell";
import { useSesion } from "../../components/sesion";
import PurchaseForm, { type InicialOrden } from "../../components/purchaseForm";
import { mensajeDeError } from "../../services/api";
import { almacenService, proveedorService } from "../../services/catalogService";
import { obtenerProductos } from "../../services/productService";
import { cambiarEstadoOrden, eliminarOrden, obtenerOrdenes } from "../../services/purchaseService";
import { descargarCSV, fechaHora, fechaSimple, numeroOrden, soles } from "../../lib/format";
import type { Almacen, EstadoOrden, OrdenCompra, Producto, Proveedor } from "../../types";

const ESTADOS: EstadoOrden[] = ["borrador", "enviada", "recibida", "cancelada"];

const etiquetas: Record<EstadoOrden, string> = {
  borrador: "Borrador",
  enviada: "Enviada",
  recibida: "Recibida",
  cancelada: "Cancelada",
};

const tonos: Record<EstadoOrden, TonoBadge> = {
  borrador: "neutral",
  enviada: "info",
  recibida: "success",
  cancelada: "danger",
};

// Fecha local AAAA-MM-DD (toISOString usaría UTC y daría el día siguiente por la noche en Perú).
const hoy = () => new Date().toLocaleDateString("en-CA");
const atrasada = (o: OrdenCompra) => o.estado === "enviada" && o.fechaEsperada !== "" && o.fechaEsperada < hoy();
const unidades = (o: OrdenCompra) => o.detalles.reduce((t, d) => t + d.cantidad, 0);

type Confirmacion = { orden: OrdenCompra; accion: "cancelar" | "eliminar" };

export default function PurchasesPage() {
  const toast = useToast();
  const { recargar } = useResumen();
  const { usuario } = useSesion();
  const [ordenes, setOrdenes] = useState<OrdenCompra[]>([]);
  const [productos, setProductos] = useState<Producto[]>([]);
  const [proveedores, setProveedores] = useState<Proveedor[]>([]);
  const [almacenes, setAlmacenes] = useState<Almacen[]>([]);
  const [pestana, setPestana] = useState<EstadoOrden | "todas">("todas");
  const [busqueda, setBusqueda] = useState("");
  const [panel, setPanel] = useState<null | "nueva" | OrdenCompra>(null);
  const [inicial, setInicial] = useState<InicialOrden | undefined>(undefined);
  const [aRecibir, setARecibir] = useState<OrdenCompra | null>(null);
  const [confirmacion, setConfirmacion] = useState<Confirmacion | null>(null);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState("");

  const cargar = async () => {
    try {
      setOrdenes(await obtenerOrdenes());
    } catch (err) {
      setError(mensajeDeError(err));
    } finally {
      setCargando(false);
    }
  };

  useEffect(() => {
    cargar();
    Promise.all([obtenerProductos(), proveedorService.listar(), almacenService.listar()])
      .then(([prods, provs, alms]) => {
        setProductos(prods || []);
        setProveedores(provs);
        setAlmacenes(alms);
        // «Pedir» desde el Inicio: /purchases?nuevo=1&producto=…&almacen=…&cantidad=…
        const q = new URLSearchParams(window.location.search);
        if (q.get("nuevo") === "1") {
          const producto = q.get("producto");
          setInicial(producto ? { idProducto: producto, idAlmacen: q.get("almacen") || "", cantidad: Math.max(1, Number(q.get("cantidad")) || 1) } : undefined);
          setPanel("nueva");
          window.history.replaceState(null, "", "/purchases");
        }
      })
      .catch((err) => setError(mensajeDeError(err)));
  }, []);

  const filtradas = useMemo(() => {
    const q = busqueda.trim().toLowerCase();
    return ordenes.filter(
      (o) =>
        (pestana === "todas" || o.estado === pestana) &&
        (!q || (o.nombreProveedor || "").toLowerCase().includes(q) || numeroOrden(o.numero).toLowerCase().includes(q))
    );
  }, [ordenes, pestana, busqueda]);
  const pag = usePaginacion(filtradas, 10);

  /** Ejecuta una operación, muestra el aviso y vuelve a consultar la lista. */
  const ejecutar = async (operacion: () => Promise<unknown>, titulo: string, descripcion?: string) => {
    try {
      setError("");
      await operacion();
      toast({ titulo, descripcion });
    } catch (err) {
      setError(mensajeDeError(err));
    }
    await cargar();
    recargar();
  };

  const abrirNueva = () => {
    setInicial(undefined);
    setPanel("nueva");
  };

  const confirmarRecepcion = async (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    if (!aRecibir) return;
    const o = aRecibir;
    setARecibir(null);
    const n = unidades(o);
    await ejecutar(() => cambiarEstadoOrden(o.idOrden, "recibida"), "Orden recibida", `Entraron ${n} ${n === 1 ? "unidad" : "unidades"} a ${o.nombreAlmacen}`);
  };

  const exportar = () =>
    descargarCSV(
      "ordenes-compra.csv",
      ["N.º", "Fecha", "Proveedor", "Almacén de destino", "Fecha esperada", "Productos", "Estado", "Total (S/)"],
      filtradas.map((o) => [
        numeroOrden(o.numero),
        fechaHora(o.fechaCreacion),
        o.nombreProveedor || "",
        o.nombreAlmacen || "",
        o.fechaEsperada,
        o.detalles.map((d) => `${d.nombreProducto} x${d.cantidad}`).join(", "),
        etiquetas[o.estado],
        o.total.toFixed(2),
      ])
    );

  const editando = panel && panel !== "nueva" ? panel : null;

  return (
    <>
      <PageHeader
        title="Órdenes de compra"
        subtitle="Pedidos a proveedores y su recepción en el almacén"
        actions={
          <>
            <Button variant="secondary" icon="descargar" onClick={exportar} disabled={filtradas.length === 0}>
              Exportar
            </Button>
            <Button icon="mas" onClick={abrirNueva}>
              Nueva orden
            </Button>
          </>
        }
      />

      {error && <Alert tone="danger" title="No se pudo completar la operación">{error}</Alert>}

      <Card flush>
        <div className="tabs" role="tablist" aria-label="Estado de la orden">
          {(["todas", ...ESTADOS] as const).map((p) => {
            const n = p === "todas" ? ordenes.length : ordenes.filter((o) => o.estado === p).length;
            return (
              <button key={p} type="button" role="tab" aria-selected={pestana === p} className={`tab${pestana === p ? " active" : ""}`} onClick={() => setPestana(p)}>
                {p === "todas" ? "Todas" : etiquetas[p]}
                <span className="tab-count">{n}</span>
              </button>
            );
          })}
          <span className="toolbar-spacer" />
          <div style={{ width: 260, flexShrink: 0, padding: "8px 0" }}>
            <Input icon="buscar" placeholder="Buscar proveedor u OC…" aria-label="Buscar orden de compra" value={busqueda} onChange={(e) => setBusqueda(e.target.value)} />
          </div>
        </div>

        {cargando ? (
          <SkeletonRows rows={5} cols={6} />
        ) : filtradas.length === 0 ? (
          ordenes.length === 0 ? (
            <EmptyState icon="compras" title="Aún no hay órdenes de compra" description="Crea una orden o usa «Pedir» en los productos por reponer del Inicio." action={<Button icon="mas" onClick={abrirNueva}>Nueva orden</Button>} />
          ) : (
            <EmptyState icon="buscar" title="Sin órdenes en esta vista" description="Prueba con otra pestaña o búsqueda." />
          )
        ) : (
          <>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Orden</th>
                    <th>Proveedor</th>
                    <th>Productos</th>
                    <th>Fecha esperada</th>
                    <th className="derecha">Total</th>
                    <th>Estado</th>
                    <th className="derecha">Acciones</th>
                  </tr>
                </thead>
                <tbody>
                  {pag.visibles.map((o) => (
                    <tr key={o.idOrden}>
                      <td style={{ whiteSpace: "nowrap" }}>
                        <p style={{ fontSize: 13, fontWeight: 500 }}>{numeroOrden(o.numero)}</p>
                        <p className="cell-sub">{fechaHora(o.fechaCreacion)}</p>
                      </td>
                      <td>
                        <p className="cell-main">{o.nombreProveedor}</p>
                        <p className="cell-sub" style={{ display: "flex", alignItems: "center", gap: 4 }}>
                          <Icon name="almacen" size={12} />
                          {o.nombreAlmacen}
                        </p>
                      </td>
                      <td style={{ maxWidth: 240 }}>
                        <p style={{ fontSize: 13, fontWeight: 500 }}>
                          {o.detalles.length} {o.detalles.length === 1 ? "producto" : "productos"} · {unidades(o)} uds.
                        </p>
                        <p className="cell-sub clamp-2" title={o.detalles.map((d) => `${d.nombreProducto} ×${d.cantidad}`).join("\n")}>
                          {o.detalles.map((d) => `${d.nombreProducto} ×${d.cantidad}`).join(" · ")}
                        </p>
                      </td>
                      <td style={{ whiteSpace: "nowrap" }}>
                        {o.fechaEsperada ? (
                          <span style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 13 }}>
                            {fechaSimple(o.fechaEsperada)}
                            {atrasada(o) && <Badge tone="warning">Atrasada</Badge>}
                          </span>
                        ) : (
                          <span style={{ fontSize: 13, color: "var(--texto-3)" }}>Sin fecha</span>
                        )}
                      </td>
                      <td className="derecha" style={{ whiteSpace: "nowrap", fontWeight: 500 }}>
                        {soles(o.total)}
                      </td>
                      <td>
                        <Badge tone={tonos[o.estado]} dot>
                          {etiquetas[o.estado]}
                        </Badge>
                      </td>
                      <td className="derecha">
                        <div className="row-actions">
                          {o.siguientes.includes("enviada") && (
                            <Button variant="secondary" size="sm" icon="flecha-derecha" onClick={() => ejecutar(() => cambiarEstadoOrden(o.idOrden, "enviada"), "Orden enviada", `${numeroOrden(o.numero)} · ${o.nombreProveedor}`)}>
                              Enviar
                            </Button>
                          )}
                          {o.siguientes.includes("recibida") && (
                            <Button variant="secondary" size="sm" icon="entrada" onClick={() => setARecibir(o)}>
                              Recibir
                            </Button>
                          )}
                          <IconButton icon="imprimir" label={`Imprimir ${numeroOrden(o.numero)}`} onClick={() => window.open(`/purchases/${encodeURIComponent(o.idOrden)}/imprimir`, "_blank")} />
                          {o.estado === "borrador" && <IconButton icon="editar" label={`Editar ${numeroOrden(o.numero)}`} onClick={() => setPanel(o)} />}
                          {o.estado === "borrador" && <IconButton icon="eliminar" tone="danger" label={`Eliminar ${numeroOrden(o.numero)}`} onClick={() => setConfirmacion({ orden: o, accion: "eliminar" })} />}
                          {o.siguientes.includes("cancelada") && <IconButton icon="cerrar" tone="danger" label={`Cancelar ${numeroOrden(o.numero)}`} onClick={() => setConfirmacion({ orden: o, accion: "cancelar" })} />}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Pagination {...pag} sustantivo="órdenes" />
          </>
        )}
      </Card>

      <PurchaseForm
        abierto={panel !== null}
        orden={editando}
        inicial={panel === "nueva" ? inicial : undefined}
        productos={productos}
        proveedores={proveedores}
        almacenes={almacenes}
        onCerrar={() => setPanel(null)}
        onGuardada={async () => {
          setPanel(null);
          await cargar();
          recargar();
        }}
      />

      <ConfirmModal
        abierto={Boolean(confirmacion)}
        titulo={confirmacion?.accion === "eliminar" ? "¿Eliminar esta orden?" : "¿Cancelar esta orden?"}
        mensaje={
          confirmacion
            ? confirmacion.accion === "eliminar"
              ? `${numeroOrden(confirmacion.orden.numero)} se eliminará con sus productos. Esta acción no se puede deshacer.`
              : `${numeroOrden(confirmacion.orden.numero)} para ${confirmacion.orden.nombreProveedor} pasará a Cancelada. El stock no cambia.`
            : ""
        }
        textoConfirmar={confirmacion?.accion === "eliminar" ? "Sí, eliminar orden" : "Sí, cancelar orden"}
        textoCancelar="No, mantener"
        onCancelar={() => setConfirmacion(null)}
        onConfirmar={async () => {
          if (!confirmacion) return;
          const { orden: o, accion } = confirmacion;
          setConfirmacion(null);
          if (accion === "eliminar") await ejecutar(() => eliminarOrden(o.idOrden), "Orden eliminada", numeroOrden(o.numero));
          else await ejecutar(() => cambiarEstadoOrden(o.idOrden, "cancelada"), "Orden cancelada", `${numeroOrden(o.numero)} · ${o.nombreProveedor}`);
        }}
      />

      <Modal
        abierto={Boolean(aRecibir)}
        titulo="Recibir orden"
        subtitulo={aRecibir ? `${numeroOrden(aRecibir.numero)} · ${aRecibir.nombreProveedor}` : undefined}
        ancho={560}
        onCerrar={() => setARecibir(null)}
        onSubmit={confirmarRecepcion}
        footer={
          <>
            <Button variant="secondary" onClick={() => setARecibir(null)}>
              Cancelar
            </Button>
            <Button type="submit">Sumar al stock y recibir</Button>
          </>
        }
      >
        {aRecibir && (
          <>
            <p style={{ fontSize: 14 }}>
              Se registrará una entrada por producto en <strong>{aRecibir.nombreAlmacen}</strong>.
            </p>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Producto</th>
                    <th className="derecha">Cantidad</th>
                    <th className="derecha">Subtotal</th>
                  </tr>
                </thead>
                <tbody>
                  {aRecibir.detalles.map((d) => (
                    <tr key={d.idProducto}>
                      <td className="cell-main" style={{ overflowWrap: "anywhere" }}>{d.nombreProducto}</td>
                      <td className="derecha">{d.cantidad}</td>
                      <td className="derecha">{soles(d.subtotal ?? 0)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className="field-help" style={{ display: "flex", alignItems: "center", gap: 6 }}>
              <Icon name="usuarios" size={14} />
              Se registrará a nombre de <strong>{usuario.nombre}</strong>
            </p>
          </>
        )}
      </Modal>
    </>
  );
}
