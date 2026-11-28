package core

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"tienda-cocis-backend/internal/domain"
)

func ordenEn(estado domain.EstadoOrden) *fakeRepoOrden {
	return &fakeRepoOrden{orden: domain.OrdenCompra{
		IdOrden: "oc-1", IdProveedor: "prov-1", IdAlmacen: "alm-1", Estado: estado,
		Detalles: []domain.DetalleOrden{{IdProducto: "p1", Cantidad: 4, PrecioCompra: 28}},
	}}
}

func esTipo(err error, tipo domain.TipoError) bool {
	var negocio *domain.ErrorNegocio
	return errors.As(err, &negocio) && negocio.Tipo == tipo
}

func TestRecibirSumaCadaLineaYVinculaLaOrden(t *testing.T) {
	repo := ordenEn(domain.OrdenEnviada)
	tx := &fakeTx{almacenOrden: "alm-1", detallesOrden: []domain.DetalleOrden{
		{IdProducto: "p1", Cantidad: 4}, {IdProducto: "p2", Cantidad: 25},
	}}
	s := NuevoServicioCompra(repo, &fakeUoW{tx: tx})

	if _, err := s.CambiarEstado("oc-1", domain.SolicitudEstadoOrden{Estado: domain.OrdenRecibida, IdUsuario: "usr-1"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"recibir", "sumar:alm-1", "mov:entrada", "sumar:alm-1", "mov:entrada"}
	if !reflect.DeepEqual(tx.llamadas, want) {
		t.Fatalf("llamadas = %v", tx.llamadas)
	}
	for _, m := range tx.movimientos {
		if m.IdOrdenCompra == nil || *m.IdOrdenCompra != "oc-1" || m.IdUsuario != "usr-1" || m.IdAlmacen != "alm-1" {
			t.Errorf("movimiento mal vinculado: %+v", m)
		}
	}
	// Sin bonificación por volumen: 25 unidades entran como 25.
	if tx.movimientos[0].Cantidad != 4 || tx.movimientos[1].Cantidad != 25 {
		t.Errorf("cantidades = %d, %d", tx.movimientos[0].Cantidad, tx.movimientos[1].Cantidad)
	}
	if len(repo.cambiosSinTx) != 0 {
		t.Error("recibir debe cambiar el estado dentro de la Unit of Work")
	}
}

func TestRecibirSinResponsableNoAbreTransaccion(t *testing.T) {
	uow := &fakeUoW{tx: &fakeTx{}}
	_, err := NuevoServicioCompra(ordenEn(domain.OrdenEnviada), uow).
		CambiarEstado("oc-1", domain.SolicitudEstadoOrden{Estado: domain.OrdenRecibida})
	if !esTipo(err, domain.ErrorValidacion) {
		t.Fatalf("esperaba error de validacion, obtuvo %v", err)
	}
	if uow.usada {
		t.Error("sin responsable no debe abrirse la transaccion")
	}
}

func TestRecibirConFalloDevuelveError(t *testing.T) {
	tx := &fakeTx{almacenOrden: "alm-1", falloSumar: true, detallesOrden: []domain.DetalleOrden{{IdProducto: "p1", Cantidad: 4}}}
	_, err := NuevoServicioCompra(ordenEn(domain.OrdenEnviada), &fakeUoW{tx: tx}).
		CambiarEstado("oc-1", domain.SolicitudEstadoOrden{Estado: domain.OrdenRecibida, IdUsuario: "usr-1"})
	if err == nil {
		t.Fatal("un fallo al sumar debe devolverse para que la Unit of Work revierta")
	}
	if len(tx.movimientos) != 0 {
		t.Errorf("no debe registrarse movimiento tras el fallo: %+v", tx.movimientos)
	}
}

func TestEnviarYCancelarNoTocanStock(t *testing.T) {
	repo := ordenEn(domain.OrdenBorrador)
	uow := &fakeUoW{tx: &fakeTx{}}
	s := NuevoServicioCompra(repo, uow)
	for _, estado := range []domain.EstadoOrden{domain.OrdenEnviada, domain.OrdenCancelada} {
		if _, err := s.CambiarEstado("oc-1", domain.SolicitudEstadoOrden{Estado: estado, IdUsuario: "usr-1"}); err != nil {
			t.Fatalf("%s: %v", estado, err)
		}
	}
	if uow.usada {
		t.Error("enviar y cancelar no deben abrir la Unit of Work")
	}
	if !reflect.DeepEqual(repo.cambiosSinTx, []string{"enviada", "cancelada"}) {
		t.Errorf("cambios = %v", repo.cambiosSinTx)
	}
}

func TestTransicionInvalidaEsConflicto(t *testing.T) {
	uow := &fakeUoW{tx: &fakeTx{}}
	_, err := NuevoServicioCompra(ordenEn(domain.OrdenBorrador), uow).
		CambiarEstado("oc-1", domain.SolicitudEstadoOrden{Estado: domain.OrdenRecibida, IdUsuario: "usr-1"})
	if !esTipo(err, domain.ErrorConflicto) {
		t.Fatalf("esperaba conflicto, obtuvo %v", err)
	}
	if uow.usada {
		t.Error("una transicion invalida no debe abrir la transaccion")
	}
}

func TestCrearPoneBorradorIdYCreador(t *testing.T) {
	repo := &fakeRepoOrden{}
	creada, err := NuevoServicioCompra(repo, &fakeUoW{tx: &fakeTx{}}).Crear(domain.OrdenCompra{
		IdProveedor: "prov-1", IdAlmacen: "alm-1", IdUsuario: "usr-1", Estado: domain.OrdenRecibida,
		Detalles: []domain.DetalleOrden{{IdProducto: "p1", Cantidad: 3, PrecioCompra: 4.5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g := repo.orden
	if g.Estado != domain.OrdenBorrador || !strings.HasPrefix(g.IdOrden, "oc-") || g.IdUsuario != "usr-1" {
		t.Errorf("guardada = %+v", g)
	}
	if creada.Total != 13.5 || len(creada.Siguientes) != 2 {
		t.Errorf("devuelta sin totales: total=%v siguientes=%v", creada.Total, creada.Siguientes)
	}
}

func TestCrearSinCreadorEsInvalido(t *testing.T) {
	_, err := NuevoServicioCompra(&fakeRepoOrden{}, &fakeUoW{tx: &fakeTx{}}).Crear(domain.OrdenCompra{
		IdProveedor: "prov-1", IdAlmacen: "alm-1",
		Detalles: []domain.DetalleOrden{{IdProducto: "p1", Cantidad: 1}},
	})
	if !esTipo(err, domain.ErrorValidacion) {
		t.Fatalf("esperaba error de validacion, obtuvo %v", err)
	}
}

func TestEditarOrdenEnviadaEsConflicto(t *testing.T) {
	_, err := NuevoServicioCompra(ordenEn(domain.OrdenEnviada), &fakeUoW{tx: &fakeTx{}}).Actualizar("oc-1", domain.OrdenCompra{
		IdProveedor: "prov-1", IdAlmacen: "alm-1",
		Detalles: []domain.DetalleOrden{{IdProducto: "p1", Cantidad: 9}},
	})
	if !esTipo(err, domain.ErrorConflicto) {
		t.Fatalf("esperaba conflicto, obtuvo %v", err)
	}
}
