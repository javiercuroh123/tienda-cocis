package main

import (
	"log"
	"net/http"
	"os"
	"tienda-cocis-backend/internal/adapters/inbound"
	"tienda-cocis-backend/internal/adapters/outbound"
	"tienda-cocis-backend/internal/core"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"
)

func iniciarServidor() {
	// 1. Adaptador secundario: Instancia única de base de datos (Patrón Singleton)
	conexionDB := outbound.ObtenerInstancia()

	// 2. Adaptadores secundarios: Repositorios PostgreSQL
	repoProducto := outbound.NuevoRepositorioProducto(conexionDB)
	repoInventario := outbound.NuevoRepositorioInventario(conexionDB)

	// 3. Núcleo / Casos de uso (conectados mediante Puertos)
	servicioProducto := core.NuevoServicioProducto(repoProducto)
	servicioInventario := core.NuevoServicioInventario(repoInventario)
	unidadDeTrabajo := outbound.NuevaUnidadDeTrabajo(conexionDB)
	servicioMovimiento := core.NuevoServicioMovimiento(unidadDeTrabajo, outbound.NuevoRepositorioMovimiento(conexionDB))
	servicioEntrega := core.NuevoServicioEntrega(outbound.NuevoRepositorioEntrega(conexionDB), unidadDeTrabajo)

	// 4. Adaptadores primarios: Controladores HTTP
	controladorProducto := inbound.NuevoControladorProducto(servicioProducto)
	controladorInventario := inbound.NuevoControladorInventario(servicioInventario)

	enrutador := http.NewServeMux()
	enrutador.HandleFunc("/api/products", controladorProducto.ManejarProductos)
	enrutador.HandleFunc("/api/products/", controladorProducto.ManejarProductoPorId)
	enrutador.HandleFunc("/api/inventory", controladorInventario.ManejarInventario)
	enrutador.HandleFunc("/api/inventory/", controladorInventario.ManejarInventarioPorId)

	// Módulo logístico (rutas con método, Go 1.22+)
	inbound.RegistrarCatalogo(enrutador, "/api/suppliers",
		core.NuevoServicioCatalogo[domain.Proveedor](outbound.NuevoRepositorioProveedor(conexionDB), "prov"))
	inbound.RegistrarCatalogo(enrutador, "/api/warehouses",
		core.NuevoServicioCatalogo[domain.Almacen](outbound.NuevoRepositorioAlmacen(conexionDB), "alm"))
	inbound.RegistrarCatalogo(enrutador, "/api/transports",
		core.NuevoServicioCatalogo[domain.Transporte](outbound.NuevoRepositorioTransporte(conexionDB), "trp"))
	inbound.RegistrarMovimientos(enrutador, servicioMovimiento)
	inbound.RegistrarEntregas(enrutador, servicioEntrega)
	inbound.RegistrarCompras(enrutador, core.NuevoServicioCompra(outbound.NuevoRepositorioOrdenCompra(conexionDB), unidadDeTrabajo))

	// Acceso: sesiones guardadas en la base y cuentas con rol.
	repoUsuarios := outbound.NuevoRepositorioUsuarios(conexionDB)
	repoSesiones := outbound.NuevoRepositorioSesiones(conexionDB)
	servicioAuth := core.NuevoServicioAuth(repoUsuarios, repoSesiones, time.Now)
	inbound.RegistrarSalud(enrutador, conexionDB.ObtenerConexion().Ping)
	inbound.RegistrarAuth(enrutador, servicioAuth)
	inbound.RegistrarUsuarios(enrutador, core.NuevoServicioUsuarios(repoUsuarios, repoSesiones))
	asegurarAdministrador(servicioAuth, repoUsuarios)

	puerto := os.Getenv("PORT")
	if puerto == "" {
		puerto = "8080"
	}

	log.Printf("Servidor TiendaCocis ejecutandose en http://localhost:%s", puerto)
	if err := http.ListenAndServe(":"+puerto, inbound.ProtegerAPI(enrutador, servicioAuth)); err != nil {
		log.Fatalf("Error en el servidor: %v", err)
	}
}

// asegurarAdministrador pone la contraseña inicial del administrador (ADMIN_PASSWORD_INICIAL)
// si ninguno tiene una, y avisa si sigue sin haber forma de entrar.
func asegurarAdministrador(auth ports.AuthService, usuarios ports.UsuarioRepository) {
	if err := auth.AsegurarAdministrador(os.Getenv("ADMIN_PASSWORD_INICIAL")); err != nil {
		log.Printf("Aviso: no se pudo asignar la contraseña inicial del administrador: %v", err)
	}
	if hay, err := usuarios.HayAdministradorConClave(); err == nil && !hay {
		log.Printf("Aviso: ningún administrador tiene contraseña; define ADMIN_PASSWORD_INICIAL")
	}
}

func main() {
	iniciarServidor()
}
