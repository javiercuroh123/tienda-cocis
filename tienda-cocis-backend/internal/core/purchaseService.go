package core

import (
	"strings"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"
)

// ServicioCompra gestiona el flujo Borrador -> Enviada -> Recibida (o Cancelada).
// Recibir registra una entrada por línea en el almacén de destino, en la misma
// Unit of Work que el cambio de estado: si algo falla, no cambia nada.
type ServicioCompra struct {
	repo ports.OrdenCompraRepository
	uow  ports.UnitOfWork
}

func NuevoServicioCompra(repo ports.OrdenCompraRepository, uow ports.UnitOfWork) ports.PurchaseService {
	return &ServicioCompra{repo: repo, uow: uow}
}

func (s *ServicioCompra) Listar() ([]domain.OrdenCompra, error) {
	ordenes, err := s.repo.ListarOrdenes()
	if err != nil {
		return nil, err
	}
	for i := range ordenes {
		ordenes[i].CalcularTotales()
	}
	return ordenes, nil
}

func (s *ServicioCompra) Obtener(id string) (*domain.OrdenCompra, error) {
	o, err := s.repo.BuscarOrden(id)
	if err != nil {
		return nil, err
	}
	o.CalcularTotales()
	return o, nil
}

func (s *ServicioCompra) Crear(o domain.OrdenCompra) (*domain.OrdenCompra, error) {
	if err := o.Normalizar(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(o.IdUsuario) == "" {
		return nil, domain.Invalido("indica quien crea la orden")
	}
	o.IdOrden = generarIdentificador("oc")
	o.Estado = domain.OrdenBorrador
	if err := s.repo.GuardarOrden(o); err != nil {
		return nil, err
	}
	return s.Obtener(o.IdOrden)
}

func (s *ServicioCompra) Actualizar(id string, o domain.OrdenCompra) (*domain.OrdenCompra, error) {
	if err := o.Normalizar(); err != nil {
		return nil, err
	}
	o.IdOrden = id
	if err := s.repo.ModificarBorrador(o); err != nil {
		return nil, err
	}
	return s.Obtener(id)
}

func (s *ServicioCompra) Eliminar(id string) error {
	return s.repo.BorrarBorrador(id)
}

func (s *ServicioCompra) CambiarEstado(id string, sol domain.SolicitudEstadoOrden) (*domain.OrdenCompra, error) {
	actual, err := s.repo.BuscarOrden(id)
	if err != nil {
		return nil, err
	}
	if err := domain.ValidarTransicionOrden(actual.Estado, sol.Estado); err != nil {
		return nil, err
	}
	if sol.Estado != domain.OrdenRecibida {
		if err := s.repo.CambiarEstadoOrden(id, actual.Estado, sol.Estado); err != nil {
			return nil, err
		}
		return s.Obtener(id)
	}

	idUsuario := strings.TrimSpace(sol.IdUsuario)
	if idUsuario == "" {
		return nil, domain.Invalido("indica el responsable de la recepcion")
	}
	err = s.uow.Ejecutar(func(tx ports.Transaccion) error {
		ahora := time.Now().UTC()
		// Primero el estado: bloquea la orden, así una segunda recepción simultánea falla.
		if err := tx.RecibirOrden(id, idUsuario, ahora); err != nil {
			return err
		}
		idAlmacen, detalles, err := tx.ProductosOrden(id)
		if err != nil {
			return err
		}
		for _, d := range detalles {
			// Entra exactamente lo pedido: la recepción no aplica la estrategia por volumen.
			if err := tx.Sumar(d.IdProducto, idAlmacen, d.Cantidad); err != nil {
				return err
			}
			if err := tx.RegistrarMovimiento(domain.Movimiento{
				IdMovimiento:  generarIdentificador("mov"),
				IdProducto:    d.IdProducto,
				IdAlmacen:     idAlmacen,
				IdUsuario:     idUsuario,
				Tipo:          "entrada",
				Cantidad:      d.Cantidad,
				FechaHora:     ahora,
				IdOrdenCompra: &id,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Obtener(id)
}
