"use client";

import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Alert, Button, Drawer, IconButton, Input, Select, useToast } from "./ui";
import { mensajeDeError } from "../services/api";
import { actualizarOrden, crearOrden } from "../services/purchaseService";
import { numeroOrden, soles } from "../lib/format";
import type { Almacen, OrdenCompra, Producto, Proveedor } from "../types";

/** Datos con los que «Pedir» (Inicio) abre una orden nueva. */
export interface InicialOrden {
  idProducto: string;
  idAlmacen: string;
  cantidad: number;
}

interface Linea {
  idProducto: string;
  cantidad: number;
  precioCompra: number;
}

interface PurchaseFormProps {
  abierto: boolean;
  /** Orden en borrador a editar; null para una nueva. */
  orden: OrdenCompra | null;
  inicial?: InicialOrden;
  productos: Producto[];
  proveedores: Proveedor[];
  almacenes: Almacen[];
  onCerrar: () => void;
  onGuardada: (orden: OrdenCompra) => void;
}

const lineaVacia = (): Linea => ({ idProducto: "", cantidad: 1, precioCompra: 0 });
const porNombre = (a: Proveedor, b: Proveedor) => a.nombre.localeCompare(b.nombre, "es");
const redondear = (n: number) => Math.round(n * 100) / 100;

export default function PurchaseForm({ abierto, orden, inicial, productos, proveedores, almacenes, onCerrar, onGuardada }: PurchaseFormProps) {
  const toast = useToast();
  const [idProveedor, setIdProveedor] = useState("");
  const [idAlmacen, setIdAlmacen] = useState("");
  const [fechaEsperada, setFechaEsperada] = useState("");
  const [nota, setNota] = useState("");
  const [lineas, setLineas] = useState<Linea[]>([lineaVacia()]);
  const [enviando, setEnviando] = useState(false);
  const [error, setError] = useState("");

  const precioDe = (idProducto: string) => productos.find((p) => p.idProducto === idProducto)?.precioUnidad ?? 0;

  // Cada vez que se abre el panel se cargan los datos de la orden, los de «Pedir» o un formulario vacío.
  useEffect(() => {
    if (!abierto) return;
    setError("");
    if (orden) {
      setIdProveedor(orden.idProveedor);
      setIdAlmacen(orden.idAlmacen);
      setFechaEsperada(orden.fechaEsperada);
      setNota(orden.nota);
      setLineas(orden.detalles.map((d) => ({ idProducto: d.idProducto, cantidad: d.cantidad, precioCompra: d.precioCompra })));
      return;
    }
    const principal = (almacenes.find((a) => a.idAlmacen === "alm-principal") || almacenes[0])?.idAlmacen || "";
    if (inicial) {
      const proveedor = [...proveedores].sort(porNombre).find((p) => p.productos.includes(inicial.idProducto));
      setIdProveedor(proveedor?.idProveedor || "");
      setIdAlmacen(inicial.idAlmacen || principal);
      setLineas([{ idProducto: inicial.idProducto, cantidad: Math.max(1, inicial.cantidad), precioCompra: precioDe(inicial.idProducto) }]);
    } else {
      setIdProveedor("");
      setIdAlmacen(principal);
      setLineas([lineaVacia()]);
    }
    setFechaEsperada("");
    setNota("");
    // Solo al abrir: los catálogos ya están cargados cuando la página permite abrir el panel.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [abierto, orden, inicial]);

  const proveedor = proveedores.find((p) => p.idProveedor === idProveedor);
  // Se ofrecen los productos que vende el proveedor; si no tiene ninguno asociado, todos.
  const sinAsociados = Boolean(proveedor) && proveedor!.productos.length === 0;
  const ofrecidos = useMemo(
    () => (proveedor && proveedor.productos.length > 0 ? productos.filter((p) => proveedor.productos.includes(p.idProducto)) : productos),
    [proveedor, productos]
  );
  const total = redondear(lineas.reduce((t, l) => t + redondear(Number(l.cantidad) * Number(l.precioCompra)), 0));

  const cambiarLinea = (i: number, cambio: Partial<Linea>) => setLineas(lineas.map((l, j) => (j === i ? { ...l, ...cambio } : l)));

  const guardar = async (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    setEnviando(true);
    setError("");
    const datos = {
      idProveedor,
      idAlmacen,
      fechaEsperada,
      nota,
      detalles: lineas.map((l) => ({ idProducto: l.idProducto, cantidad: Number(l.cantidad), precioCompra: Number(l.precioCompra) })),
    };
    try {
      const guardada = orden ? await actualizarOrden(orden.idOrden, datos) : await crearOrden(datos);
      toast({
        titulo: orden ? "Orden actualizada" : "Orden creada",
        descripcion: `${numeroOrden(guardada.numero)} · ${guardada.nombreProveedor} · ${soles(guardada.total)}`,
      });
      onGuardada(guardada);
    } catch (err) {
      setError(mensajeDeError(err));
    } finally {
      setEnviando(false);
    }
  };

  return (
    <Drawer
      abierto={abierto}
      titulo={orden ? `Editar ${numeroOrden(orden.numero)}` : "Nueva orden de compra"}
      subtitulo={orden ? `${orden.nombreProveedor} · Borrador` : "Se crea como Borrador. Envíala al proveedor cuando esté lista."}
      onCerrar={onCerrar}
      onSubmit={guardar}
      footer={
        <>
          <Button variant="secondary" onClick={onCerrar}>
            Cancelar
          </Button>
          <Button type="submit" disabled={enviando}>
            {enviando ? "Guardando…" : orden ? "Guardar cambios" : "Crear orden"}
          </Button>
        </>
      }
    >
      {error && <Alert tone="danger" title="Revisa los datos">{error}</Alert>}
      <Select id="proveedor" label="Proveedor" value={idProveedor} onChange={(e) => setIdProveedor(e.target.value)} required autoFocus>
        <option value="">Seleccione un proveedor…</option>
        {[...proveedores].sort(porNombre).map((p) => (
          <option key={p.idProveedor} value={p.idProveedor}>
            {p.nombre}
          </option>
        ))}
      </Select>
      {sinAsociados && (
        <Alert tone="info" title="Este proveedor no tiene productos asociados">
          Se muestran todos los productos. Puedes asociarlos en Proveedores.
        </Alert>
      )}
      <Select id="almacen-destino" label="Almacén de destino" help="Al recibir la orden, los productos entran a este almacén." value={idAlmacen} onChange={(e) => setIdAlmacen(e.target.value)} required>
        <option value="">Seleccione un almacén…</option>
        {almacenes.map((a) => (
          <option key={a.idAlmacen} value={a.idAlmacen}>
            {a.nombre}
          </option>
        ))}
      </Select>
      <div style={{ maxWidth: 220 }}>
        <Input id="fecha-esperada" label="Fecha esperada (opcional)" type="date" value={fechaEsperada} onChange={(e) => setFechaEsperada(e.target.value)} />
      </div>
      <Input id="nota" label="Nota (opcional)" placeholder="Ej. Entregar por la puerta de carga" maxLength={250} value={nota} onChange={(e) => setNota(e.target.value)} />

      <div style={{ display: "flex", flexDirection: "column", gap: 10, paddingTop: 16, borderTop: "1px solid var(--borde)" }}>
        <div style={{ display: "flex", alignItems: "center" }}>
          <p style={{ flex: 1, fontWeight: 600 }}>Productos a pedir</p>
          <span className="cell-sub">
            {lineas.length} {lineas.length === 1 ? "línea" : "líneas"}
          </span>
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "minmax(0,1fr) 80px 104px auto", gap: 8 }} className="cell-sub">
          <span>Producto</span>
          <span>Cantidad</span>
          <span>Precio (S/)</span>
          <span style={{ width: 32 }} />
        </div>
        {lineas.map((linea, i) => (
          <div key={i} style={{ display: "grid", gridTemplateColumns: "minmax(0,1fr) 80px 104px auto", gap: 8, alignItems: "center" }}>
            <Select
              id={`oc-producto-${i}`}
              aria-label={`Producto de la línea ${i + 1}`}
              value={linea.idProducto}
              onChange={(e) => cambiarLinea(i, { idProducto: e.target.value, precioCompra: precioDe(e.target.value) })}
              required
            >
              <option value="">Seleccione un producto…</option>
              {ofrecidos.map((p) => (
                <option key={p.idProducto} value={p.idProducto}>
                  {p.nombreProducto}
                </option>
              ))}
              {/* Conserva la opción elegida aunque el proveedor ya no la ofrezca. */}
              {linea.idProducto && !ofrecidos.some((p) => p.idProducto === linea.idProducto) && (
                <option value={linea.idProducto}>{productos.find((p) => p.idProducto === linea.idProducto)?.nombreProducto || linea.idProducto}</option>
              )}
            </Select>
            <Input id={`oc-cantidad-${i}`} aria-label={`Cantidad de la línea ${i + 1}`} type="number" min="1" step="1" value={linea.cantidad} onChange={(e) => cambiarLinea(i, { cantidad: Number(e.target.value) })} required />
            <Input id={`oc-precio-${i}`} aria-label={`Precio de compra de la línea ${i + 1}`} type="number" min="0" step="0.01" value={linea.precioCompra} onChange={(e) => cambiarLinea(i, { precioCompra: Number(e.target.value) })} required />
            <IconButton icon="eliminar" tone="danger" label={`Quitar línea ${i + 1}`} disabled={lineas.length === 1} onClick={() => setLineas(lineas.filter((_, j) => j !== i))} />
            {linea.idProducto && (
              <p className="cell-sub" style={{ gridColumn: "1 / -1", marginTop: -4 }}>
                Subtotal {soles(redondear(Number(linea.cantidad) * Number(linea.precioCompra)))}
              </p>
            )}
          </div>
        ))}
        <div style={{ display: "flex", alignItems: "center" }}>
          <Button variant="subtle" size="sm" icon="mas" onClick={() => setLineas([...lineas, lineaVacia()])}>
            Agregar producto
          </Button>
          <span style={{ flex: 1 }} />
          <p style={{ fontWeight: 600 }}>Total {soles(total)}</p>
        </div>
      </div>
      <Alert tone="info" title="Flujo de estados">
        Borrador → Enviada → Recibida. Al recibir la orden, cada producto entra al almacén de destino en una sola operación.
      </Alert>
    </Drawer>
  );
}
