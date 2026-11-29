# Inicio personalizado por rol — diseño corto

Fecha: 2026-11-28 · Estado: aprobado

**Intención.** Hoy el administrador y el almacenero ven el mismo Inicio. Para el seminario, el jurado debe notar los roles de un vistazo: el administrador ve al equipo, el almacenero ve su turno. El repartidor no cambia (no tiene Inicio; entra a Entregas).

**Objetivos.**
- Ambos: saludo con el primer nombre («Buenas tardes, Delcy»). Se mantienen las cuatro tarjetas de indicadores, «Reponer pronto», «Entregas por estado» y el gráfico de 7 días.
- Administrador: subtítulo «Vista general · fecha»; botones «Gestionar usuarios» y «Nuevo producto»; tarjeta **Equipo** (cuentas por rol, cuántas activas, enlace a Usuarios, y actividad por usuario en los últimos 7 días: movimientos y unidades); «Actividad reciente» muestra también el responsable.
- Almacenero: subtítulo «Tu turno · fecha»; botones «Registrar movimiento» y «Nueva orden»; tarjeta **Pendientes de hoy** (productos por reponer → /inventory?filtro=bajo, órdenes enviadas por recibir → /purchases, entregas asignadas por despachar → /deliveries?estado=asignada) y **Tus movimientos de hoy** (solo los suyos, hoy en hora local) en lugar de «Actividad reciente».

**No objetivos.** Cambios de backend o de permisos; Inicio para el repartidor; métricas más allá de los últimos 200 movimientos.

**Enfoques.**
- **Solo frontend (elegido):** los datos ya llegan (movimientos con `idUsuario`/`nombreUsuario`, `userService.listar()` para el administrador, `obtenerOrdenes()`, entregas). Sin backend, sin migración, sin despliegue de API.
- Ruta de resumen en el servidor: contaría todo el historial, pero agrega backend, pruebas y despliegue; innecesario con el volumen de un seminario.

**Restricciones.** Sin dependencias nuevas; componentes de `components/ui` y estilos existentes; textos en español con el tono actual. La lista de usuarios solo se pide si el rol puede verla (`puede(rol, "usuarios", false)`), para no provocar un 403. La actividad por usuario se calcula sobre los últimos 200 movimientos, igual que el gráfico.

**A criterio de quien implemente.** Organización en componentes (`components/inicio/…`), orden exacto de las filas y textos de los estados vacíos.
