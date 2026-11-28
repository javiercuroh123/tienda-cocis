"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Icon, type NombreIcono } from "./icons";
import { Alert, Avatar, Button, EmptyState, Input, Modal, SkeletonRows, ToastProvider, useToast } from "./ui";
import { SesionProvider, useSesion } from "./sesion";
import { obtenerInventario } from "../services/inventoryService";
import { obtenerEntregas } from "../services/logisticsService";
import { obtenerOrdenes } from "../services/purchaseService";
import { cambiarClave } from "../services/authService";
import { mensajeDeError } from "../services/api";
import { NOMBRE_ROL, inicioDe, puede, puedeVerRuta } from "../lib/permisos";

interface ItemMenu {
  ruta: string;
  texto: string;
  icono: NombreIcono;
  contador?: "stockBajo" | "entregasPendientes" | "ordenesPorRecibir";
}

const GRUPOS: { titulo: string; items: ItemMenu[] }[] = [
  { titulo: "General", items: [{ ruta: "/", texto: "Inicio", icono: "dashboard" }] },
  {
    titulo: "Inventario",
    items: [
      { ruta: "/products", texto: "Productos", icono: "paquete" },
      { ruta: "/inventory", texto: "Inventario", icono: "inventario", contador: "stockBajo" },
      { ruta: "/movements", texto: "Movimientos", icono: "movimientos" },
    ],
  },
  {
    titulo: "Logística",
    items: [
      { ruta: "/purchases", texto: "Compras", icono: "compras", contador: "ordenesPorRecibir" },
      { ruta: "/deliveries", texto: "Entregas", icono: "entregas", contador: "entregasPendientes" },
      { ruta: "/transports", texto: "Transportes", icono: "camion" },
    ],
  },
  {
    titulo: "Catálogos",
    items: [
      { ruta: "/warehouses", texto: "Almacenes", icono: "almacen" },
      { ruta: "/suppliers", texto: "Proveedores", icono: "proveedor" },
      { ruta: "/users", texto: "Usuarios", icono: "usuarios" },
    ],
  },
];

function itemActual(ruta: string) {
  for (const g of GRUPOS)
    for (const i of g.items) if (i.ruta === "/" ? ruta === "/" : ruta === i.ruta || ruta.startsWith(i.ruta + "/")) return { grupo: g.titulo, item: i };
  return null;
}

interface Resumen {
  stockBajo: number;
  entregasPendientes: number;
  ordenesPorRecibir: number;
  conectado: boolean | null;
  recargar: () => void;
}

const ContextoResumen = createContext<Resumen>({ stockBajo: 0, entregasPendientes: 0, ordenesPorRecibir: 0, conectado: null, recargar: () => {} });

/** Contadores del menú: registros con stock ≤ mínimo y entregas pendientes. Las páginas llaman a recargar() tras cambiar datos. */
export function useResumen() {
  return useContext(ContextoResumen);
}

/** /login va sin menú ni sesión; el resto de páginas exige haber iniciado sesión. */
export default function AppShell({ children }: { children: ReactNode }) {
  const ruta = usePathname() || "/";
  if (ruta === "/login") return <ToastProvider>{children}</ToastProvider>;
  return (
    <SesionProvider
      cargando={
        <div className="page" aria-busy="true">
          <SkeletonRows rows={6} cols={4} />
        </div>
      }
    >
      <ToastProvider>
        <Marco>{children}</Marco>
      </ToastProvider>
    </SesionProvider>
  );
}

function CambiarClaveModal({ abierto, onCerrar }: { abierto: boolean; onCerrar: () => void }) {
  const toast = useToast();
  const [actual, setActual] = useState("");
  const [nueva, setNueva] = useState("");
  const [repetida, setRepetida] = useState("");
  const [error, setError] = useState("");
  const [guardando, setGuardando] = useState(false);

  function cerrar() {
    setActual("");
    setNueva("");
    setRepetida("");
    setError("");
    onCerrar();
  }

  async function guardar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (nueva.length < 8) return setError("La contraseña nueva debe tener al menos 8 caracteres.");
    if (nueva !== repetida) return setError("Las contraseñas nuevas no coinciden.");
    setGuardando(true);
    try {
      await cambiarClave(actual, nueva);
      toast({ titulo: "Contraseña actualizada" });
      cerrar();
    } catch (err) {
      setError(mensajeDeError(err));
    } finally {
      setGuardando(false);
    }
  }

  return (
    <Modal
      abierto={abierto}
      titulo="Cambiar contraseña"
      subtitulo="Usa al menos 8 caracteres."
      onCerrar={cerrar}
      onSubmit={guardar}
      ancho={440}
      footer={
        <>
          <Button variant="secondary" onClick={cerrar}>
            Cancelar
          </Button>
          <Button type="submit" disabled={guardando}>
            {guardando ? "Guardando…" : "Guardar"}
          </Button>
        </>
      }
    >
      <div style={{ display: "grid", gap: 16 }}>
        {error && <Alert tone="danger">{error}</Alert>}
        <Input id="clave-actual" label="Contraseña actual" type="password" autoComplete="current-password" value={actual} onChange={(e) => setActual(e.target.value)} required />
        <Input id="clave-nueva" label="Contraseña nueva" type="password" autoComplete="new-password" value={nueva} onChange={(e) => setNueva(e.target.value)} required />
        <Input id="clave-repetida" label="Repite la contraseña nueva" type="password" autoComplete="new-password" value={repetida} onChange={(e) => setRepetida(e.target.value)} required />
      </div>
    </Modal>
  );
}

/** Nombre y rol en la barra superior, con cambiar contraseña y cerrar sesión. */
function MenuUsuario() {
  const { usuario, cerrar } = useSesion();
  const [abierto, setAbierto] = useState(false);
  const [cambiando, setCambiando] = useState(false);
  const contenedor = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!abierto) return;
    const fuera = (e: MouseEvent) => {
      if (!contenedor.current?.contains(e.target as Node)) setAbierto(false);
    };
    document.addEventListener("mousedown", fuera);
    return () => document.removeEventListener("mousedown", fuera);
  }, [abierto]);

  return (
    <div className="user-menu" ref={contenedor}>
      <button type="button" className="user-menu-btn" aria-haspopup="menu" aria-expanded={abierto} onClick={() => setAbierto((a) => !a)}>
        <Avatar nombre={usuario.nombre} />
        <span className="user-menu-text">
          <span className="user-menu-name">{usuario.nombre}</span>
          <span className="user-menu-role">{NOMBRE_ROL[usuario.rol]}</span>
        </span>
        <Icon name="chevron-abajo" size={16} />
      </button>
      {abierto && (
        <div className="user-menu-list" role="menu">
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setAbierto(false);
              setCambiando(true);
            }}
          >
            <Icon name="candado" size={16} />
            Cambiar contraseña
          </button>
          <button type="button" role="menuitem" onClick={() => void cerrar()}>
            <Icon name="salir" size={16} />
            Cerrar sesión
          </button>
        </div>
      )}
      <CambiarClaveModal abierto={cambiando} onCerrar={() => setCambiando(false)} />
    </div>
  );
}

function Marco({ children }: { children: ReactNode }) {
  const ruta = usePathname() || "/";
  const router = useRouter();
  const { usuario } = useSesion();
  const rol = usuario.rol;
  const veInventario = puedeVerRuta(rol, "/inventory");
  const veCompras = puede(rol, "compras", false);
  const permitida = puedeVerRuta(rol, ruta);
  const [menuAbierto, setMenuAbierto] = useState(false);
  const [resumen, setResumen] = useState({ stockBajo: 0, entregasPendientes: 0, ordenesPorRecibir: 0, conectado: null as boolean | null });

  // El repartidor no tiene Inicio: va directo a sus entregas.
  useEffect(() => {
    if (ruta === "/" && !permitida) router.replace(inicioDe(rol));
  }, [ruta, permitida, rol, router]);

  const recargar = useCallback(() => {
    // Los contadores de stock bajo y de compras solo se piden si el rol puede ver esas páginas.
    Promise.all([
      veInventario ? obtenerInventario("estandar") : Promise.resolve(null),
      obtenerEntregas(),
      veCompras ? obtenerOrdenes() : Promise.resolve(null),
    ])
      .then(([inv, ent, ord]) =>
        setResumen({
          stockBajo: (inv || []).filter((i) => i.stock <= i.stockMin).length,
          entregasPendientes: ent.filter((e) => e.estado === "pendiente").length,
          ordenesPorRecibir: (ord || []).filter((o) => o.estado === "enviada").length,
          conectado: true,
        })
      )
      .catch(() => setResumen((r) => ({ ...r, conectado: false })));
  }, [veInventario, veCompras]);

  useEffect(() => {
    recargar();
    setMenuAbierto(false);
  }, [ruta, recargar]);

  const grupos = GRUPOS.map((g) => ({ ...g, items: g.items.filter((i) => puedeVerRuta(rol, i.ruta)) })).filter((g) => g.items.length > 0);
  const actual = itemActual(ruta);
  const subpagina = ruta.endsWith("/create") ? "Nuevo" : ruta.endsWith("/imprimir") ? "Imprimir" : null;

  return (
    <ContextoResumen.Provider value={{ ...resumen, recargar }}>
      <>
        <div className={`app-shell${menuAbierto ? " menu-abierto" : ""}`}>
          <aside className="sidebar" aria-label="Menú principal">
            <Link href={inicioDe(rol)} className="sidebar-brand">
              <span className="logo">
                <Icon name="paquete" size={18} />
              </span>
              <span>
                <span className="sidebar-brand-name" style={{ display: "block" }}>
                  TiendaCocis
                </span>
                <span className="sidebar-brand-sub">Almacén y logística</span>
              </span>
            </Link>

            <nav className="nav">
              {grupos.map((g) => (
                <div key={g.titulo} className="nav-group">
                  <p className="nav-group-label">{g.titulo}</p>
                  {g.items.map((i) => {
                    const activo = actual?.item.ruta === i.ruta;
                    const n = i.contador ? resumen[i.contador] : 0;
                    return (
                      <Link key={i.ruta} href={i.ruta} className={`nav-item${activo ? " active" : ""}`} aria-current={activo ? "page" : undefined}>
                        <Icon name={i.icono} size={18} />
                        <span className="nav-item-label">{i.texto}</span>
                        {n > 0 && (
                          <span className="nav-count" aria-label={`${n} pendientes`}>
                            {n}
                          </span>
                        )}
                      </Link>
                    );
                  })}
                </div>
              ))}
            </nav>

            <div className="sidebar-footer">
              <span className="logo" style={{ background: "var(--sb-activo)", color: "var(--sb-texto)" }}>
                <Icon name="almacen" size={16} />
              </span>
              <div style={{ minWidth: 0 }}>
                <p className="sidebar-footer-title">{NOMBRE_ROL[rol]}</p>
                <p className="sidebar-brand-sub">
                  <span
                    className="status-dot"
                    style={{ background: resumen.conectado === false ? "var(--peligro)" : resumen.conectado ? "var(--exito)" : "var(--neutro)" }}
                  />
                  {resumen.conectado === false ? "API sin conexión" : resumen.conectado ? "API conectada" : "Conectando…"}
                </p>
              </div>
            </div>
          </aside>
          <div className="sidebar-backdrop" onClick={() => setMenuAbierto(false)} />

          <div className="app-main">
            <header className="topbar">
              <button type="button" className="icon-btn menu-toggle" aria-label="Abrir menú" onClick={() => setMenuAbierto(true)}>
                <Icon name="menu" size={20} />
              </button>
              <div className="breadcrumbs">
                {actual ? (
                  <>
                    <span>{actual.grupo}</span>
                    <Icon name="chevron-derecha" size={14} />
                    {subpagina ? (
                      <>
                        <Link href={actual.item.ruta}>{actual.item.texto}</Link>
                        <Icon name="chevron-derecha" size={14} />
                        <strong>{subpagina}</strong>
                      </>
                    ) : (
                      <strong>{actual.item.texto}</strong>
                    )}
                  </>
                ) : (
                  <strong>TiendaCocis</strong>
                )}
              </div>
              {veInventario && (
                <Link
                  href="/inventory?filtro=bajo"
                  className="topbar-bell"
                  aria-label={resumen.stockBajo ? `${resumen.stockBajo} productos con stock bajo` : "Sin alertas de stock"}
                  title={resumen.stockBajo ? `${resumen.stockBajo} con stock bajo` : "Sin alertas de stock"}
                >
                  <Icon name="campana" size={18} />
                  {resumen.stockBajo > 0 && <span className="topbar-bell-dot" />}
                </Link>
              )}
              <MenuUsuario />
            </header>
            <main className="page">
              {permitida ? (
                children
              ) : ruta === "/" ? (
                <SkeletonRows rows={6} cols={4} />
              ) : (
                <EmptyState icon="candado" title="No tienes permiso para ver esta página" description={`Tu rol (${NOMBRE_ROL[rol]}) no incluye esta sección.`} />
              )}
            </main>
          </div>
        </div>
      </>
    </ContextoResumen.Provider>
  );
}
