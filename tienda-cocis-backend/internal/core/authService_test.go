package core

import (
	"errors"
	"testing"
	"tienda-cocis-backend/internal/domain"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func init() { costoBcrypt = bcrypt.MinCost }

var relojFijo = time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC)

func hashDe(t *testing.T, clave string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(clave), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(h)
}

func tipoDe(err error) (domain.TipoError, string, bool) {
	var negocio *domain.ErrorNegocio
	if errors.As(err, &negocio) {
		return negocio.Tipo, negocio.Mensaje, true
	}
	return 0, "", false
}

func entornoAuth(t *testing.T, usuarios ...domain.Usuario) (*fakeUsuarios, *fakeSesiones, *ServicioAuth) {
	t.Helper()
	u := nuevoFakeUsuarios(usuarios...)
	s := nuevoFakeSesiones(u)
	return u, s, NuevoServicioAuth(u, s, func() time.Time { return relojFijo }).(*ServicioAuth)
}

func almacenero(t *testing.T) domain.Usuario {
	return domain.Usuario{IdUsuario: "usr-ana", Nombre: "Ana", Correo: "ana@tiendacocis.pe",
		Rol: domain.RolAlmacenero, Activo: true, ClaveHash: hashDe(t, "clave123")}
}

func TestIniciarSesionCorrecta(t *testing.T) {
	_, sesiones, auth := entornoAuth(t, almacenero(t))
	token, usuario, err := auth.IniciarSesion("ana@tiendacocis.pe", "clave123")
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || usuario.IdUsuario != "usr-ana" || usuario.ClaveHash != "" {
		t.Fatalf("token=%q usuario=%+v", token, usuario)
	}
	if _, guardadoEnClaro := sesiones.porId[token]; guardadoEnClaro {
		t.Error("la sesion no debe guardarse con el token en claro")
	}
	s, ok := sesiones.porId[hashToken(token)]
	if !ok {
		t.Fatal("no se guardo la sesion con el hash del token")
	}
	if !s.expira.Equal(relojFijo.Add(12*time.Hour)) || !s.creada.Equal(relojFijo) {
		t.Errorf("creada=%v expira=%v", s.creada, s.expira)
	}
	if u, err := auth.UsuarioDeSesion(token); err != nil || u.IdUsuario != "usr-ana" {
		t.Errorf("UsuarioDeSesion = %+v, %v", u, err)
	}
}

func TestIniciarSesionNormalizaCorreo(t *testing.T) {
	_, _, auth := entornoAuth(t, almacenero(t))
	if _, _, err := auth.IniciarSesion("  ANA@TiendaCocis.pe ", "clave123"); err != nil {
		t.Fatalf("el correo con mayusculas y espacios deberia encontrar la cuenta: %v", err)
	}
}

func TestIniciarSesionErrorGenerico(t *testing.T) {
	inactivo := almacenero(t)
	inactivo.IdUsuario, inactivo.Correo, inactivo.Activo = "usr-in", "in@tiendacocis.pe", false
	sinClave := almacenero(t)
	sinClave.IdUsuario, sinClave.Correo, sinClave.ClaveHash = "usr-sc", "sc@tiendacocis.pe", ""
	_, _, auth := entornoAuth(t, almacenero(t), inactivo, sinClave)

	casos := map[string][2]string{
		"clave incorrecta":   {"ana@tiendacocis.pe", "otra-clave"},
		"correo inexistente": {"nadie@tiendacocis.pe", "clave123"},
		"usuario inactivo":   {"in@tiendacocis.pe", "clave123"},
		"sin contraseña":     {"sc@tiendacocis.pe", ""},
	}
	for nombre, c := range casos {
		_, _, err := auth.IniciarSesion(c[0], c[1])
		tipo, mensaje, ok := tipoDe(err)
		if !ok || tipo != domain.ErrorNoAutorizado || mensaje != "correo o contraseña incorrectos" {
			t.Errorf("%s: se obtuvo %v", nombre, err)
		}
	}
}

func TestIniciarSesionBorraVencidas(t *testing.T) {
	_, sesiones, auth := entornoAuth(t, almacenero(t))
	if _, _, err := auth.IniciarSesion("ana@tiendacocis.pe", "clave123"); err != nil {
		t.Fatal(err)
	}
	if len(sesiones.vencidasBorradas) != 1 || !sesiones.vencidasBorradas[0].Equal(relojFijo) {
		t.Errorf("BorrarVencidas = %v", sesiones.vencidasBorradas)
	}
}

func TestCerrarSesionBorraPorHash(t *testing.T) {
	_, sesiones, auth := entornoAuth(t, almacenero(t))
	token, _, _ := auth.IniciarSesion("ana@tiendacocis.pe", "clave123")
	if err := auth.CerrarSesion(token); err != nil {
		t.Fatal(err)
	}
	if len(sesiones.porId) != 0 {
		t.Error("la sesion deberia haberse borrado")
	}
	if _, err := auth.UsuarioDeSesion(token); err == nil {
		t.Error("el token cerrado no deberia servir")
	}
}

func TestCambiarClave(t *testing.T) {
	_, _, auth := entornoAuth(t, almacenero(t))
	if tipo, _, _ := tipoDe(auth.CambiarClave("usr-ana", "incorrecta", "nueva-clave")); tipo != domain.ErrorValidacion {
		t.Error("la clave actual incorrecta deberia rechazarse")
	}
	if tipo, _, _ := tipoDe(auth.CambiarClave("usr-ana", "clave123", "1234567")); tipo != domain.ErrorValidacion {
		t.Error("una clave nueva de 7 caracteres deberia rechazarse")
	}
	if err := auth.CambiarClave("usr-ana", "clave123", "nueva-clave"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.IniciarSesion("ana@tiendacocis.pe", "clave123"); err == nil {
		t.Error("la clave vieja ya no deberia servir")
	}
	if _, _, err := auth.IniciarSesion("ana@tiendacocis.pe", "nueva-clave"); err != nil {
		t.Errorf("la clave nueva deberia servir: %v", err)
	}
}

func TestAsegurarAdministrador(t *testing.T) {
	admin := domain.Usuario{IdUsuario: "usr-admin", Nombre: "Administrador", Correo: "admin@tiendacocis.local", Rol: domain.RolAdministrador}
	usuarios, _, auth := entornoAuth(t, admin)

	if err := auth.AsegurarAdministrador(""); err != nil || usuarios.porId["usr-admin"].ClaveHash != "" {
		t.Fatalf("sin clave inicial no deberia cambiar nada (err=%v)", err)
	}
	if err := auth.AsegurarAdministrador("inicial-123"); err != nil {
		t.Fatal(err)
	}
	guardado := usuarios.porId["usr-admin"]
	if !guardado.Activo || bcrypt.CompareHashAndPassword([]byte(guardado.ClaveHash), []byte("inicial-123")) != nil {
		t.Fatalf("usr-admin deberia quedar activo y con la clave inicial: %+v", guardado)
	}
	if err := auth.AsegurarAdministrador("otra-clave-1"); err != nil {
		t.Fatal(err)
	}
	if usuarios.porId["usr-admin"].ClaveHash != guardado.ClaveHash {
		t.Error("con un administrador con clave no deberia cambiar nada")
	}
}
