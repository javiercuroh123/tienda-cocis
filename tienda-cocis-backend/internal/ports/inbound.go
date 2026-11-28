package ports

import "tienda-cocis-backend/internal/domain"

// ProductService define el puerto de entrada para casos de uso de productos.
type ProductService interface {
	ListarProductos() ([]domain.Product, error)
	ObtenerProducto(idProducto string) (*domain.Product, error)
	CrearProducto(producto domain.Product) (*domain.Product, error)
	ActualizarProducto(idProducto string, producto domain.Product) (*domain.Product, error)
	EliminarProducto(idProducto string) error
}

// InventoryService define el puerto de entrada para consultar existencias con Strategy.
type InventoryService interface {
	ListarInventario(estrategia string, idAlmacen string) ([]domain.Inventory, error)
	ObtenerInventario(idInventorio string, estrategia string) (*domain.Inventory, error)
	ActualizarStockMinimo(idInventorio string, stockMin int, estrategia string) (*domain.Inventory, error)
	EliminarInventario(idInventorio string) error
}

// CatalogService es el caso de uso genérico de consulta y edición de catálogos.
type CatalogService[T any] interface {
	Listar() ([]T, error)
	Crear(entidad T) (*T, error)
	Actualizar(id string, entidad T) (*T, error)
	Eliminar(id string) error
}

type MovementService interface {
	Registrar(solicitud domain.SolicitudMovimiento) ([]domain.Movimiento, error)
	Listar(idProducto, idAlmacen string) ([]domain.Movimiento, error)
}

type DeliveryService interface {
	Listar() ([]domain.Entrega, error)
	Crear(entrega domain.Entrega) (*domain.Entrega, error)
	ActualizarDetalles(idEntrega, idAlmacen string, detalles []domain.DetalleEntrega) (*domain.Entrega, error)
	CambiarEstado(idEntrega string, solicitud domain.SolicitudEstado) (*domain.Entrega, error)
}

// PurchaseService gestiona las órdenes de compra. Recibir una orden registra las
// entradas en la misma transacción que el cambio de estado.
type PurchaseService interface {
	Listar() ([]domain.OrdenCompra, error)
	Obtener(idOrden string) (*domain.OrdenCompra, error)
	Crear(orden domain.OrdenCompra) (*domain.OrdenCompra, error) // orden.IdUsuario es quien la crea
	Actualizar(idOrden string, orden domain.OrdenCompra) (*domain.OrdenCompra, error)
	Eliminar(idOrden string) error
	CambiarEstado(idOrden string, solicitud domain.SolicitudEstadoOrden) (*domain.OrdenCompra, error)
}

// AuthService inicia y cierra sesiones. El token es el código en claro de la cookie.
type AuthService interface {
	IniciarSesion(correo, clave string) (token string, usuario *domain.Usuario, err error)
	CerrarSesion(token string) error
	UsuarioDeSesion(token string) (*domain.Usuario, error)
	CambiarClave(idUsuario, claveActual, claveNueva string) error
	// AsegurarAdministrador pone la contraseña inicial de usr-admin si ningún administrador tiene una.
	AsegurarAdministrador(claveInicial string) error
}

// UserService gestiona las cuentas (solo administradores). idActor es quien hace el cambio.
type UserService interface {
	Listar() ([]domain.Usuario, error)
	Crear(solicitud domain.SolicitudUsuario) (*domain.Usuario, error)
	Actualizar(idActor, idUsuario string, solicitud domain.SolicitudUsuario) (*domain.Usuario, error)
	RestablecerClave(idUsuario, claveNueva string) error
	Eliminar(idActor, idUsuario string) error
}
