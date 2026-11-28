package ports

import (
	"tienda-cocis-backend/internal/domain"
	"time"
)

// ProductRepository define el puerto de salida para persistencia de productos.
type ProductRepository interface {
	ListarProductos() ([]domain.Product, error)
	BuscarProducto(idProducto string) (*domain.Product, error)
	GuardarProducto(producto domain.Product) error
	ModificarProducto(idProducto string, producto domain.Product) error
	BorrarProducto(idProducto string) error
}

// InventoryRepository consulta existencias. Las cantidades solo cambian mediante
// movimientos (InventarioTx); aquí únicamente se edita el stock mínimo.
type InventoryRepository interface {
	ListarInventario(idAlmacen string) ([]domain.Inventory, error)
	BuscarInventario(idInventorio string) (*domain.Inventory, error)
	ModificarStockMinimo(idInventorio string, stockMin int) error
	BorrarInventario(idInventorio string) error
}

// CatalogRepository es el Repository genérico de usuarios, proveedores, almacenes y transportes.
type CatalogRepository[T any] interface {
	Listar() ([]T, error)
	Guardar(entidad T) error
	Modificar(entidad T) error
	Borrar(id string) error
}

// InventarioTx agrupa las operaciones que deben ocurrir dentro de una misma transacción.
type InventarioTx interface {
	Sumar(idProducto, idAlmacen string, cantidad int) error
	// Restar descuenta solo si hay stock suficiente; si no, devuelve un conflicto.
	Restar(idProducto, idAlmacen string, cantidad int) error
	RegistrarMovimiento(movimiento domain.Movimiento) error
}

// EntregaTx agrupa las operaciones de entregas que deben confirmarse junto con el stock.
type EntregaTx interface {
	// CambiarEstadoEntrega actualiza solo si el estado almacenado sigue siendo "desde";
	// además bloquea la entrega hasta el final de la transacción.
	CambiarEstadoEntrega(idEntrega string, desde, hacia domain.EstadoEntrega) error
	// ProductosEntrega lee el almacén de origen y los productos dentro de la transacción.
	ProductosEntrega(idEntrega string) (idAlmacen string, detalles []domain.DetalleEntrega, err error)
	// SalidasEntrega devuelve las salidas que generó el despacho de la entrega.
	SalidasEntrega(idEntrega string) ([]domain.Movimiento, error)
}

// Transaccion es lo que la Unit of Work entrega al trabajo: inventario y entregas
// comparten la misma sql.Tx.
type Transaccion interface {
	InventarioTx
	EntregaTx
}

// UnitOfWork ejecuta el trabajo en una transacción: confirma si no hay error y revierte si lo hay.
type UnitOfWork interface {
	Ejecutar(trabajo func(tx Transaccion) error) error
}

type MovementRepository interface {
	ListarMovimientos(idProducto, idAlmacen string) ([]domain.Movimiento, error)
}

type DeliveryRepository interface {
	ListarEntregas() ([]domain.Entrega, error)
	BuscarEntrega(idEntrega string) (*domain.Entrega, error)
	GuardarEntrega(entrega domain.Entrega) error
	// ReemplazarDetalles cambia el almacén de origen (si no viene vacío) y los productos,
	// solo si la entrega sigue en uno de los estados indicados.
	ReemplazarDetalles(idEntrega, idAlmacen string, detalles []domain.DetalleEntrega, estados []domain.EstadoEntrega) error
	// CambiarEstado actualiza solo si el estado almacenado sigue siendo "desde".
	CambiarEstado(idEntrega string, desde, hacia domain.EstadoEntrega, idTransporte *string) error
}

// UsuarioRepository guarda las cuentas de acceso. Solo BuscarPorCorreo devuelve ClaveHash.
type UsuarioRepository interface {
	ListarUsuarios() ([]domain.Usuario, error)
	BuscarUsuario(idUsuario string) (*domain.Usuario, error)
	BuscarPorCorreo(correo string) (*domain.Usuario, error)
	GuardarUsuario(usuario domain.Usuario) error
	// ModificarUsuario cambia nombre, correo, rol y activo (no la contraseña).
	ModificarUsuario(usuario domain.Usuario) error
	CambiarClave(idUsuario, claveHash string) error
	BorrarUsuario(idUsuario string) error
	ContarAdministradoresActivos() (int, error)
	// HayAdministradorConClave indica si algún administrador activo puede iniciar sesión.
	HayAdministradorConClave() (bool, error)
}

// SesionRepository guarda las sesiones abiertas. idSesion es el hash del código de la cookie.
type SesionRepository interface {
	CrearSesion(idSesion, idUsuario string, creada, expira time.Time) error
	// UsuarioDeSesion devuelve el usuario si la sesión no venció y la cuenta está activa;
	// si no, un error NoAutorizado.
	UsuarioDeSesion(idSesion string, ahora time.Time) (*domain.Usuario, error)
	BorrarSesion(idSesion string) error
	BorrarSesionesDe(idUsuario string) error
	BorrarVencidas(ahora time.Time) error
}
