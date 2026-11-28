package outbound_test

// Pruebas de integración de órdenes de compra (misma base desechable que integration_test.go).

import (
	"errors"
	"sync"
	"testing"
	"tienda-cocis-backend/internal/domain"
)

// nuevaOrden crea un proveedor propio y una orden en borrador a nombre de usr-admin.
func (e *entorno) nuevaOrden(t *testing.T, producto, almacen string, cantidad int, precio float64) *domain.OrdenCompra {
	t.Helper()
	prov, err := e.proveedores.Crear(domain.Proveedor{Nombre: "Proveedor " + producto, Telefono: "999111222", Productos: []string{producto}})
	if err != nil {
		t.Fatal(err)
	}
	orden, err := e.compras.Crear(domain.OrdenCompra{IdProveedor: prov.IdProveedor, IdAlmacen: almacen, IdUsuario: "usr-admin",
		FechaEsperada: "2026-12-05", Nota: "Prueba",
		Detalles: []domain.DetalleOrden{{IdProducto: producto, Cantidad: cantidad, PrecioCompra: precio}}})
	if err != nil {
		t.Fatal(err)
	}
	return orden
}

func estadoOrden(estado domain.EstadoOrden) domain.SolicitudEstadoOrden {
	return domain.SolicitudEstadoOrden{Estado: estado, IdUsuario: "usr-admin"}
}

func (e *entorno) enviar(t *testing.T, idOrden string) {
	t.Helper()
	if _, err := e.compras.CambiarEstado(idOrden, estadoOrden(domain.OrdenEnviada)); err != nil {
		t.Fatal(err)
	}
}

func (e *entorno) movimientosDeOrden(t *testing.T, idOrden string) int {
	t.Helper()
	var n int
	if err := e.db.ObtenerConexion().QueryRow(`SELECT count(*) FROM movimientos WHERE "idOrdenCompra" = $1`, idOrden).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecibirOrdenSubeStockYVinculaEntradas(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	if _, err := e.movimientos.Registrar(entrada(producto, almacen, 5)); err != nil {
		t.Fatal(err)
	}
	orden := e.nuevaOrden(t, producto, almacen, 4, 28.5)
	if orden.Numero <= 0 || orden.Estado != domain.OrdenBorrador || orden.Total != 114 {
		t.Fatalf("orden creada = %+v", orden)
	}
	e.enviar(t, orden.IdOrden)

	recibida, err := e.compras.CambiarEstado(orden.IdOrden, estadoOrden(domain.OrdenRecibida))
	if err != nil {
		t.Fatal(err)
	}
	if c := e.cantidad(t, producto, almacen); c != 9 {
		t.Errorf("cantidad = %d, esperado 9", c)
	}
	if n := e.movimientosDeOrden(t, orden.IdOrden); n != 1 {
		t.Errorf("movimientos vinculados = %d, esperado 1", n)
	}
	if recibida.Estado != domain.OrdenRecibida || recibida.FechaRecepcion == nil || recibida.NombreUsuarioRecepcion == "" ||
		recibida.Total != 114 || recibida.NombreProveedor == "" || recibida.FechaEsperada != "2026-12-05" {
		t.Errorf("orden recibida = %+v", recibida)
	}
	lista, err := e.compras.Listar()
	if err != nil {
		t.Fatal(err)
	}
	encontrada := false
	for _, o := range lista {
		if o.IdOrden == orden.IdOrden {
			encontrada = o.Numero == orden.Numero && len(o.Detalles) == 1 && o.Detalles[0].PrecioCompra == 28.5
		}
	}
	if !encontrada {
		t.Error("la orden no aparece completa en el listado")
	}
	movs, err := e.movimientos.Listar(producto, "")
	if err != nil {
		t.Fatal(err)
	}
	if movs[0].IdOrdenCompra == nil || *movs[0].IdOrdenCompra != orden.IdOrden || movs[0].NumeroOrden != orden.Numero || movs[0].Cantidad != 4 {
		t.Errorf("ultimo movimiento = %+v", movs[0])
	}
}

func TestRecibirCreaFilaDeInventarioSiNoExiste(t *testing.T) {
	e := preparar(t)
	producto, _, destino := e.escenario(t)
	if c := e.cantidad(t, producto, destino); c != -1 {
		t.Fatalf("el destino no deberia tener fila, cantidad = %d", c)
	}
	orden := e.nuevaOrden(t, producto, destino, 7, 2)
	e.enviar(t, orden.IdOrden)
	if _, err := e.compras.CambiarEstado(orden.IdOrden, estadoOrden(domain.OrdenRecibida)); err != nil {
		t.Fatal(err)
	}
	if c := e.cantidad(t, producto, destino); c != 7 {
		t.Errorf("cantidad = %d, esperado 7", c)
	}
}

func TestRecibirDosVecesEsConflictoYNoDuplica(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	orden := e.nuevaOrden(t, producto, almacen, 3, 1)
	e.enviar(t, orden.IdOrden)
	if _, err := e.compras.CambiarEstado(orden.IdOrden, estadoOrden(domain.OrdenRecibida)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.compras.CambiarEstado(orden.IdOrden, estadoOrden(domain.OrdenRecibida)); !esConflicto(err) {
		t.Errorf("esperaba conflicto, obtuvo %v", err)
	}
	if c := e.cantidad(t, producto, almacen); c != 3 {
		t.Errorf("cantidad = %d, esperado 3", c)
	}
	if n := e.movimientosDeOrden(t, orden.IdOrden); n != 1 {
		t.Errorf("movimientos vinculados = %d, esperado 1", n)
	}
}

func TestRecibirConcurrenteSumaUnaSolaVez(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	orden := e.nuevaOrden(t, producto, almacen, 6, 1)
	e.enviar(t, orden.IdOrden)

	var wg sync.WaitGroup
	errores := make([]error, 5)
	for i := range errores {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errores[i] = e.compras.CambiarEstado(orden.IdOrden, estadoOrden(domain.OrdenRecibida))
		}(i)
	}
	wg.Wait()

	exitosas := 0
	for _, err := range errores {
		if err == nil {
			exitosas++
		} else if !esConflicto(err) {
			t.Errorf("error inesperado: %v", err)
		}
	}
	if exitosas != 1 || e.cantidad(t, producto, almacen) != 6 || e.movimientosDeOrden(t, orden.IdOrden) != 1 {
		t.Errorf("exitosas=%d cantidad=%d movimientos=%d, esperado 1, 6 y 1",
			exitosas, e.cantidad(t, producto, almacen), e.movimientosDeOrden(t, orden.IdOrden))
	}
}

func TestEditarOEliminarOrdenEnviadaEsConflicto(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	orden := e.nuevaOrden(t, producto, almacen, 3, 1)
	e.enviar(t, orden.IdOrden)

	cambio := *orden
	cambio.Detalles = []domain.DetalleOrden{{IdProducto: producto, Cantidad: 99, PrecioCompra: 1}}
	if _, err := e.compras.Actualizar(orden.IdOrden, cambio); !esConflicto(err) {
		t.Errorf("editar enviada: esperaba conflicto, obtuvo %v", err)
	}
	if err := e.compras.Eliminar(orden.IdOrden); !esConflicto(err) {
		t.Errorf("eliminar enviada: esperaba conflicto, obtuvo %v", err)
	}
	actual, err := e.compras.Obtener(orden.IdOrden)
	if err != nil {
		t.Fatal(err)
	}
	if len(actual.Detalles) != 1 || actual.Detalles[0].Cantidad != 3 {
		t.Errorf("las lineas cambiaron: %+v", actual.Detalles)
	}
}

func TestEditarBorradorReemplazaLineasYFechaVaciaEsNull(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	orden := e.nuevaOrden(t, producto, almacen, 3, 1)

	cambio := *orden
	cambio.FechaEsperada = ""
	cambio.Detalles = []domain.DetalleOrden{{IdProducto: producto, Cantidad: 8, PrecioCompra: 2.25}}
	editada, err := e.compras.Actualizar(orden.IdOrden, cambio)
	if err != nil {
		t.Fatal(err)
	}
	if editada.FechaEsperada != "" || len(editada.Detalles) != 1 || editada.Detalles[0].Cantidad != 8 || editada.Total != 18 {
		t.Errorf("editada = %+v", editada)
	}
	var esNula bool
	if err := e.db.ObtenerConexion().QueryRow(`SELECT "fechaEsperada" IS NULL FROM ordenes_compra WHERE "idOrden" = $1`, orden.IdOrden).Scan(&esNula); err != nil {
		t.Fatal(err)
	}
	if !esNula {
		t.Error("la fecha esperada vacia debe guardarse como NULL")
	}
}

func TestEliminarBorradorBorraLineas(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	orden := e.nuevaOrden(t, producto, almacen, 3, 1)
	if err := e.compras.Eliminar(orden.IdOrden); err != nil {
		t.Fatal(err)
	}
	var negocio *domain.ErrorNegocio
	if _, err := e.compras.Obtener(orden.IdOrden); !errors.As(err, &negocio) || negocio.Tipo != domain.ErrorNoEncontrado {
		t.Errorf("esperaba no encontrado, obtuvo %v", err)
	}
	var n int
	if err := e.db.ObtenerConexion().QueryRow(`SELECT count(*) FROM detalle_orden_compra WHERE "idOrden" = $1`, orden.IdOrden).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("quedaron %d lineas", n)
	}
}

func TestEliminarProveedorConOrdenEsConflicto(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	orden := e.nuevaOrden(t, producto, almacen, 3, 1)
	if err := e.proveedores.Eliminar(orden.IdProveedor); !esConflicto(err) {
		t.Errorf("eliminar proveedor: esperaba conflicto, obtuvo %v", err)
	}
	if err := e.almacenes.Eliminar(almacen); !esConflicto(err) {
		t.Errorf("eliminar almacen: esperaba conflicto, obtuvo %v", err)
	}
}

func TestCancelarOrdenEnviadaNoTocaStock(t *testing.T) {
	e := preparar(t)
	producto, almacen, _ := e.escenario(t)
	if _, err := e.movimientos.Registrar(entrada(producto, almacen, 2)); err != nil {
		t.Fatal(err)
	}
	orden := e.nuevaOrden(t, producto, almacen, 5, 1)
	e.enviar(t, orden.IdOrden)
	cancelada, err := e.compras.CambiarEstado(orden.IdOrden, estadoOrden(domain.OrdenCancelada))
	if err != nil {
		t.Fatal(err)
	}
	if cancelada.Estado != domain.OrdenCancelada || e.cantidad(t, producto, almacen) != 2 || e.movimientosDeOrden(t, orden.IdOrden) != 0 {
		t.Errorf("estado=%s cantidad=%d movimientos=%d", cancelada.Estado, e.cantidad(t, producto, almacen), e.movimientosDeOrden(t, orden.IdOrden))
	}
}
