# NetMonitor · Trabajo pendiente

Documento de seguimiento de mejoras, correcciones y funcionalidades pendientes.
Leyenda: `[ ]` pendiente · `[x]` hecho.

Última revisión: 2026-12-22

---

## 1. Bugs funcionales importantes (P0)

- [x] **1.1 Canales de notificación bloqueados por la base de datos**
  - Ampliar el `CHECK` de `notification_channels.channel_type` para permitir `pagerduty`, `opsgenie`, `sms`, `agent_action` (y `runbook` si se mantiene en backend).
  - Validar el tipo en la API para devolver 400 en lugar de un error SQL 500.
  - Archivos: `backend/internal/db/migrations/001_init.sql`, `backend/internal/api/handlers_meta.go`, `backend/internal/api/handlers_channels.go`.

- [x] **1.2 Syslog nunca envía alertas y formatos de webhook incorrectos**
  - Añadir el caso `syslog` en `sendChannels` (`backend/internal/poller/notify.go`).
  - Corregir payloads por proveedor: Slack, Discord (`content`), Teams (MessageCard), ntfy (texto plano), webhook genérico.
  - Comprobar códigos HTTP de respuesta y registrar errores de entrega.
  - Aplicar los mismos formatos en el test de canales (`handlers_channels.go`).
  - Añadir tests unitarios de los formatos con `httptest`.

- [x] **1.3 Los comandos de Telegram `/status` y `/ack` no funcionan**
  - Incluir `"message"` junto a `"callback_query"` en `allowed_updates` al registrar el webhook (`backend/internal/api/telegram.go`).

- [x] **1.4 La rotación de clave no re-cifra `device_credentials`**
  - Incluir `device_credentials.password` en `EncryptExistingSecrets`, `ValidateSecrets` y `RotateSecrets` (`backend/internal/db/secrets.go`, `backend/internal/db/keyrotate.go`).
  - Actualizar documentación de rotación.

- [x] **1.5 SNMPv3: nivel de seguridad ignorado y edición de perfil incompleta**
  - Respetar `v3_security_level` en descubrimiento, SNMP Walk, inventario SNMP, interfaces, enlaces, descubrimiento L2 y descubrimiento vía agente.
  - Soportar `v3_context_name` de extremo a extremo (BD → API → poller/agente/clientes SNMP).
  - Devolver `v3_auth_protocol`, `v3_priv_protocol`, `v3_security_level` y flags `has_auth_pass`/`has_priv_pass` en `GET /snmp-profiles`.
  - Preservar protocolos y nivel de seguridad al editar un perfil en la UI; exponer selector de nivel de seguridad y contexto.

- [x] **1.6 Reglas de alerta: filtros y transiciones incompletos**
  - Exponer en API `filter_device_ids`, `filter_tags` y `filter_map_ids` en listar/crear/actualizar.
  - No borrar filtros cuando se omiten en un `PUT` (semántica de preservación) y corregir `toggleRule` en la UI.
  - Añadir filtros de dispositivo/mapa/etiqueta y transiciones `acknowledged` y `snmp_trap` en el formulario de reglas.
  - Conservar `priority` al editar una regla.

- [x] **1.7 Editar un cliente SLA borra sus `device_ids`**
  - Incluir `device_ids` en el formulario y payload de clientes SLA (`frontend/src/pages/ReportsPage.tsx`).
  - Añadir selector de dispositivos incluidos en el modal.
  - Evitar que un `PUT` que omita `device_ids` los borre (backend).

- [x] **1.8 Permisos de tipos de sonda en UI desactualizados**
  - Añadir `udp`, `ssh`, `smtp` y `ftp` al modal de permisos de tipos de sonda (`frontend/src/pages/SettingsPage.tsx`).

---

## 2. Seguridad y control de acceso (P1)

- [x] **2.1 Endpoints sin comprobación de permisos restringidos**
  - `POST /mibs/label`: validar `canAccessMap`/`canAccessDevice`.
  - `POST /discovery/links`: validar `canAccessMap` sobre `map_id`.
  - `POST /maps/import`: validar mapa padre, dispositivos y submapas referenciados; no saltarse `accessGuard` sin comprobar.
  - Revisar recursos derivados (paneles compartidos, informes, listas, herramientas).

- [x] **2.2 UI muestra acciones que el backend rechaza**
  - Ocultar o deshabilitar botones de escritura para `viewer` y acciones `adminOnly` para no administradores en `SettingsPage`, `ProbesPage`, `DevicesPage`, etc.

- [x] **2.3 Validación silenciosa de contraseñas**
  - `updateUser` debe rechazar con 400 contraseñas de menos de 8 caracteres en lugar de ignorarlas.

- [x] **2.4 Endurecimiento adicional**
  - Rate-limit/bloqueo por intentos fallidos de login a nivel de aplicación.
  - Revisar SSRF de herramientas (`/tools/http`, etc.), bloqueo de metadata cloud y rate-limit por rol.
  - Revisar CORS abierto (`*`) y API keys sin ámbito de permisos.
  - Contenedor como usuario no root; CSP/HSTS en nginx; revisar cabeceras de seguridad.

---

## 3. Poller, alertas y fiabilidad (P1)

- [x] **3.1 `NotifyAck` usa el contexto de la petición HTTP**
  - Las reglas con retardo/repeticiones se cancelan al terminar la respuesta; usar contexto del poller o `context.Background()` con timeout.

- [x] **3.2 Dispositivos en varios mapas**
  - `alertTarget`/`notifyExternal` eligen un mapa arbitrario con `LIMIT 1`; revisar filtros por mapa, agrupación y enlace “Abrir mapa”.

- [x] **3.3 Semántica de correlación `Parents`**
  - La UI dice “si todos los padres caen”, pero el código marca inalcanzable si cualquier ancestro está `down`. Decidir y alinear código/texto.

- [x] **3.4 Descubrimiento manual no soporta `/31` ni `/32`**
  - `enumerateIPv4` en `api/discovery.go` genera 0 direcciones para esos prefijos; alinear con el descubrimiento programado.

- [x] **3.5 Paridad del agente remoto**
  - `probeTCP` del agente: soportar `send` y `expect_regex`.
  - `probeSNMP` del agente: devolver `Columns` de los walks.
  - Descubrimiento vía agente: fallback TCP/SNMP para hosts que bloquean ICMP y respetar `name_preference`.

- [x] **3.6 Expresiones DSL en sondas no SNMP**
  - `warning_expression`, `error_expression` y `value_expression` se ignoran en ICMP/TCP/HTTP/UDP/SSH/etc.; implementarlas o documentar que solo aplican a SNMP/Function.

- [x] **3.7 Jobs RouterOS huérfanos**
  - Recuperar/marcar como fallidos los trabajos en `running` tras un reinicio del core.

- [x] **3.8 Ack masivo y expiración de ACK**
  - `bulkDevices` acknowledge/unacknowledge no llama a `NotifyAck`, no recalcula resúmenes de mapa ni emite WebSocket; `ackExpiryLoop` tampoco actualiza resúmenes/WS.

- [x] **3.9 Receiver de traps**
  - Recargar la comunidad de traps sin reiniciar el core.
  - Valorar soporte SNMPv3 en traps.

- [x] **3.10 Syslog**
  - Asociar también por IPs secundarias.
  - Valorar feed propio, reglas y notificaciones para Syslog.

---

## 4. Funcionalidades incompletas o pendientes de producto (P2)

- [x] **4.1 Funciones DSL**: endpoints y UI para editar y eliminar funciones.
- [x] **4.2 Perfiles SNMP**: marcar/desmarcar `is_default` desde API/UI.
- [x] **4.3 Plantillas RouterOS integradas**: seedear catálogo inicial (`is_builtin` nunca es true actualmente).
- [x] **4.4 Usuarios**: UI para editar nombre visible, rol, contraseña y restricciones.
- [x] **4.5 Canales**: editar `title_template`/`body_template`; usar `defaultChannelConfig` al abrir el modal.
- [x] **4.6 Notificaciones**: historial/estado de entregas, reintentos y pruebas por proveedor.
- [x] **4.7 Informes**: alinear el hint de ruta local con la restricción real de `REPORT_DIR`; revisar endpoint legacy `/reports/sla`.
- [x] **4.8 OpenAPI**: documentar todos los endpoints y esquemas de request/response.
- [x] **4.9 Tiempo real**: refrescar Devices/Outages/Panels ante `DEVICE_STATE_PATCH`, `MAP_SUMMARY_PATCH`, `LINK_METRICS_PATCH`, etc.
- [x] **4.10 Restos de desarrollo en UI**: eliminar etiquetas “Fase 3 · …” en títulos de página.
- [x] **4.11 Retención de datos**: limpieza/retención para `events`, `snmp_traps` y `audit_logs`; índice por `device_id` en `service_metrics`.
- [x] **4.12 Limpieza de archivos**: borrar fondos de mapa/sonidos huérfanos al eliminar o reemplazar.
- [x] **4.13 `filter_probe_ids`**: existe en `alert_rules` pero no se usa; decidir si se implementa en el filtrado de alertas o se elimina del esquema.

---

## 5. Infraestructura, configuración y CI (P1/P2)

- [x] **5.1 Variables de `.env.example` que no llegan al contenedor**
  - Pasar en compose: `ADMIN_USERNAME`, `ENCRYPTION_KEY_FILE`, `VAULT_ADDR`, `VAULT_TOKEN`, `VAULT_SECRET_PATH`, `ENCRYPTION_KEY_CMD`, `ENCRYPTION_KEY_ROTATION_DAYS`, `ALLOW_INSECURE_DEFAULTS`, `REPORT_DIR`, `ENABLE_TRAP_RECEIVER`, `ENABLE_SYSLOG_RECEIVER`, `TRAP_ADDR`, `SYSLOG_ADDR`.
  - Revisar exigencia de `${ENCRYPTION_KEY:?}` cuando se usa Vault/fichero.
  - Pasar `TZ` y `PUBLIC_URL` también en compose básico o documentar claramente.
  - `CUSTOM_ICONS_PATH` no lo lee el código (el compose monta `./custom-icons` fijo); alinear.

- [x] **5.2 Seed de demo y arranque limpio**
  - Cambiar IPs públicas del seed por rangos de documentación (`192.0.2.0/24`) o dejar `SEED_DEMO=false` por defecto.
  - Con `SEED_DEMO=false` no se crean funciones integradas ni canal/regla de alerta por defecto; decidir si deben ir en migración base.

- [x] **5.3 Docker / CI / tests**
  - Workflow de CI con `go vet`, `go test`, `npm run build` (y lint frontend si se añade).
  - Tests de handlers HTTP con PostgreSQL/Redis, poller, receivers, ws, agents, correlation, migraciones y secretos.
  - Tests de frontend y script de lint.
  - Verificar que la imagen runtime tenga `ip` (busybox/iproute2) para `PRIVATE_ROUTE_*`.
  - Fijar tags de imágenes (`timescale/timescaledb:latest-pg16`, `redis:7-alpine`, `caddy:2.8-alpine`).

- [x] **5.4 Documentación**
  - Actualizar fecha/versión en README y documentar limitaciones conocidas (issues/CHANGELOG).

## 6. Revisión adicional de bugs (2026-12-22)

- [x] **6.1 Permisos en incidencias, eventos y traps**: filtrar en SQL antes del `LIMIT`, usar cualquier mapa permitido del dispositivo y no mostrar mapas no autorizados; el detalle de trap muestra el mismo mapa permitido.
- [x] **6.2 Opsgenie y SMS**: comprobar respuestas HTTP no 2xx al crear/cerrar alertas y al enviar SMS; configurar SMS incompleto se registra como entrega omitida sin reintentos; reutilizar los helpers en la prueba de canales.
- [x] **6.3 Perfiles SNMP ausentes**: `loadSNMPProfile` y `profileByID` ya no caen a `public` si el dispositivo no tiene perfil y fallan si un secreto no se puede descifrar.
- [x] **6.4 Permisos de sondas y enlaces**: `GET /devices/{id}` y el catálogo/comparativa de métricas respetan `allowed_probe_types`; las métricas de enlaces validan mapa y dispositivos; `createDevice` no crea sondas no permitidas.
- [x] **6.5 Fugas y validaciones**: redactar URLs de canales para no administradores; limpiar `channel_ids` en reglas de resumen/traps al borrar un canal; validar mapa padre y evitar ciclos de mapas; usar `UNION` en CTEs de árbol; corregir dimensiones por defecto de elementos `network`; no desactivar Ping si falla la sonda de reemplazo.
- [x] **6.6 Tests**: tests unitarios de estado HTTP de proveedores y redacción de configuración; test de integración (con `TEST_DATABASE_URL`/`TEST_REDIS_URL`) para listados restringidos, detalle de trap y SNMP sin perfil.

## 7. Mejoras solicitadas (2026-12-22)

- [x] **7.1 Enlaces: maestro limitado a los extremos**: el selector de dispositivo maestro solo muestra los dispositivos conectados por el enlace; backend valida que el maestro sea uno de los dos extremos y exige maestro en enlaces SNMP (API/UI).
- [x] **7.2 Web móvil**: navegación lateral convertida en menú deslizante con botón hamburguesa y fondo, topbar compacta, lienzo táctil con handles ampliados, controles más grandes, inspector a pantalla completa, modales y tablas adaptadas.
- [x] **7.3 Textos libres del mapa**: color de texto y fondo (o transparente), tamaño, alineación, negrita, cursiva y subrayado; se pueden configurar al crear y al editar, con vista previa.
- [x] **7.4 Interfaz SNMP en enlaces**: `GET /devices/{id}/interfaces` devuelve `alias`/`descr` (`ifAlias`/`ifDescr`), el selector y el detalle del enlace muestran comentario y descripción de la interfaz.
- [x] **7.5 Tipos de dispositivo por defecto eliminables**: se eliminó la restricción `is_builtin` en backend y el botón de borrado se muestra también para tipos built-in (sigue bloqueado si el tipo está en uso).
- [x] **7.6 Gestión de sondas en dispositivos existentes**: nuevo endpoint `PATCH /devices/{id}/services/{serviceID}`, panel reutilizable para añadir/editar/quitar sondas desde el detalle del dispositivo y desde el inspector del mapa (intervalo, timeout, reintentos, criticidad, impacto y estado).
- [x] **7.7 Tests y verificación**: test unitario de validación de dispositivo maestro en enlaces; `go vet`, `go test`, lint, Vitest y build de frontend.

---

## 8. Revisión de sondas y gráficos (2026-12-23)

- [x] **8.1 Gráficos de sondas**: el inspector grafica la serie `value` (no `rtt_ms`) con formato según la unidad; CPU y temperatura vuelven a mostrar gráfico y los enlaces mantienen su tráfico RX/TX.
- [x] **8.2 Porcentajes sin decimales**: los valores con unidad `%` se muestran sin decimales en servicios, mensajes del poller/agente, gráficos, histórico y paneles; las sondas y funciones integradas de CPU redondean a entero.
- [x] **8.3 Uptime legible sin gráfico**: las expresiones de valor textual (`uptime_format`) se guardan en `last_value_text` (`009_probe_charts_format.sql`), no generan métricas numéricas ni gráfico y se muestran como texto legible; las series de texto se excluyen del catálogo histórico.
- [x] **8.4 Revisión de sondas y funciones integradas**: verificadas Ping, HTTP, TCP, UDP, SSH, SMTP, FTP, SNMP CPU/Temperatura/Uptime y las funciones `cpu_usage`, `board_temp`, `sys_uptime` y `poe_power`; paridad del agente remoto para valores textuales y porcentajes.
- [x] **8.5 Tests y verificación**: tests unitarios de formato DSL y frontend; `go vet`, `go test`, lint, Vitest y build de frontend.

---

## 9. Corrección CPU y textos de sonda (2026-12-24)

- [x] **9.1 OID de CPU incorrecto**: la sonda y función `cpu_usage` usaban `1.3.6.1.4.1.14988.1.1.3.3.0` (`mtxrHlFiveVoltage`, voltaje de 5 V). Ahora usan `HOST-RESOURCES-MIB::hrProcessorLoad` (`1.3.6.1.2.1.25.3.3.1.2`) mediante walk y promedian todos los núcleos (`avg(oid_column(...))`). El poller y el agente permiten sondas SNMP basadas solo en `walks`.
- [x] **9.2 Limpieza de métricas erróneas de CPU**: migración `010_fix_cpu_probe.sql` elimina las series antiguas de CPU (ticks de uptime/voltaje) que dejaban valores enormes en el gráfico y limpia el último valor hasta el siguiente sondeo.
- [x] **9.3 Texto de configuración**: la lista de sondas muestra únicamente su estado (`Operativo`, `Advertencia`, `Caído`, `Pausada`…) y el último valor, sin `timeout`, reintentos ni criticidad para no confundir configuración con estado. Toda la configuración sigue en el modal de edición.
- [x] **9.4 Tests**: test unitario de la expresión de CPU con media de columnas; verificación completa de backend y frontend.

---

## 10. Mejoras de UI, iconos, avisos y herencia por tipo (2026-12-24)

- [x] **10.1 Popups NOC por severidad**: las alertas críticas mantienen icono rojo, las advertencias ámbar y las recuperaciones/estados correctos muestran borde e icono verdes (`CheckCircle2`); los avisos informativos usan azul.
- [x] **10.2 Tráfico de enlaces persistente**: el botón de mostrar tráfico SNMP del mapa guarda su estado en `localStorage`, por lo que se mantiene al recargar o volver a entrar.
- [x] **10.3 Iconos 3D y visor de tipos**: nuevos iconos vectoriales 3D para router, switch, servidor, firewall, punto de acceso, CPE/radio, impresora, SAI/UPS, cámara y genérico; el editor de tipos muestra vista previa en tiempo real y selector de iconos.
- [x] **10.4 Historial de avisos paginado**: `GET /notification-deliveries` soporta `page`, `page_size`/`limit`, filtros por canal, estado, evento, texto y rango de fechas; la UI de Canales añade paginación, tamaño de página configurable y filtros.
- [x] **10.5 Filtros en Dispositivos**: la tabla añade filtros por tipo, etiqueta, monitorización activa/pausada y presencia de perfil SNMP efectivo, además de búsqueda y estado.
- [x] **10.6 Herencia SNMP y credenciales por tipo**: los tipos de dispositivo tienen perfil SNMP genérico y credenciales genéricas Winbox/Web/SSH (`device_type_credentials`, cifradas y rotables). Los dispositivos sin configuración propia heredan del tipo; se puede elegir explícitamente `Ninguno` para bloquear la herencia. Aplicado a dispositivo, poller, enlaces, SNMP Walk/Inventario, descubrimiento L2 y resolución de accesos.
    - [x] **10.7 Migración y verificación**: migración `011_device_type_inheritance.sql`; `go vet`, `go test`, lint, Vitest y build de frontend.

---

## 11. Tipos nuevos e iconos SVG personalizados (2026-12-24)

- [x] **11.1 Tipos predefinidos**: `access_point` pasa a llamarse **AP Exterior** con icono de sector direccional; se añaden **AP Interior** (`ap_indoor`, icono wifi doméstico), **PTP** (`ptp`, antena parabólica WiMax) y **Máquina Virtual (VM)** (`vm`).
- [x] **11.2 Subida manual de SVG**: nuevo endpoint admin `POST /custom-icons` con validación de SVG (tamaño, extensión y bloqueo de scripts/eventos/objetos incrustados); el editor de tipos permite subir un SVG desde disco y actualiza la vista previa en tiempo real. Los iconos se sirven desde `/custom-icons/` con cabeceras de seguridad y volumen persistente en Compose.
- [x] **11.3 Migración**: `012_device_type_icons.sql` actualiza el tipo AP existente e inserta los tres tipos nuevos como built-in.

---

## 12. Enlaces a texto, icono de mapa y SNMP Walk completo (2026-12-24)

- [x] **12.1 Enlaces a campos de texto**: los nodos `text_label` disponen de handles de conexión (centro) y pueden ser origen/destino de enlaces simples igual que dispositivos o submapas. El inspector de enlace muestra la etiqueta del texto como nombre del extremo.
- [x] **12.2 Icono de mapa**: nuevo icono 3D de mapa plegado con marcador para submapas y botones de volver; alias `building`/`map`/`submap` actualizados y usados por defecto en nuevas inserciones. El título de la ruta de mapa usa icono de mapa.
- [x] **12.3 SNMP Walk sin OID**: si no se indica OID, `POST /tools/snmp-walk` recorre todo el árbol desde `1.3.6.1`; se amplía el límite a 10.000 resultados y se resuelven nombres MIB precargados en memoria para evitar una consulta SQL por OID. La UI permite dejar el campo vacío.

---

## 13. Ping 3000 ms y renovación visual (2026-12-24)

- [x] **13.1 Sonda Ping por defecto a 3000 ms**: semillas y migración `013_ping_default_timeout.sql` actualizan la sonda integrada Ping y los servicios que aún conservaban el tiempo máximo anterior de 1800 ms.
- [x] **13.2 Renovación visual global**: nueva paleta y tokens de diseño, barra lateral oscura tipo NOC, topbar con indicador de conexión en directo, jerarquía tipográfica y espaciado renovados, tarjetas y tablas con elevación consistente, estados de foco accesibles, modales y avisos refinados, pantalla de acceso con panel visual oscuro e iconos vectoriales y favicon propio.
- [x] **13.3 Verificación**: `go vet`, `go test`, lint, Vitest, build de frontend y revisión visual en escritorio y móvil.

---

## 14. Mapa profesional y reorganización del menú (2026-12-24)

- [x] **14.1 Mapa renovado**: nodos con bandeja de icono, acento de color por tipo, sombras y estados glass; enlaces con halo, etiquetas por nivel de tráfico y mejor contraste; zonas con etiqueta tipo chip; cabecera con contadores de nodos/enlaces y separador de acciones; controles de zoom recolocados; indicador de modo edición; estados vacíos en tarjeta y modal de ajustes del mapa dividido en secciones (apariencia, fondo, polling y etiqueta).
- [x] **14.2 Menú reorganizado**: nuevas secciones **Operación**, **Red y SNMP** y **Administración**; “Redes y listas” pasa a **Descubrimiento y listas**; “Informes avanzados” pasa a Operación; “Ajustes” queda como acceso único al espacio de configuración.
- [x] **14.3 Ajustes divididos por dominio**: nuevo espacio `/settings/:section` con navegación lateral agrupada en **Avisos** (Canales, Reglas de alerta, Mantenimiento, NOC y sonidos), **Inventario** (Tipos de dispositivo, Agentes remotos) y **Acceso y seguridad** (Usuarios, Grupos, API keys, Auditoría). Cada sección es una pantalla propia con título, subtítulo y acciones independientes.
- [x] **14.4 SNMP y MIBs**: el navegador MIB sale de “Sondas y funciones” y se une a los perfiles y al refresco SNMP en una página propia `/snmp` con pestañas **Perfiles SNMP** y **Catálogo MIB**, incluyendo importación/eliminación de módulos y creación rápida de funciones, sondas o etiquetas.
- [x] **14.5 Verificación**: lint, TypeScript, Vitest, build de frontend, `go vet`, `go test` y revisión visual de mapa, ajustes y SNMP en escritorio.

---

## Registro

- 2026-12-22: creado el documento a partir del análisis del repositorio.
- 2026-12-22: implementado el apartado 1 (P0) completo: migración 005 de canales, envío Syslog y formatos por proveedor con tests, Telegram `message`, rotación de `device_credentials`, SNMPv3 (nivel/contexto/protocolos) en todos los clientes y UI, filtros/transiciones de reglas de alerta, `device_ids` en SLA y tipos de sonda en permisos.
- 2026-12-22: implementado el apartado 2 (P1): controles de acceso en `/mibs/label`, `/discovery/links`, `/maps/import` y escritura de tipos de dispositivo solo admin; ocultación de acciones sin permiso en UI (Settings, Probes, Devices, Networks, Reports, Panels, Outages, Inspector, etc.); validación de contraseñas en `updateUser`; rate-limit de login y de herramientas por rol, bloqueo SSRF de metadata/link-local, CORS por allowlist (`CORS_ALLOWED_ORIGINS`), ámbito opcional de API keys por usuario (migración 006), core no root, cabeceras CSP/HSTS/Permissions-Policy en nginx y tests de rate-limit/bloqueo.
- 2026-12-22: implementado el apartado 3 (P1): `NotifyAck` desacoplado del contexto HTTP; selección determinista de mapa en alertas multi-mapa con filtros por intersección, agrupación coherente y enlace `Abrir mapa` por mapa; correlación `Parents` alineada con “si todos los padres caen”; descubrimiento manual con `/31` y `/32`; paridad del agente (TCP send/expect, columnas SNMP, fallback TCP/SNMP y `name_preference`); expresiones DSL para todas las sondas; recuperación de jobs RouterOS huérfanos al arrancar; ack masivo/expiración con `NotifyAck` y actualización de resúmenes/WebSocket; comunidad de traps recargable en caliente; Syslog asociado también por IPs secundarias. Valorado SNMPv3 en traps y feed/reglas propias de Syslog y documentado como limitación.
- 2026-12-22: implementado el apartado 4 (P2): edición/borrado de funciones DSL; `is_default` en perfiles SNMP (API/UI); 4 plantillas RouterOS integradas (migración 007); edición de usuarios con nombre, rol, contraseña y restricciones; plantillas de título/cuerpo en canales y `defaultChannelConfig` al abrir el modal; historial `notification_deliveries` con reintentos y pruebas SMS/runbook; `/reports/sla` delegado al servicio común y marcado obsoleto + validación de `REPORT_DIR`; OpenAPI completo con todos los endpoints y esquemas; refresco en tiempo real de Devices/Outages/Panels; etiquetas “Fase 3” eliminadas; retención configurable de events/traps/audit + índice `service_metrics(device_id,time)`; limpieza de fondos/sonidos huérfanos; eliminada la columna muerta `filter_probe_ids`.
- 2026-12-22: implementado el apartado 5: variables de configuración pasadas en compose (incluidas fuentes de clave Vault/fichero/CMD, retención, receptores, REPORT_DIR, TZ/PUBLIC_URL y CUSTOM_ICONS_PATH en el overlay avanzado); `ENCRYPTION_KEY` deja de ser obligatoria en la interpolación de Compose; seed demo movido a IPs de documentación `192.0.2.0/24` y funciones/canal/regla NOC movidos a migración base `008`; CI con PostgreSQL/TimescaleDB y Redis para tests de integración de handlers/migraciones/secretos, más tests unitarios de ws/agents/receivers/correlation/poller; lint y tests Vitest de frontend; `iproute2` verificado en la imagen runtime; tags de imágenes fijados; README/CHANGELOG actualizados.
- 2026-12-22: revisión adicional de bugs: filtrado por permisos en SQL antes del límite en outages/events/traps; comprobación de estado HTTP en Opsgenie/SMS y validación de SMS incompleto; error explícito si falta perfil SNMP o no se descifra; permisos de sondas en detalle/catálogo/métricas y de enlaces; redacción de URLs de canales; limpieza de canales en más reglas; validación de mapa padre y prevención de ciclos; CTEs con `UNION`; ajustes de elementos `network` y `ensureDeviceProbe`; tests unitarios y de integración añadidos.
- 2026-12-22: implementado el apartado 7: maestro de enlace limitado a los extremos con validación backend; soporte web móvil (menú lateral deslizante, topbar compacta, controles táctiles y estilos adaptados); estilos de texto libre (color/fondo, tamaño, alineación, negrita, cursiva, subrayado); `ifAlias`/`ifDescr` en interfaces SNMP y en el inspector de enlaces; tipos de dispositivo built-in eliminables; `PATCH` de sondas de dispositivo y gestor de sondas reutilizable en inventario y mapa.
- 2026-12-22: corregido ICMP en la imagen all-in-one: al ejecutar el core como usuario `netmonitor` se perdían las capabilities del contenedor; supervisord lo lanza mediante `setpriv` con `cap_net_raw` ambiental para que ping/traceroute funcionen sin volver a root.
- 2026-12-23: corregido el inspector de dispositivo para conservar la sonda seleccionada entre refrescos en tiempo real y no volver siempre a la sonda Ping; solo cambia si la sonda seleccionada se elimina o deja de existir.
- 2026-12-23: revisadas las sondas y funciones integradas: los gráficos de servicio usan el valor real con su unidad (CPU y temperatura), los porcentajes se muestran sin decimales, el uptime se muestra formateado sin gráfico ni métricas numéricas (migración 009) y el agente remoto replica el mismo tratamiento.
- 2026-12-24: corregido el OID de CPU integrado (`hrProcessorLoad` con media de todos los núcleos en lugar del voltaje de 5 V), limpiadas las métricas históricas erróneas de CPU (migración 010) y simplificada la lista de sondas para mostrar solo estado y valor, sin `timeout`, reintentos ni criticidad.
- 2026-12-24: mejoras de UI y herencia por tipo: popups verdes para recuperaciones, tráfico de enlaces persistente, iconos 3D con visor en tiempo real, historial de avisos paginado con filtros, filtros de tabla en Dispositivos, y perfil SNMP/credenciales genéricas por tipo con herencia y opción `Ninguno` (migración 011).
- 2026-12-24: nuevos tipos predefinidos AP Exterior (sector direccional), AP Interior, PTP (antena parabólica WiMax) y Máquina Virtual (VM), con subida manual de iconos SVG desde el editor de tipos (migración 012).
- 2026-12-24: permitidos enlaces a etiquetas de texto libre, nuevo icono 3D de mapa/submapa y SNMP Walk sin OID recorriendo todo el árbol desde `1.3.6.1` con hasta 10.000 resultados.
- 2026-12-24: sonda Ping por defecto con timeout de 3000 ms (migración 013) y renovación visual global del frontend: barra lateral oscura tipo NOC, topbar con estado en directo, tarjetas, tablas, modales y pantalla de acceso renovados, iconos vectoriales en el login y favicon propio.
- 2026-12-24: mapa renovado (nodos con bandeja de icono y acento por tipo, enlaces y etiquetas refinados, controles recolocados, cabecera con contadores y ajustes por secciones), menú reorganizado en Operación/Red y SNMP/Administración, Ajustes dividido por dominios con navegación agrupada y nueva página SNMP y MIBs con perfiles y catálogo MIB.

