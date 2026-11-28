// Tipos compartidos del frontend. Reflejan los structs del backend en Go
// (tienda-cocis-backend/internal/domain).

export type Estrategia = "estandar" | "liquidacion" | "volumen";

/** domain.Product */
export interface Producto {
  idProducto: string;
  nombreProducto: string;
  precioUnidad: number;
  categoria: string;
}

/** Cuerpo para crear/actualizar un producto (el backend genera el id). */
export type ProductoEntrada = Omit<Producto, "idProducto">;

/** domain.Inventory */
export interface Inventario {
  idInventorio: string;
  idProducto: string;
  nombreProducto?: string;
  precioUnidad?: number;
  idAlmacen: string;
  nombreAlmacen?: string;
  stock: number;
  stockMin: number;
  /** Fecha en formato ISO 8601 (time.Time de Go). */
  ultimaActualizacion: string;
  estrategiaAplicada?: Estrategia;
  valorCalculado?: number;
}

/** solicitudInventario (inventoryHandler.go): la cantidad cambia solo con movimientos. */
export interface InventarioEntrada {
  stockMin: number;
  estrategia: Estrategia;
}

// ---- Módulo logístico ----

export type Rol = "administrador" | "almacenero" | "repartidor";

/** Cuenta de acceso. "clave" solo se envía al crear (contraseña inicial). */
export interface Usuario {
  idUsuario: string;
  nombre: string;
  correo: string;
  rol: Rol;
  activo: boolean;
  clave?: string;
}

export interface Proveedor {
  idProveedor: string;
  nombre: string;
  telefono: string;
  /** idProducto asociados (producto_proveedor). */
  productos: string[];
}

export interface Almacen {
  idAlmacen: string;
  nombre: string;
  direccion: string;
}

export type TipoTransporte = "camion" | "furgoneta" | "moto";

export interface Transporte {
  idTransporte: string;
  placa: string;
  conductor: string;
  tipo: TipoTransporte;
}

export type TipoMovimiento = "entrada" | "salida" | "transferencia";

export interface Movimiento {
  idMovimiento: string;
  idProducto: string;
  nombreProducto?: string;
  idAlmacen: string;
  nombreAlmacen?: string;
  idUsuario: string;
  nombreUsuario?: string;
  tipo: "entrada" | "salida";
  cantidad: number;
  fechaHora: string;
  idTransferencia: string | null;
  /** Entrega que generó el movimiento (despacho o devolución); null si se registró a mano. */
  idEntrega: string | null;
  /** Orden de compra cuya recepción generó la entrada; null en los demás. */
  idOrdenCompra: string | null;
  /** Correlativo de esa orden (se muestra como OC-0001). */
  numeroOrden?: number;
}

/** domain.SolicitudMovimiento */
export interface MovimientoEntrada {
  tipo: TipoMovimiento;
  idProducto: string;
  idAlmacen: string;
  idAlmacenDestino?: string;
  cantidad: number;
  estrategia?: Estrategia;
}

export type EstadoEntrega = "pendiente" | "asignada" | "en_transito" | "entregada" | "cancelada";

export interface DetalleEntrega {
  idProducto: string;
  nombreProducto?: string;
  cantidad: number;
  /** Stock actual en el almacén de la entrega (solo lectura, lo calcula el backend). */
  disponible?: number;
}

export interface Entrega {
  idEntrega: string;
  idTransporte: string | null;
  placa?: string;
  /** Almacén de origen: al despachar se descuenta de aquí. */
  idAlmacen: string;
  nombreAlmacen?: string;
  destinatario: string;
  direccion: string;
  /** AAAA-MM-DD */
  fecha: string;
  estado: EstadoEntrega;
  /** Estados a los que puede pasar (calculado por el backend). */
  siguientes: EstadoEntrega[];
  detalles: DetalleEntrega[];
}

export type EntregaEntrada = Pick<Entrega, "destinatario" | "direccion" | "fecha" | "idAlmacen" | "detalles">;

/** domain.SolicitudEstado: idTransporte al asignar. El responsable lo pone el servidor (usuario de la sesión). */
export interface SolicitudEstado {
  estado: EstadoEntrega;
  idTransporte?: string;
}

// ---- Órdenes de compra ----

export type EstadoOrden = "borrador" | "enviada" | "recibida" | "cancelada";

export interface DetalleOrden {
  idProducto: string;
  nombreProducto?: string;
  cantidad: number;
  precioCompra: number;
  /** cantidad × precio, calculado por el backend. */
  subtotal?: number;
}

/** domain.OrdenCompra */
export interface OrdenCompra {
  idOrden: string;
  /** Correlativo; se muestra con numeroOrden() como OC-0001. */
  numero: number;
  idProveedor: string;
  nombreProveedor?: string;
  telefonoProveedor?: string;
  /** Almacén de destino: al recibir, el stock entra aquí. */
  idAlmacen: string;
  nombreAlmacen?: string;
  estado: EstadoOrden;
  /** Estados a los que puede pasar (calculado por el backend). */
  siguientes: EstadoOrden[];
  /** ISO 8601 en UTC. */
  fechaCreacion: string;
  /** AAAA-MM-DD o "" si no se indicó. */
  fechaEsperada: string;
  nota: string;
  idUsuario: string;
  nombreUsuario?: string;
  fechaRecepcion: string | null;
  nombreUsuarioRecepcion?: string;
  detalles: DetalleOrden[];
  total: number;
}

/** Cuerpo para crear o editar una orden (el creador lo pone el servidor). */
export interface OrdenCompraEntrada {
  idProveedor: string;
  idAlmacen: string;
  fechaEsperada: string;
  nota: string;
  detalles: { idProducto: string; cantidad: number; precioCompra: number }[];
}
