package outbound

import (
	"database/sql"
	"errors"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"
)

// UnidadDeTrabajo implementa Unit of Work sobre sql.Tx usando el pool compartido.
type UnidadDeTrabajo struct {
	db *DatabaseConnection
}

func NuevaUnidadDeTrabajo(db *DatabaseConnection) ports.UnitOfWork {
	return &UnidadDeTrabajo{db: db}
}

func (u *UnidadDeTrabajo) Ejecutar(trabajo func(tx ports.Transaccion) error) error {
	tx, err := u.db.ObtenerConexion().Begin()
	if err != nil {
		return err
	}
	if err := trabajo(&inventarioTx{tx: tx}); err != nil {
		_ = tx.Rollback()
		return traducirError(err)
	}
	return traducirError(tx.Commit())
}

type inventarioTx struct {
	tx *sql.Tx
}

func (t *inventarioTx) Sumar(idProducto, idAlmacen string, cantidad int) error {
	_, err := t.tx.Exec(`
		INSERT INTO inventario ("idInventorio", "idProducto", "idAlmacen", "cantidad")
		VALUES ('inv-' || substr(md5(random()::text), 1, 8), $1, $2, $3)
		ON CONFLICT ("idProducto", "idAlmacen") DO UPDATE
		SET "cantidad" = inventario."cantidad" + EXCLUDED."cantidad",
		    "ultimaActualizacion" = CURRENT_TIMESTAMP`, idProducto, idAlmacen, cantidad)
	return err
}

// Restar usa una actualización condicionada: si dos solicitudes compiten, PostgreSQL
// bloquea la fila y vuelve a evaluar "cantidad >= $3", por lo que el saldo nunca queda negativo.
func (t *inventarioTx) Restar(idProducto, idAlmacen string, cantidad int) error {
	res, err := t.tx.Exec(`
		UPDATE inventario
		SET "cantidad" = "cantidad" - $3, "ultimaActualizacion" = CURRENT_TIMESTAMP
		WHERE "idProducto" = $1 AND "idAlmacen" = $2 AND "cantidad" >= $3`, idProducto, idAlmacen, cantidad)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Conflicto("stock insuficiente en el almacen de origen")
	}
	return nil
}

func (t *inventarioTx) RegistrarMovimiento(m domain.Movimiento) error {
	_, err := t.tx.Exec(`
		INSERT INTO movimientos ("idMovimiento", "idProducto", "idAlmacen", "idUsuario", "tipo", "cantidad", "fechaHora", "idTransferencia", "idEntrega", "idOrdenCompra")
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		m.IdMovimiento, m.IdProducto, m.IdAlmacen, m.IdUsuario, m.Tipo, m.Cantidad, m.FechaHora, m.IdTransferencia, m.IdEntrega, m.IdOrdenCompra)
	return err
}

// CambiarEstadoEntrega usa la misma condición que RepositorioEntrega.CambiarEstado; el UPDATE
// deja la fila bloqueada hasta el COMMIT, así ReemplazarDetalles (FOR UPDATE) espera.
func (t *inventarioTx) CambiarEstadoEntrega(idEntrega string, desde, hacia domain.EstadoEntrega) error {
	res, err := t.tx.Exec(`UPDATE entregas SET "estado" = $1 WHERE "idEntrega" = $2 AND "estado" = $3`, hacia, idEntrega, desde)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Conflicto("la entrega cambio de estado; vuelve a consultarla")
	}
	return nil
}

func (t *inventarioTx) ProductosEntrega(idEntrega string) (string, []domain.DetalleEntrega, error) {
	var idAlmacen string
	err := t.tx.QueryRow(`SELECT "idAlmacen" FROM entregas WHERE "idEntrega" = $1`, idEntrega).Scan(&idAlmacen)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, domain.NoEncontrado("entrega no encontrada")
	}
	if err != nil {
		return "", nil, err
	}
	filas, err := t.tx.Query(`
		SELECT d."idProducto", p."nombreProducto", d."cantidad", COALESCE(i."cantidad", 0)
		FROM detalle_entrega d
		INNER JOIN productos p ON p."idProducto" = d."idProducto"
		LEFT JOIN inventario i ON i."idProducto" = d."idProducto" AND i."idAlmacen" = $2
		WHERE d."idEntrega" = $1
		ORDER BY p."nombreProducto"`, idEntrega, idAlmacen)
	if err != nil {
		return "", nil, err
	}
	defer filas.Close()
	detalles := []domain.DetalleEntrega{}
	for filas.Next() {
		var d domain.DetalleEntrega
		if err := filas.Scan(&d.IdProducto, &d.NombreProducto, &d.Cantidad, &d.Disponible); err != nil {
			return "", nil, err
		}
		detalles = append(detalles, d)
	}
	return idAlmacen, detalles, filas.Err()
}

func (t *inventarioTx) SalidasEntrega(idEntrega string) ([]domain.Movimiento, error) {
	filas, err := t.tx.Query(`
		SELECT "idProducto", "idAlmacen", "cantidad"
		FROM movimientos
		WHERE "idEntrega" = $1 AND "tipo" = 'salida'
		ORDER BY "idMovimiento"`, idEntrega)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	salidas := []domain.Movimiento{}
	for filas.Next() {
		var m domain.Movimiento
		if err := filas.Scan(&m.IdProducto, &m.IdAlmacen, &m.Cantidad); err != nil {
			return nil, err
		}
		salidas = append(salidas, m)
	}
	return salidas, filas.Err()
}

// RecibirOrden usa un UPDATE condicionado: deja la orden bloqueada hasta el COMMIT, así
// una segunda recepción simultánea espera y luego no encuentra la orden en "enviada".
func (t *inventarioTx) RecibirOrden(idOrden, idUsuario string, ahora time.Time) error {
	res, err := t.tx.Exec(`
		UPDATE ordenes_compra SET "estado" = 'recibida', "fechaRecepcion" = $2, "idUsuarioRecepcion" = $3
		WHERE "idOrden" = $1 AND "estado" = 'enviada'`, idOrden, ahora, idUsuario)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Conflicto("la orden ya no esta enviada; vuelve a consultarla")
	}
	return nil
}

func (t *inventarioTx) ProductosOrden(idOrden string) (string, []domain.DetalleOrden, error) {
	var idAlmacen string
	err := t.tx.QueryRow(`SELECT "idAlmacen" FROM ordenes_compra WHERE "idOrden" = $1`, idOrden).Scan(&idAlmacen)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, domain.NoEncontrado("orden de compra no encontrada")
	}
	if err != nil {
		return "", nil, err
	}
	filas, err := t.tx.Query(`
		SELECT "idProducto", "cantidad", "precioCompra" FROM detalle_orden_compra
		WHERE "idOrden" = $1 ORDER BY "idProducto"`, idOrden)
	if err != nil {
		return "", nil, err
	}
	defer filas.Close()
	detalles := []domain.DetalleOrden{}
	for filas.Next() {
		var d domain.DetalleOrden
		if err := filas.Scan(&d.IdProducto, &d.Cantidad, &d.PrecioCompra); err != nil {
			return "", nil, err
		}
		detalles = append(detalles, d)
	}
	return idAlmacen, detalles, filas.Err()
}

type RepositorioMovimiento struct {
	db *DatabaseConnection
}

func NuevoRepositorioMovimiento(db *DatabaseConnection) ports.MovementRepository {
	return &RepositorioMovimiento{db: db}
}

func (r *RepositorioMovimiento) ListarMovimientos(idProducto, idAlmacen string) ([]domain.Movimiento, error) {
	filas, err := r.db.ObtenerConexion().Query(`
		SELECT m."idMovimiento", m."idProducto", p."nombreProducto", m."idAlmacen", a."nombre",
		       m."idUsuario", u."nombre", m."tipo", m."cantidad", m."fechaHora", m."idTransferencia", m."idEntrega",
		       m."idOrdenCompra", COALESCE(oc."numero", 0)
		FROM movimientos m
		INNER JOIN productos p ON p."idProducto" = m."idProducto"
		INNER JOIN almacenes a ON a."idAlmacen" = m."idAlmacen"
		INNER JOIN usuarios u ON u."idUsuario" = m."idUsuario"
		LEFT JOIN ordenes_compra oc ON oc."idOrden" = m."idOrdenCompra"
		WHERE ($1 = '' OR m."idProducto" = $1) AND ($2 = '' OR m."idAlmacen" = $2)
		ORDER BY m."fechaHora" DESC, m."tipo" DESC
		LIMIT 200`, idProducto, idAlmacen)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	movimientos := []domain.Movimiento{}
	for filas.Next() {
		var m domain.Movimiento
		if err := filas.Scan(&m.IdMovimiento, &m.IdProducto, &m.NombreProducto, &m.IdAlmacen, &m.NombreAlmacen,
			&m.IdUsuario, &m.NombreUsuario, &m.Tipo, &m.Cantidad, &m.FechaHora, &m.IdTransferencia, &m.IdEntrega,
			&m.IdOrdenCompra, &m.NumeroOrden); err != nil {
			return nil, err
		}
		movimientos = append(movimientos, m)
	}
	return movimientos, filas.Err()
}
