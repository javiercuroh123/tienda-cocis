package inbound

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"tienda-cocis-backend/internal/domain"
)

// fakeAuth acepta tres tokens fijos, uno por rol.
type fakeAuth struct{}

var usuariosPorToken = map[string]domain.Usuario{
	"t-admin": {IdUsuario: "usr-admin", Nombre: "Admin", Rol: domain.RolAdministrador, Activo: true},
	"t-alm":   {IdUsuario: "usr-alm", Nombre: "Alma", Rol: domain.RolAlmacenero, Activo: true},
	"t-rep":   {IdUsuario: "usr-rep", Nombre: "Rene", Rol: domain.RolRepartidor, Activo: true},
}

func (fakeAuth) IniciarSesion(correo, clave string) (string, *domain.Usuario, error) {
	if clave != "clave-ok" {
		return "", nil, domain.NoAutorizado("correo o contraseña incorrectos")
	}
	u := usuariosPorToken["t-alm"]
	return "t-alm", &u, nil
}
func (fakeAuth) CerrarSesion(string) error { return nil }
func (fakeAuth) UsuarioDeSesion(token string) (*domain.Usuario, error) {
	u, ok := usuariosPorToken[token]
	if !ok {
		return nil, domain.NoAutorizado("inicia sesión para continuar")
	}
	return &u, nil
}
func (fakeAuth) CambiarClave(string, string, string) error { return nil }
func (fakeAuth) AsegurarAdministrador(string) error        { return nil }

type fakeMovimientos struct{ recibidas []domain.SolicitudMovimiento }

func (f *fakeMovimientos) Registrar(s domain.SolicitudMovimiento) ([]domain.Movimiento, error) {
	f.recibidas = append(f.recibidas, s)
	return []domain.Movimiento{}, nil
}
func (f *fakeMovimientos) Listar(string, string) ([]domain.Movimiento, error) {
	return []domain.Movimiento{}, nil
}

type fakeEntregas struct{ estados []domain.SolicitudEstado }

func (f *fakeEntregas) Listar() ([]domain.Entrega, error)               { return []domain.Entrega{}, nil }
func (f *fakeEntregas) Crear(e domain.Entrega) (*domain.Entrega, error) { return &e, nil }
func (f *fakeEntregas) ActualizarDetalles(string, string, []domain.DetalleEntrega) (*domain.Entrega, error) {
	return &domain.Entrega{}, nil
}
func (f *fakeEntregas) CambiarEstado(id string, s domain.SolicitudEstado) (*domain.Entrega, error) {
	f.estados = append(f.estados, s)
	return &domain.Entrega{IdEntrega: id, Estado: s.Estado}, nil
}

type fakeCompras struct {
	creada    domain.OrdenCompra
	solicitud domain.SolicitudEstadoOrden
}

func (f *fakeCompras) Listar() ([]domain.OrdenCompra, error) { return []domain.OrdenCompra{}, nil }
func (f *fakeCompras) Obtener(id string) (*domain.OrdenCompra, error) {
	return &domain.OrdenCompra{IdOrden: id}, nil
}
func (f *fakeCompras) Eliminar(string) error { return nil }
func (f *fakeCompras) Crear(o domain.OrdenCompra) (*domain.OrdenCompra, error) {
	f.creada = o
	return &o, nil
}
func (f *fakeCompras) Actualizar(id string, o domain.OrdenCompra) (*domain.OrdenCompra, error) {
	return &o, nil
}
func (f *fakeCompras) CambiarEstado(id string, s domain.SolicitudEstadoOrden) (*domain.OrdenCompra, error) {
	f.solicitud = s
	return &domain.OrdenCompra{IdOrden: id, Estado: s.Estado}, nil
}

type fakeUsuariosHTTP struct{}

func (fakeUsuariosHTTP) Listar() ([]domain.Usuario, error) { return []domain.Usuario{}, nil }
func (fakeUsuariosHTTP) Crear(s domain.SolicitudUsuario) (*domain.Usuario, error) {
	return &domain.Usuario{}, nil
}
func (fakeUsuariosHTTP) Actualizar(string, string, domain.SolicitudUsuario) (*domain.Usuario, error) {
	return &domain.Usuario{}, nil
}
func (fakeUsuariosHTTP) RestablecerClave(string, string) error { return nil }
func (fakeUsuariosHTTP) Eliminar(string, string) error         { return nil }

type servidorPrueba struct {
	http.Handler
	movimientos *fakeMovimientos
	entregas    *fakeEntregas
	compras     *fakeCompras
}

func nuevoServidorPrueba() *servidorPrueba {
	mux := http.NewServeMux()
	movs, ents := &fakeMovimientos{}, &fakeEntregas{}
	RegistrarSalud(mux, func() error { return nil })
	RegistrarAuth(mux, fakeAuth{})
	RegistrarUsuarios(mux, fakeUsuariosHTTP{})
	RegistrarMovimientos(mux, movs)
	RegistrarEntregas(mux, ents)
	compras := &fakeCompras{}
	RegistrarCompras(mux, compras)
	mux.HandleFunc("/api/products", func(w http.ResponseWriter, r *http.Request) { responderJSON(w, http.StatusOK, []string{}) })
	return &servidorPrueba{Handler: ProtegerAPI(mux, fakeAuth{}), movimientos: movs, entregas: ents, compras: compras}
}

func (s *servidorPrueba) pedir(metodo, ruta, token, cuerpo string, cabeceras ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	if cuerpo != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(cabeceras); i += 2 {
		r.Header.Set(cabeceras[i], cabeceras[i+1])
	}
	if token != "" {
		r.AddCookie(&http.Cookie{Name: NombreCookieSesion, Value: token})
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestSinCookieDa401(t *testing.T) {
	if w := nuevoServidorPrueba().pedir("GET", "/api/products", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("codigo = %d, se esperaba 401", w.Code)
	}
}

func TestHealthYLoginSonPublicos(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("GET", "/api/health", "", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"estado":"ok"`) {
		t.Errorf("health: %d %s", w.Code, w.Body)
	}
	if w := s.pedir("POST", "/api/auth/login", "", `{"correo":"a@x.pe","clave":"clave-ok"}`); w.Code != http.StatusOK {
		t.Errorf("login sin cookie: %d %s", w.Code, w.Body)
	}
	if w := s.pedir("POST", "/api/auth/login", "", `{"correo":"a@x.pe","clave":"mala"}`); w.Code != http.StatusUnauthorized {
		t.Errorf("login con clave mala: %d", w.Code)
	}
}

func TestPostSinJSONDa415(t *testing.T) {
	s := nuevoServidorPrueba()
	w := s.pedir("POST", "/api/movements", "t-admin", "", "Content-Type", "application/x-www-form-urlencoded")
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("codigo = %d, se esperaba 415", w.Code)
	}
	if len(s.movimientos.recibidas) != 0 {
		t.Error("el servicio no deberia haber recibido nada")
	}
}

func TestRepartidorNoRegistraMovimientos(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("POST", "/api/movements", "t-rep", `{"tipo":"entrada"}`); w.Code != http.StatusForbidden {
		t.Fatalf("codigo = %d, se esperaba 403", w.Code)
	}
	if w := s.pedir("GET", "/api/movements", "t-rep", ""); w.Code != http.StatusForbidden {
		t.Errorf("leer movimientos como repartidor: %d, se esperaba 403", w.Code)
	}
}

func TestRepartidorSoloMarcaEntregada(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("POST", "/api/deliveries/e1/estado", "t-rep", `{"estado":"entregada"}`); w.Code != http.StatusOK {
		t.Errorf("marcar entregada: %d %s", w.Code, w.Body)
	}
	if w := s.pedir("POST", "/api/deliveries/e1/estado", "t-rep", `{"estado":"en_transito"}`); w.Code != http.StatusForbidden {
		t.Errorf("despachar como repartidor: %d, se esperaba 403", w.Code)
	}
	if w := s.pedir("GET", "/api/deliveries", "t-rep", ""); w.Code != http.StatusOK {
		t.Errorf("listar entregas como repartidor: %d", w.Code)
	}
	if w := s.pedir("POST", "/api/deliveries", "t-rep", `{}`); w.Code != http.StatusForbidden {
		t.Errorf("crear entrega como repartidor: %d, se esperaba 403", w.Code)
	}
}

func TestAlmaceneroNoVeUsuarios(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("GET", "/api/users", "t-alm", ""); w.Code != http.StatusForbidden {
		t.Errorf("almacenero: %d, se esperaba 403", w.Code)
	}
	if w := s.pedir("GET", "/api/users", "t-admin", ""); w.Code != http.StatusOK {
		t.Errorf("administrador: %d", w.Code)
	}
}

func TestResponsableSaleDeLaSesion(t *testing.T) {
	s := nuevoServidorPrueba()
	s.pedir("POST", "/api/movements", "t-alm", `{"tipo":"entrada","idUsuario":"usr-otro"}`)
	if len(s.movimientos.recibidas) != 1 || s.movimientos.recibidas[0].IdUsuario != "usr-alm" {
		t.Errorf("movimiento recibido = %+v", s.movimientos.recibidas)
	}
	s.pedir("POST", "/api/deliveries/e1/estado", "t-alm", `{"estado":"en_transito","idUsuario":"usr-otro"}`)
	if len(s.entregas.estados) != 1 || s.entregas.estados[0].IdUsuario != "usr-alm" {
		t.Errorf("estado recibido = %+v", s.entregas.estados)
	}
}

func TestLoginPoneCookie(t *testing.T) {
	s := nuevoServidorPrueba()
	w := s.pedir("POST", "/api/auth/login", "", `{"correo":"a@x.pe","clave":"clave-ok"}`)
	cookie := w.Header().Get("Set-Cookie")
	for _, parte := range []string{NombreCookieSesion + "=t-alm", "HttpOnly", "SameSite=Lax", "Path=/", "Max-Age=43200"} {
		if !strings.Contains(cookie, parte) {
			t.Errorf("la cookie %q no contiene %q", cookie, parte)
		}
	}
	if strings.Contains(cookie, "Secure") {
		t.Error("sin HTTPS la cookie no deberia ser Secure")
	}
	w = s.pedir("POST", "/api/auth/login", "", `{"correo":"a@x.pe","clave":"clave-ok"}`, "X-Forwarded-Proto", "https")
	if !strings.Contains(w.Header().Get("Set-Cookie"), "Secure") {
		t.Error("detras de HTTPS la cookie deberia ser Secure")
	}
}

func TestMeDevuelveUsuarioDeLaSesion(t *testing.T) {
	w := nuevoServidorPrueba().pedir("GET", "/api/auth/me", "t-rep", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"rol":"repartidor"`) {
		t.Errorf("me: %d %s", w.Code, w.Body)
	}
}

func TestRepartidorNoVeCompras(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("GET", "/api/purchase-orders", "t-rep", ""); w.Code != http.StatusForbidden {
		t.Fatalf("codigo = %d, se esperaba 403", w.Code)
	}
	if w := s.pedir("GET", "/api/purchase-orders", "t-alm", ""); w.Code != http.StatusOK {
		t.Errorf("almacenero: codigo = %d, se esperaba 200", w.Code)
	}
}

func TestCompraSinJSONDa415(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("POST", "/api/purchase-orders/oc-1/estado", "t-alm", "x", "Content-Type", "text/plain"); w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("codigo = %d, se esperaba 415", w.Code)
	}
}

func TestCreadorYResponsableDeCompraSalenDeLaSesion(t *testing.T) {
	s := nuevoServidorPrueba()
	if w := s.pedir("POST", "/api/purchase-orders", "t-alm", `{"idUsuario":"otro","idProveedor":"p","idAlmacen":"a","detalles":[]}`); w.Code != http.StatusCreated {
		t.Fatalf("crear: codigo = %d", w.Code)
	}
	s.pedir("POST", "/api/purchase-orders/oc-1/estado", "t-alm", `{"estado":"recibida","idUsuario":"otro"}`)
	if s.compras.creada.IdUsuario != "usr-alm" || s.compras.solicitud.IdUsuario != "usr-alm" {
		t.Errorf("creada=%q solicitud=%q, se esperaba usr-alm", s.compras.creada.IdUsuario, s.compras.solicitud.IdUsuario)
	}
}
