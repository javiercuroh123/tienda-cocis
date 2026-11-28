package core

import (
	"errors"
	"strings"
	"testing"
	"tienda-cocis-backend/internal/domain"
)

func entregaEn(estado domain.EstadoEntrega) *fakeRepoEntrega {
	trp := "trp-1"
	return &fakeRepoEntrega{entrega: domain.Entrega{
		IdEntrega: "ent-1", IdAlmacen: "alm-1", Estado: estado, IdTransporte: &trp,
		Detalles: []domain.DetalleEntrega{{IdProducto: "p1", Cantidad: 2}},
	}}
}

func TestDespacharDescuentaCadaProductoYVinculaLaEntrega(t *testing.T) {
	repo := entregaEn(domain.Asignada)
	tx := &fakeTx{almacen: "alm-1", detalles: []domain.DetalleEntrega{
		{IdProducto: "p1", Cantidad: 2}, {IdProducto: "p2", Cantidad: 5},
	}}
	s := NuevoServicioEntrega(repo, &fakeUoW{tx: tx})

	if _, err := s.CambiarEstado("ent-1", domain.SolicitudEstado{Estado: domain.EnTransito, IdUsuario: "usr-1"}); err != nil {
		t.Fatal(err)
	}
	esperado := "estado:en_transito restar:alm-1 mov:salida restar:alm-1 mov:salida"
	if got := strings.Join(tx.llamadas, " "); got != esperado {
		t.Fatalf("llamadas = %q, esperado %q", got, esperado)
	}
	for _, m := range tx.movimientos {
		if m.IdEntrega == nil || *m.IdEntrega != "ent-1" || m.IdUsuario != "usr-1" || m.IdAlmacen != "alm-1" {
			t.Errorf("movimiento mal vinculado: %+v", m)
		}
	}
	if len(repo.cambiosSinTx) != 0 {
		t.Error("despachar debe cambiar el estado dentro de la Unit of Work, no fuera de ella")
	}
}

func TestDespacharSinResponsableNoAbreTransaccion(t *testing.T) {
	uow := &fakeUoW{tx: &fakeTx{}}
	_, err := NuevoServicioEntrega(entregaEn(domain.Asignada), uow).
		CambiarEstado("ent-1", domain.SolicitudEstado{Estado: domain.EnTransito})
	var negocio *domain.ErrorNegocio
	if !errors.As(err, &negocio) || negocio.Tipo != domain.ErrorValidacion {
		t.Fatalf("esperaba error de validacion, obtuvo %v", err)
	}
	if uow.usada {
		t.Error("sin responsable no debe abrirse la transaccion")
	}
}

func TestDespacharSinStockDevuelveConflictoConElProducto(t *testing.T) {
	tx := &fakeTx{almacen: "alm-1", sinStock: "p2", detalles: []domain.DetalleEntrega{
		{IdProducto: "p1", NombreProducto: "Caja", Cantidad: 2, Disponible: 9},
		{IdProducto: "p2", NombreProducto: "Cinta", Cantidad: 5, Disponible: 3},
	}}
	_, err := NuevoServicioEntrega(entregaEn(domain.Asignada), &fakeUoW{tx: tx}).
		CambiarEstado("ent-1", domain.SolicitudEstado{Estado: domain.EnTransito, IdUsuario: "usr-1"})
	var negocio *domain.ErrorNegocio
	if !errors.As(err, &negocio) || negocio.Tipo != domain.ErrorConflicto {
		t.Fatalf("esperaba conflicto, obtuvo %v", err)
	}
	if !strings.Contains(negocio.Mensaje, "Cinta") || !strings.Contains(negocio.Mensaje, "hay 3") {
		t.Errorf("el mensaje debe nombrar el producto y el disponible: %q", negocio.Mensaje)
	}
}

func TestCancelarEnRutaDevuelveLasSalidas(t *testing.T) {
	ent := "ent-1"
	tx := &fakeTx{salidas: []domain.Movimiento{
		{IdProducto: "p1", IdAlmacen: "alm-1", Cantidad: 2, IdEntrega: &ent},
	}}
	_, err := NuevoServicioEntrega(entregaEn(domain.EnTransito), &fakeUoW{tx: tx}).
		CambiarEstado("ent-1", domain.SolicitudEstado{Estado: domain.Cancelada, IdUsuario: "usr-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(tx.llamadas, " "); got != "estado:cancelada sumar:alm-1 mov:entrada" {
		t.Fatalf("llamadas = %q", got)
	}
	if m := tx.movimientos[0]; m.Cantidad != 2 || m.IdEntrega == nil || *m.IdEntrega != "ent-1" {
		t.Errorf("devolucion incorrecta: %+v", m)
	}
}

func TestCancelarAntesDeDespacharNoTocaStock(t *testing.T) {
	repo := entregaEn(domain.Asignada)
	uow := &fakeUoW{tx: &fakeTx{}}
	if _, err := NuevoServicioEntrega(repo, uow).CambiarEstado("ent-1", domain.SolicitudEstado{Estado: domain.Cancelada}); err != nil {
		t.Fatal(err)
	}
	if uow.usada || len(repo.cambiosSinTx) != 1 {
		t.Errorf("cancelar una entrega no despachada no debe mover stock (uow=%v, cambios=%v)", uow.usada, repo.cambiosSinTx)
	}
}

func TestCrearExigeAlmacen(t *testing.T) {
	_, err := NuevoServicioEntrega(&fakeRepoEntrega{}, &fakeUoW{tx: &fakeTx{}}).Crear(domain.Entrega{
		Destinatario: "Cliente", Direccion: "Av. Lima 1", Fecha: "2026-11-28",
		Detalles: []domain.DetalleEntrega{{IdProducto: "p1", Cantidad: 1}},
	})
	if err == nil {
		t.Error("una entrega sin almacen de origen deberia rechazarse")
	}
}
