package core

import (
	"errors"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"
)

// fakeTx registra las llamadas en orden para verificar el trabajo enviado a la Unit of Work.
// Implementa ports.Transaccion (inventario y entregas).
type fakeTx struct {
	llamadas    []string
	movimientos []domain.Movimiento
	// Datos de la entrega que devuelven ProductosEntrega y SalidasEntrega.
	almacen  string
	detalles []domain.DetalleEntrega
	salidas  []domain.Movimiento
	// sinStock hace que Restar falle con conflicto para ese producto.
	sinStock string
	// Datos de la orden de compra que devuelve ProductosOrden.
	almacenOrden  string
	detallesOrden []domain.DetalleOrden
	// falloSumar hace que Sumar falle (simula un error de la base a mitad de la recepción).
	falloSumar bool
}

func (f *fakeTx) Sumar(p, a string, c int) error {
	f.llamadas = append(f.llamadas, "sumar:"+a)
	if f.falloSumar {
		return errors.New("fallo simulado")
	}
	return nil
}
func (f *fakeTx) Restar(p, a string, c int) error {
	f.llamadas = append(f.llamadas, "restar:"+a)
	if p == f.sinStock {
		return domain.Conflicto("stock insuficiente en el almacen de origen")
	}
	return nil
}
func (f *fakeTx) RegistrarMovimiento(m domain.Movimiento) error {
	f.llamadas = append(f.llamadas, "mov:"+m.Tipo)
	f.movimientos = append(f.movimientos, m)
	return nil
}
func (f *fakeTx) CambiarEstadoEntrega(id string, desde, hacia domain.EstadoEntrega) error {
	f.llamadas = append(f.llamadas, "estado:"+string(hacia))
	return nil
}
func (f *fakeTx) ProductosEntrega(id string) (string, []domain.DetalleEntrega, error) {
	return f.almacen, f.detalles, nil
}
func (f *fakeTx) SalidasEntrega(id string) ([]domain.Movimiento, error) {
	return f.salidas, nil
}
func (f *fakeTx) RecibirOrden(id, idUsuario string, ahora time.Time) error {
	f.llamadas = append(f.llamadas, "recibir")
	return nil
}
func (f *fakeTx) ProductosOrden(id string) (string, []domain.DetalleOrden, error) {
	return f.almacenOrden, f.detallesOrden, nil
}

// fakeUoW ejecuta el trabajo y, como la real, informa el error (la reversión la simula
// quien prueba: si hubo error, nada de lo registrado en fakeTx se habría confirmado).
type fakeUoW struct {
	tx    *fakeTx
	usada bool
}

func (u *fakeUoW) Ejecutar(trabajo func(ports.Transaccion) error) error {
	u.usada = true
	return trabajo(u.tx)
}

// fakeRepoEntrega guarda una sola entrega en memoria.
type fakeRepoEntrega struct {
	entrega        domain.Entrega
	cambiosSinTx   []string
	almacenEditado string
}

func (r *fakeRepoEntrega) ListarEntregas() ([]domain.Entrega, error) {
	return []domain.Entrega{r.entrega}, nil
}
func (r *fakeRepoEntrega) BuscarEntrega(id string) (*domain.Entrega, error) {
	e := r.entrega
	return &e, nil
}
func (r *fakeRepoEntrega) GuardarEntrega(e domain.Entrega) error {
	r.entrega = e
	return nil
}
func (r *fakeRepoEntrega) ReemplazarDetalles(id, idAlmacen string, d []domain.DetalleEntrega, estados []domain.EstadoEntrega) error {
	r.almacenEditado = idAlmacen
	r.entrega.Detalles = d
	return nil
}
func (r *fakeRepoEntrega) CambiarEstado(id string, desde, hacia domain.EstadoEntrega, idTransporte *string) error {
	r.cambiosSinTx = append(r.cambiosSinTx, string(hacia))
	r.entrega.Estado = hacia
	return nil
}

// fakeRepoOrden guarda una sola orden de compra en memoria.
type fakeRepoOrden struct {
	orden        domain.OrdenCompra
	cambiosSinTx []string
}

func (r *fakeRepoOrden) ListarOrdenes() ([]domain.OrdenCompra, error) {
	return []domain.OrdenCompra{r.orden}, nil
}
func (r *fakeRepoOrden) BuscarOrden(id string) (*domain.OrdenCompra, error) {
	o := r.orden
	return &o, nil
}
func (r *fakeRepoOrden) GuardarOrden(o domain.OrdenCompra) error {
	r.orden = o
	return nil
}
func (r *fakeRepoOrden) ModificarBorrador(o domain.OrdenCompra) error {
	if r.orden.Estado != domain.OrdenBorrador {
		return domain.Conflicto("solo se puede editar una orden en borrador")
	}
	r.orden.Detalles = o.Detalles
	return nil
}
func (r *fakeRepoOrden) BorrarBorrador(id string) error {
	if r.orden.Estado != domain.OrdenBorrador {
		return domain.Conflicto("solo se puede eliminar una orden en borrador")
	}
	return nil
}
func (r *fakeRepoOrden) CambiarEstadoOrden(id string, desde, hacia domain.EstadoOrden) error {
	r.cambiosSinTx = append(r.cambiosSinTx, string(hacia))
	r.orden.Estado = hacia
	return nil
}

// fakeUsuarios es un UsuarioRepository en memoria.
type fakeUsuarios struct {
	porId map[string]domain.Usuario
}

func nuevoFakeUsuarios(usuarios ...domain.Usuario) *fakeUsuarios {
	f := &fakeUsuarios{porId: map[string]domain.Usuario{}}
	for _, u := range usuarios {
		f.porId[u.IdUsuario] = u
	}
	return f
}

func sinClave(u domain.Usuario) domain.Usuario { u.ClaveHash = ""; return u }

func (f *fakeUsuarios) ListarUsuarios() ([]domain.Usuario, error) {
	lista := []domain.Usuario{}
	for _, u := range f.porId {
		lista = append(lista, sinClave(u))
	}
	return lista, nil
}
func (f *fakeUsuarios) BuscarUsuario(id string) (*domain.Usuario, error) {
	u, ok := f.porId[id]
	if !ok {
		return nil, domain.NoEncontrado("usuario no encontrado")
	}
	u = sinClave(u)
	return &u, nil
}
func (f *fakeUsuarios) BuscarPorCorreo(correo string) (*domain.Usuario, error) {
	for _, u := range f.porId {
		if u.Correo == correo {
			return &u, nil
		}
	}
	return nil, domain.NoEncontrado("usuario no encontrado")
}
func (f *fakeUsuarios) GuardarUsuario(u domain.Usuario) error {
	for _, otro := range f.porId {
		if otro.Correo == u.Correo {
			return domain.Conflicto("ya existe un registro con correo = " + u.Correo)
		}
	}
	f.porId[u.IdUsuario] = u
	return nil
}
func (f *fakeUsuarios) ModificarUsuario(u domain.Usuario) error {
	actual, ok := f.porId[u.IdUsuario]
	if !ok {
		return domain.NoEncontrado("usuario no encontrado")
	}
	u.ClaveHash = actual.ClaveHash
	f.porId[u.IdUsuario] = u
	return nil
}
func (f *fakeUsuarios) CambiarClave(id, hash string) error {
	u, ok := f.porId[id]
	if !ok {
		return domain.NoEncontrado("usuario no encontrado")
	}
	u.ClaveHash = hash
	f.porId[id] = u
	return nil
}
func (f *fakeUsuarios) BorrarUsuario(id string) error {
	if _, ok := f.porId[id]; !ok {
		return domain.NoEncontrado("usuario no encontrado")
	}
	delete(f.porId, id)
	return nil
}
func (f *fakeUsuarios) ContarAdministradoresActivos() (int, error) {
	n := 0
	for _, u := range f.porId {
		if u.Rol == domain.RolAdministrador && u.Activo {
			n++
		}
	}
	return n, nil
}
func (f *fakeUsuarios) HayAdministradorConClave() (bool, error) {
	for _, u := range f.porId {
		if u.Rol == domain.RolAdministrador && u.Activo && u.ClaveHash != "" {
			return true, nil
		}
	}
	return false, nil
}

type fakeSesion struct {
	idUsuario      string
	creada, expira time.Time
}

// fakeSesiones es un SesionRepository en memoria que consulta fakeUsuarios.
type fakeSesiones struct {
	usuarios         *fakeUsuarios
	porId            map[string]fakeSesion
	borradasDe       []string
	vencidasBorradas []time.Time
}

func nuevoFakeSesiones(u *fakeUsuarios) *fakeSesiones {
	return &fakeSesiones{usuarios: u, porId: map[string]fakeSesion{}}
}

func (f *fakeSesiones) CrearSesion(id, idUsuario string, creada, expira time.Time) error {
	f.porId[id] = fakeSesion{idUsuario, creada, expira}
	return nil
}
func (f *fakeSesiones) UsuarioDeSesion(id string, ahora time.Time) (*domain.Usuario, error) {
	s, ok := f.porId[id]
	if !ok || !s.expira.After(ahora) {
		return nil, domain.NoAutorizado("inicia sesión para continuar")
	}
	u, ok := f.usuarios.porId[s.idUsuario]
	if !ok || !u.Activo {
		return nil, domain.NoAutorizado("inicia sesión para continuar")
	}
	u = sinClave(u)
	return &u, nil
}
func (f *fakeSesiones) BorrarSesion(id string) error { delete(f.porId, id); return nil }
func (f *fakeSesiones) BorrarSesionesDe(idUsuario string) error {
	f.borradasDe = append(f.borradasDe, idUsuario)
	for id, s := range f.porId {
		if s.idUsuario == idUsuario {
			delete(f.porId, id)
		}
	}
	return nil
}
func (f *fakeSesiones) BorrarVencidas(ahora time.Time) error {
	f.vencidasBorradas = append(f.vencidasBorradas, ahora)
	return nil
}

var _ ports.UsuarioRepository = (*fakeUsuarios)(nil)
var _ ports.SesionRepository = (*fakeSesiones)(nil)
