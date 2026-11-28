package core

import (
	"strings"
	"testing"
	"tienda-cocis-backend/internal/domain"

	"golang.org/x/crypto/bcrypt"
)

func activo(v bool) *bool { return &v }

func administrador(id string) domain.Usuario {
	return domain.Usuario{IdUsuario: id, Nombre: "Admin " + id, Correo: id + "@tiendacocis.pe", Rol: domain.RolAdministrador, Activo: true}
}

func entornoUsuarios(usuarios ...domain.Usuario) (*fakeUsuarios, *fakeSesiones, *ServicioUsuarios) {
	u := nuevoFakeUsuarios(usuarios...)
	s := nuevoFakeSesiones(u)
	return u, s, NuevoServicioUsuarios(u, s).(*ServicioUsuarios)
}

func TestCrearUsuario(t *testing.T) {
	repo, _, servicio := entornoUsuarios(administrador("usr-admin"))
	if tipo, _, _ := tipoDe(func() error {
		_, err := servicio.Crear(domain.SolicitudUsuario{Nombre: "Beto", Correo: "beto@x.pe", Rol: domain.RolRepartidor})
		return err
	}()); tipo != domain.ErrorValidacion {
		t.Error("crear sin contraseña deberia rechazarse")
	}
	creado, err := servicio.Crear(domain.SolicitudUsuario{Nombre: "Beto", Correo: " Beto@X.pe", Rol: domain.RolRepartidor, Clave: "clave-beto"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(creado.IdUsuario, "usr-") || !creado.Activo || creado.ClaveHash != "" || creado.Correo != "beto@x.pe" {
		t.Errorf("creado = %+v", creado)
	}
	guardado := repo.porId[creado.IdUsuario]
	if bcrypt.CompareHashAndPassword([]byte(guardado.ClaveHash), []byte("clave-beto")) != nil {
		t.Error("deberia guardarse el hash bcrypt de la clave")
	}
}

func TestUltimoAdministradorProtegido(t *testing.T) {
	repo, _, servicio := entornoUsuarios(administrador("usr-admin"), almacenero(t))
	admin := domain.SolicitudUsuario{Nombre: "Admin", Correo: "usr-admin@tiendacocis.pe", Rol: domain.RolAdministrador}

	quitarRol := admin
	quitarRol.Rol = domain.RolAlmacenero
	desactivar := admin
	desactivar.Activo = activo(false)

	intentos := map[string]func() error{
		"quitar rol": func() error { _, err := servicio.Actualizar("usr-ana", "usr-admin", quitarRol); return err },
		"desactivar": func() error { _, err := servicio.Actualizar("usr-ana", "usr-admin", desactivar); return err },
		"eliminar":   func() error { return servicio.Eliminar("usr-ana", "usr-admin") },
	}
	for nombre, intento := range intentos {
		if tipo, _, _ := tipoDe(intento()); tipo != domain.ErrorConflicto {
			t.Errorf("%s al ultimo administrador deberia ser conflicto", nombre)
		}
		if u, ok := repo.porId["usr-admin"]; !ok || u.Rol != domain.RolAdministrador || !u.Activo {
			t.Fatalf("%s: el administrador cambio: %+v", nombre, u)
		}
	}

	repo.porId["usr-admin2"] = administrador("usr-admin2")
	if _, err := servicio.Actualizar("usr-admin2", "usr-admin", quitarRol); err != nil {
		t.Errorf("con dos administradores deberia poder quitarse el rol a uno: %v", err)
	}
}

func TestAdministradorNoSeDesactivaASiMismo(t *testing.T) {
	_, _, servicio := entornoUsuarios(administrador("usr-admin"), administrador("usr-admin2"))
	s := domain.SolicitudUsuario{Nombre: "Admin", Correo: "usr-admin@tiendacocis.pe", Rol: domain.RolAdministrador, Activo: activo(false)}
	if _, err := servicio.Actualizar("usr-admin", "usr-admin", s); func() domain.TipoError { t, _, _ := tipoDe(err); return t }() != domain.ErrorConflicto {
		t.Errorf("un administrador no deberia desactivarse a si mismo: %v", err)
	}
}

func TestActualizarConservaClaveYActivo(t *testing.T) {
	ana := almacenero(t)
	repo, _, servicio := entornoUsuarios(administrador("usr-admin"), ana)
	editado, err := servicio.Actualizar("usr-admin", "usr-ana", domain.SolicitudUsuario{Nombre: "Ana P.", Correo: ana.Correo, Rol: domain.RolRepartidor, Clave: "ignorada1"})
	if err != nil {
		t.Fatal(err)
	}
	if !editado.Activo || editado.Rol != domain.RolRepartidor || repo.porId["usr-ana"].ClaveHash != ana.ClaveHash {
		t.Errorf("editado=%+v; la clave y el estado deberian conservarse", editado)
	}
}

func TestDesactivarYRestablecerBorranSesiones(t *testing.T) {
	_, sesiones, servicio := entornoUsuarios(administrador("usr-admin"), almacenero(t))
	if _, err := servicio.Actualizar("usr-admin", "usr-ana", domain.SolicitudUsuario{Nombre: "Ana", Correo: "ana@tiendacocis.pe", Activo: activo(false)}); err != nil {
		t.Fatal(err)
	}
	if err := servicio.RestablecerClave("usr-ana", "nueva-clave"); err != nil {
		t.Fatal(err)
	}
	if len(sesiones.borradasDe) != 2 || sesiones.borradasDe[0] != "usr-ana" || sesiones.borradasDe[1] != "usr-ana" {
		t.Errorf("BorrarSesionesDe = %v", sesiones.borradasDe)
	}
	if tipo, _, _ := tipoDe(servicio.RestablecerClave("usr-ana", "corta")); tipo != domain.ErrorValidacion {
		t.Error("restablecer con una clave corta deberia rechazarse")
	}
}
