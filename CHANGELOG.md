# Changelog

## 0.2.0 - 2026-12-22

### Añadido

- Historial de entregas de notificaciones con reintentos y pruebas por proveedor.
- Edición/borrado de funciones DSL, edición de usuarios y perfiles SNMP predeterminados.
- Plantillas RouterOS integradas, plantillas de título/cuerpo en canales y retención configurable de datos.
- OpenAPI completo, refresco en tiempo real de Devices/Outages/Panels y limpieza de archivos huérfanos.
- Workflow de CI con `go vet`, tests Go (incluida integración con PostgreSQL/Redis), lint, tests y build de frontend.
- Imágenes de compose fijadas por versión y runtime con `iproute2` verificado.

### Corregido

- Canales de notificación (nuevos tipos), Syslog/webhooks, Telegram, rotación de secretos de accesos y SNMPv3.
- Controles de acceso en endpoints y UI, rate-limit de login/herramientas, CORS por allowlist y ámbito de API keys.
- Poller/alertas: contexto de `NotifyAck`, dispositivos en varios mapas, correlación `Parents`, expresiones DSL, ACK masivo/expiración, traps y Syslog.
- Descubrimiento `/31` y `/32`, paridad del agente remoto y recuperación de jobs RouterOS huérfanos.
- Listados de incidencias/eventos/traps filtrados por permisos antes del límite, estado HTTP de Opsgenie/SMS, perfiles SNMP ausentes y redacción de secretos en canales.
- Validación de ciclos de mapas, permisos de sondas en detalle/métricas y métricas de enlaces restringidas por dispositivo.
- ICMP en el core no root: la imagen lanza el core con `setpriv` conservando `cap_net_raw` como capability ambiental, para que los pings funcionen como usuario `netmonitor`.
- Inspector de dispositivo: la sonda seleccionada se conserva entre refrescos en tiempo real; solo vuelve a Ping si la sonda elegida se elimina o deja de existir.
- Sondas y gráficos: CPU y temperatura grafican su valor real con unidad, los porcentajes se muestran sin decimales y el uptime se muestra formateado sin gráfico (migración 009).
- Sonda de CPU: corregido el OID a `hrProcessorLoad` (media de todos los núcleos), limpiadas las métricas históricas erróneas (migración 010); la lista de sondas muestra solo el estado y el último valor, dejando la configuración (intervalo, tiempo máximo, reintentos, criticidad) en el modal de edición.

### Mejorado

- Enlaces: dispositivo maestro limitado a los extremos y descripción/comentario de la interfaz SNMP.
- Web móvil: navegación deslizante, topbar compacta, controles táctiles y paneles adaptados.
- Textos libres del mapa con color de fondo, formato de texto y alineación.
- Gestión completa de sondas por dispositivo (añadir, editar y quitar) y eliminación de tipos de dispositivo built-in no usados.
- Iconos de dispositivo 3D con selector, vista previa en tiempo real y subida manual de SVG en el editor de tipos.
- Nuevos tipos predefinidos: AP Exterior, AP Interior, PTP y Máquina Virtual (VM).
- Enlaces a etiquetas de texto libre en el mapa, nuevo icono 3D de mapa/submapa y SNMP Walk completo sin OID.
- Subida manual de iconos SVG para tipos de dispositivo.
- Historial de avisos con paginación, tamaño de página configurable y filtros por canal, estado, evento, texto y fechas.
- Filtros de tabla en Dispositivos por tipo, etiqueta, monitorización y perfil SNMP.
- Perfil SNMP y credenciales genéricas (Winbox/Web/SSH) por tipo de dispositivo, con herencia automática y opción explícita de `Ninguno`.
- Popups NOC verdes para recuperaciones, tráfico de enlaces persistente y textos de sonda simplificados.
- Sonda Ping por defecto con timeout de 3000 ms (migración 013).
- Renovación visual global: barra lateral oscura tipo NOC, topbar con estado en directo, nueva jerarquía tipográfica, tarjetas, tablas y modales refinados, pantalla de acceso renovada e icono de aplicación (favicon).
- Mapa de red renovado: nodos con icono en bandeja y acento por tipo de dispositivo, enlaces con etiquetas por nivel de tráfico, zonas y textos pulidos, controles de zoom recolocados, cabecera con contadores y ajustes del mapa organizados por secciones.
- Menú e interfaz reorganizados: secciones Operación, Red y SNMP y Administración; Ajustes dividido en pantallas por dominio (Avisos, Inventario y Acceso y seguridad) con navegación lateral agrupada; el catálogo MIB pasa a la nueva página SNMP y MIBs junto con los perfiles SNMP y el refresco global.

### Limitaciones conocidas

- El receptor de traps SNMP acepta v1/v2c; los traps SNMPv3 aún no están soportados.
- Syslog se registra en el feed general de eventos, sin reglas ni notificaciones dedicadas.
- El seed de demostración usa direcciones de documentación (`192.0.2.0/24`); con `SEED_DEMO=false` no se crean mapas ni dispositivos de ejemplo.
