package core

import (
	"errors"
	"fmt"
	"strings"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"
)

// ServicioEntrega gestiona el flujo Pendiente -> Asignada -> En tránsito -> Entregada.
// Despachar (pasar a En tránsito) descuenta los productos del almacén de la entrega y
// registra una salida por producto; cancelar una entrega en ruta devuelve esas salidas.
// El cambio de estado y el stock se confirman juntos en una Unit of Work.
type ServicioEntrega struct {
	repo ports.DeliveryRepository
	uow  ports.UnitOfWork
}

func NuevoServicioEntrega(repo ports.DeliveryRepository, uow ports.UnitOfWork) ports.DeliveryService {
	return &ServicioEntrega{repo: repo, uow: uow}
}

func completar(e *domain.Entrega) *domain.Entrega {
	e.Siguientes = e.Estado.Siguientes()
	if e.Detalles == nil {
		e.Detalles = []domain.DetalleEntrega{}
	}
	return e
}

func (s *ServicioEntrega) buscar(id string) (*domain.Entrega, error) {
	e, err := s.repo.BuscarEntrega(id)
	if err != nil {
		return nil, err
	}
	return completar(e), nil
}

func (s *ServicioEntrega) Listar() ([]domain.Entrega, error) {
	entregas, err := s.repo.ListarEntregas()
	if err != nil {
		return nil, err
	}
	for i := range entregas {
		completar(&entregas[i])
	}
	return entregas, nil
}

func (s *ServicioEntrega) Crear(e domain.Entrega) (*domain.Entrega, error) {
	if err := e.Normalizar(); err != nil {
		return nil, err
	}
	e.IdEntrega = generarIdentificador("ent")
	e.Estado = domain.Pendiente
	e.IdTransporte = nil
	if err := s.repo.GuardarEntrega(e); err != nil {
		return nil, err
	}
	return s.buscar(e.IdEntrega)
}

func (s *ServicioEntrega) ActualizarDetalles(id, idAlmacen string, detalles []domain.DetalleEntrega) (*domain.Entrega, error) {
	if err := domain.ValidarDetalles(detalles); err != nil {
		return nil, err
	}
	editables := []domain.EstadoEntrega{domain.Pendiente, domain.Asignada}
	if err := s.repo.ReemplazarDetalles(id, strings.TrimSpace(idAlmacen), detalles, editables); err != nil {
		return nil, err
	}
	return s.buscar(id)
}

func (s *ServicioEntrega) CambiarEstado(id string, sol domain.SolicitudEstado) (*domain.Entrega, error) {
	actual, err := s.buscar(id)
	if err != nil {
		return nil, err
	}
	nuevo := sol.Estado
	if err := domain.ValidarTransicion(actual.Estado, nuevo); err != nil {
		return nil, err
	}

	if domain.MueveStock(actual.Estado, nuevo) {
		idUsuario := strings.TrimSpace(sol.IdUsuario)
		if idUsuario == "" {
			return nil, domain.Invalido("indica el responsable de la salida o devolucion de stock")
		}
		err = s.uow.Ejecutar(func(tx ports.Transaccion) error {
			// Primero el estado: bloquea la entrega, así nadie cambia sus productos mientras se descuentan.
			if err := tx.CambiarEstadoEntrega(id, actual.Estado, nuevo); err != nil {
				return err
			}
			if nuevo == domain.EnTransito {
				return despachar(tx, id, idUsuario)
			}
			return devolver(tx, id, idUsuario)
		})
		if err != nil {
			return nil, err
		}
		return s.buscar(id)
	}

	var transporte *string
	if nuevo == domain.Asignada {
		idTransporte := strings.TrimSpace(sol.IdTransporte)
		if idTransporte == "" {
			return nil, domain.Invalido("asignar requiere un vehiculo")
		}
		transporte = &idTransporte
	}
	if err := s.repo.CambiarEstado(id, actual.Estado, nuevo, transporte); err != nil {
		return nil, err
	}
	return s.buscar(id)
}

func movimientoDeEntrega(idEntrega, idUsuario, tipo, idProducto, idAlmacen string, cantidad int, ahora time.Time) domain.Movimiento {
	return domain.Movimiento{
		IdMovimiento: generarIdentificador("mov"),
		IdProducto:   idProducto,
		IdAlmacen:    idAlmacen,
		IdUsuario:    idUsuario,
		Tipo:         tipo,
		Cantidad:     cantidad,
		FechaHora:    ahora,
		IdEntrega:    &idEntrega,
	}
}

// despachar descuenta cada producto del almacén de origen y registra su salida.
// Si falta stock de cualquiera, la Unit of Work revierte todo (también el estado).
func despachar(tx ports.Transaccion, idEntrega, idUsuario string) error {
	idAlmacen, detalles, err := tx.ProductosEntrega(idEntrega)
	if err != nil {
		return err
	}
	if len(detalles) == 0 {
		return domain.Invalido("despachar requiere al menos un producto")
	}
	ahora := time.Now().UTC()
	for _, d := range detalles {
		if err := tx.Restar(d.IdProducto, idAlmacen, d.Cantidad); err != nil {
			var negocio *domain.ErrorNegocio
			if errors.As(err, &negocio) && negocio.Tipo == domain.ErrorConflicto {
				return domain.Conflicto(fmt.Sprintf("stock insuficiente de %s: se piden %d y hay %d en el almacen de origen",
					d.NombreProducto, d.Cantidad, d.Disponible))
			}
			return err
		}
		if err := tx.RegistrarMovimiento(movimientoDeEntrega(idEntrega, idUsuario, "salida", d.IdProducto, idAlmacen, d.Cantidad, ahora)); err != nil {
			return err
		}
	}
	return nil
}

// devolver reingresa exactamente lo que salió con el despacho, al mismo almacén.
// Las entregas despachadas antes de la migración 002 no tienen salidas vinculadas.
func devolver(tx ports.Transaccion, idEntrega, idUsuario string) error {
	salidas, err := tx.SalidasEntrega(idEntrega)
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	for _, m := range salidas {
		if err := tx.Sumar(m.IdProducto, m.IdAlmacen, m.Cantidad); err != nil {
			return err
		}
		if err := tx.RegistrarMovimiento(movimientoDeEntrega(idEntrega, idUsuario, "entrada", m.IdProducto, m.IdAlmacen, m.Cantidad, ahora)); err != nil {
			return err
		}
	}
	return nil
}
