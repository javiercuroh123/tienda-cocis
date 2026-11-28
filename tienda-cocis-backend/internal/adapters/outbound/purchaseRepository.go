package outbound

import (
	"database/sql"
	"errors"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
)

type RepositorioOrdenCompra struct {
	db *DatabaseConnection
}

func NuevoRepositorioOrdenCompra(db *DatabaseConnection) ports.OrdenCompraRepository {
	return &RepositorioOrdenCompra{db: db}
}

// fechaONulo guarda la fecha esperada vacía como NULL.
func fechaONulo(fecha string) any {
	if fecha == "" {
		return nil
	}
	return fecha
}

// consultar trae órdenes y sus líneas; idOrden vacío significa todas.
func (r *RepositorioOrdenCompra) consultar(idOrden string) ([]domain.OrdenCompra, error) {
	con := r.db.ObtenerConexion()
	filas, err := con.Query(`
		SELECT o."idOrden", o."numero", o."idProveedor", p."nombre", p."telefono", o."idAlmacen", a."nombre",
		       o."estado", o."fechaCreacion", COALESCE(to_char(o."fechaEsperada", 'YYYY-MM-DD'), ''), o."nota",
		       o."idUsuario", u."nombre", o."fechaRecepcion", COALESCE(ur."nombre", '')
		FROM ordenes_compra o
		INNER JOIN proveedores p ON p."idProveedor" = o."idProveedor"
		INNER JOIN almacenes a ON a."idAlmacen" = o."idAlmacen"
		INNER JOIN usuarios u ON u."idUsuario" = o."idUsuario"
		LEFT JOIN usuarios ur ON ur."idUsuario" = o."idUsuarioRecepcion"
		WHERE ($1 = '' OR o."idOrden" = $1)
		ORDER BY o."numero" DESC`, idOrden)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	ordenes := []domain.OrdenCompra{}
	indice := map[string]int{}
	for filas.Next() {
		var o domain.OrdenCompra
		if err := filas.Scan(&o.IdOrden, &o.Numero, &o.IdProveedor, &o.NombreProveedor, &o.TelefonoProveedor,
			&o.IdAlmacen, &o.NombreAlmacen, &o.Estado, &o.FechaCreacion, &o.FechaEsperada, &o.Nota,
			&o.IdUsuario, &o.NombreUsuario, &o.FechaRecepcion, &o.NombreUsuarioRecepcion); err != nil {
			return nil, err
		}
		o.Detalles = []domain.DetalleOrden{}
		indice[o.IdOrden] = len(ordenes)
		ordenes = append(ordenes, o)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}

	lineas, err := con.Query(`
		SELECT d."idOrden", d."idProducto", p."nombreProducto", d."cantidad", d."precioCompra"
		FROM detalle_orden_compra d
		INNER JOIN productos p ON p."idProducto" = d."idProducto"
		WHERE ($1 = '' OR d."idOrden" = $1)
		ORDER BY p."nombreProducto"`, idOrden)
	if err != nil {
		return nil, err
	}
	defer lineas.Close()
	for lineas.Next() {
		var id string
		var d domain.DetalleOrden
		if err := lineas.Scan(&id, &d.IdProducto, &d.NombreProducto, &d.Cantidad, &d.PrecioCompra); err != nil {
			return nil, err
		}
		if i, ok := indice[id]; ok {
			ordenes[i].Detalles = append(ordenes[i].Detalles, d)
		}
	}
	return ordenes, lineas.Err()
}

func (r *RepositorioOrdenCompra) ListarOrdenes() ([]domain.OrdenCompra, error) {
	return r.consultar("")
}

func (r *RepositorioOrdenCompra) BuscarOrden(idOrden string) (*domain.OrdenCompra, error) {
	if idOrden == "" {
		return nil, domain.NoEncontrado("orden de compra no encontrada")
	}
	ordenes, err := r.consultar(idOrden)
	if err != nil {
		return nil, err
	}
	if len(ordenes) == 0 {
		return nil, domain.NoEncontrado("orden de compra no encontrada")
	}
	return &ordenes[0], nil
}

func insertarLineas(tx *sql.Tx, idOrden string, detalles []domain.DetalleOrden) error {
	for _, d := range detalles {
		if _, err := tx.Exec(`
			INSERT INTO detalle_orden_compra ("idOrden", "idProducto", "cantidad", "precioCompra")
			VALUES ($1, $2, $3, $4)`, idOrden, d.IdProducto, d.Cantidad, d.PrecioCompra); err != nil {
			return err
		}
	}
	return nil
}

// enTransaccion ejecuta trabajo en una sql.Tx y traduce las violaciones de restricciones.
func (r *RepositorioOrdenCompra) enTransaccion(trabajo func(tx *sql.Tx) error) error {
	tx, err := r.db.ObtenerConexion().Begin()
	if err != nil {
		return err
	}
	if err := trabajo(tx); err != nil {
		_ = tx.Rollback()
		return traducirError(err)
	}
	return traducirError(tx.Commit())
}

func (r *RepositorioOrdenCompra) GuardarOrden(o domain.OrdenCompra) error {
	return r.enTransaccion(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`
			INSERT INTO ordenes_compra ("idOrden", "idProveedor", "idAlmacen", "estado", "fechaEsperada", "nota", "idUsuario")
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			o.IdOrden, o.IdProveedor, o.IdAlmacen, o.Estado, fechaONulo(o.FechaEsperada), o.Nota, o.IdUsuario); err != nil {
			return err
		}
		return insertarLineas(tx, o.IdOrden, o.Detalles)
	})
}

func (r *RepositorioOrdenCompra) ModificarBorrador(o domain.OrdenCompra) error {
	return r.enTransaccion(func(tx *sql.Tx) error {
		var estado domain.EstadoOrden
		err := tx.QueryRow(`SELECT "estado" FROM ordenes_compra WHERE "idOrden" = $1 FOR UPDATE`, o.IdOrden).Scan(&estado)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.NoEncontrado("orden de compra no encontrada")
		}
		if err != nil {
			return err
		}
		if estado != domain.OrdenBorrador {
			return domain.Conflicto("solo se puede editar una orden en borrador")
		}
		if _, err := tx.Exec(`
			UPDATE ordenes_compra SET "idProveedor" = $2, "idAlmacen" = $3, "fechaEsperada" = $4, "nota" = $5
			WHERE "idOrden" = $1`,
			o.IdOrden, o.IdProveedor, o.IdAlmacen, fechaONulo(o.FechaEsperada), o.Nota); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM detalle_orden_compra WHERE "idOrden" = $1`, o.IdOrden); err != nil {
			return err
		}
		return insertarLineas(tx, o.IdOrden, o.Detalles)
	})
}

func (r *RepositorioOrdenCompra) BorrarBorrador(idOrden string) error {
	res, err := r.db.ObtenerConexion().Exec(`DELETE FROM ordenes_compra WHERE "idOrden" = $1 AND "estado" = 'borrador'`, idOrden)
	if err != nil {
		return traducirError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := r.BuscarOrden(idOrden); err != nil {
			return err
		}
		return domain.Conflicto("solo se puede eliminar una orden en borrador")
	}
	return nil
}

func (r *RepositorioOrdenCompra) CambiarEstadoOrden(idOrden string, desde, hacia domain.EstadoOrden) error {
	if hacia == domain.OrdenRecibida {
		return domain.Invalido("la recepcion se registra con su Unit of Work")
	}
	res, err := r.db.ObtenerConexion().Exec(`UPDATE ordenes_compra SET "estado" = $1 WHERE "idOrden" = $2 AND "estado" = $3`,
		hacia, idOrden, desde)
	if err != nil {
		return traducirError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Conflicto("la orden cambio de estado; vuelve a consultarla")
	}
	return nil
}
