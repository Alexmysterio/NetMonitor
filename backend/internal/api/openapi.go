package api

import "net/http"

type opOption func(map[string]any)

func ref(name string) map[string]any { return map[string]any{"$ref": "#/components/schemas/" + name} }
func arr(items any) map[string]any   { return map[string]any{"type": "array", "items": items} }
func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func num(desc string) map[string]any {
	return map[string]any{"type": "number", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func datetime(desc string) map[string]any {
	return map[string]any{"type": "string", "format": "date-time", "description": desc}
}
func obj(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}
func freeObj(desc string) map[string]any {
	return map[string]any{"type": "object", "description": desc, "additionalProperties": true}
}

func jsonContent(schema any) map[string]any {
	return map[string]any{"application/json": map[string]any{"schema": schema}}
}

func envelope(data any) map[string]any {
	props := map[string]any{"success": boolean("Indica si la operación fue correcta"), "message": str("Mensaje opcional")}
	if data != nil {
		props["data"] = data
	}
	return obj(props, "success")
}

func newOp(summary, description, tag string, opts ...opOption) map[string]any {
	m := map[string]any{
		"summary": summary, "description": description, "tags": []string{tag},
		"responses": map[string]any{
			"200":     map[string]any{"description": "OK", "content": jsonContent(envelope(nil))},
			"default": map[string]any{"description": "Error", "content": jsonContent(ref("ErrorResponse"))},
		},
	}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

func okData(schema any) opOption {
	return func(m map[string]any) {
		m["responses"].(map[string]any)["200"] = map[string]any{"description": "OK", "content": jsonContent(envelope(schema))}
	}
}
func createdData(schema any) opOption {
	return func(m map[string]any) {
		responses := m["responses"].(map[string]any)
		delete(responses, "200")
		responses["201"] = map[string]any{"description": "Creado", "content": jsonContent(envelope(schema))}
	}
}
func fileResponse(contentType, description string) opOption {
	return func(m map[string]any) {
		m["responses"].(map[string]any)["200"] = map[string]any{
			"description": description,
			"content":     map[string]any{contentType: map[string]any{"schema": map[string]any{"type": "string", "format": "binary"}}},
		}
	}
}
func requestBody(schema any) opOption {
	return func(m map[string]any) {
		m["requestBody"] = map[string]any{"required": true, "content": jsonContent(schema)}
	}
}
func multipartBody(schema any, required ...string) opOption {
	return func(m map[string]any) {
		if len(required) > 0 {
			if schemaObj, ok := schema.(map[string]any); ok {
				schemaObj["required"] = required
			}
		}
		m["requestBody"] = map[string]any{
			"required": true,
			"content":  map[string]any{"multipart/form-data": map[string]any{"schema": schema}},
		}
	}
}
func pathParams(names ...string) opOption {
	return func(m map[string]any) {
		params, _ := m["parameters"].([]any)
		for _, name := range names {
			params = append(params, map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
		}
		m["parameters"] = params
	}
}
func query(name, description string) opOption {
	return func(m map[string]any) {
		params, _ := m["parameters"].([]any)
		params = append(params, map[string]any{"name": name, "in": "query", "required": false, "description": description, "schema": map[string]any{"type": "string"}})
		m["parameters"] = params
	}
}

func (s *Server) openapi(w http.ResponseWriter, r *http.Request) {
	spec := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title": "NetMonitor API", "version": "0.2.0",
			"description": "API REST de NetMonitor. Autenticación Bearer JWT o X-API-Key. Los endpoints WebSocket (/ws en la raíz) quedan fuera del prefijo /api/v1.",
		},
		"servers": []map[string]string{{"url": "/api/v1", "description": "API REST"}},
		"tags": []map[string]string{
			{"name": "auth", "description": "Autenticación y sesión"},
			{"name": "maps", "description": "Mapas, elementos y enlaces"},
			{"name": "devices", "description": "Inventario y monitorización"},
			{"name": "probes", "description": "Sondas, funciones y perfiles SNMP"},
			{"name": "alerts", "description": "Reglas, canales y notificaciones"},
			{"name": "reports", "description": "Informes y SLA"},
			{"name": "routeros", "description": "Gestión RouterOS"},
			{"name": "tools", "description": "Diagnóstico y descubrimiento"},
			{"name": "admin", "description": "Administración"},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]string{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"},
				"apiKey":     map[string]string{"type": "apiKey", "in": "header", "name": "X-API-Key"},
			},
			"schemas": openAPISchemas(),
		},
		"security": []map[string]any{{"bearerAuth": []string{}}, {"apiKey": []string{}}},
		"paths":    openAPIPaths(),
	}
	writeJSON(w, http.StatusOK, spec)
}

func openAPIPaths() map[string]map[string]any {
	const (
		tAuth = "auth"
		tMaps = "maps"
		tDev  = "devices"
		tPrb  = "probes"
		tAlr  = "alerts"
		tRep  = "reports"
		tROS  = "routeros"
		tTool = "tools"
		tAdm  = "admin"
	)
	op := newOp
	return map[string]map[string]any{
		"/health":                    map[string]any{"get": op("Health", "Estado del servicio y conectividad con PostgreSQL", tAuth)},
		"/openapi.json":              map[string]any{"get": op("OpenAPI", "Especificación OpenAPI de esta API", tAuth, okData(freeObj("Documento OpenAPI")))},
		"/auth/login":                map[string]any{"post": op("Login", "Autentica usuario y devuelve JWT", tAuth, requestBody(ref("LoginRequest")), okData(ref("LoginResponse")))},
		"/auth/me":                   map[string]any{"get": op("Usuario actual", "Perfil y permisos efectivos", tAuth, okData(ref("User")))},
		"/agent/ws":                  map[string]any{"get": op("WebSocket de agentes", "Conexión saliente de agentes remotos (token Bearer)", tAdm)},
		"/telegram/webhook/{id}":     map[string]any{"post": op("Webhook de Telegram", "Callback público de botones y comandos", tAlr, pathParams("id"))},
		"/tools/winbox/redeem":       map[string]any{"post": op("Canjear ticket Winbox", "Uso exclusivo del puente local", tTool, requestBody(ref("WinboxRedeemRequest")))},
		"/tools/winbox/bridge.ps1":   map[string]any{"get": op("Puente Winbox", "Descarga el script PowerShell del puente", tTool, fileResponse("text/plain", "Script PowerShell"))},
		"/tools/winbox/launcher.vbs": map[string]any{"get": op("Lanzador Winbox", "Descarga el lanzador VBS del puente", tTool, fileResponse("text/plain", "Script VBS"))},
		"/ws":                        map[string]any{"get": op("WebSocket de UI", "Ruta raíz /ws (fuera de /api/v1). Requiere token JWT o API key", tDev)},

		"/dashboard/summary":           map[string]any{"get": op("Resumen del dashboard", "Contadores globales filtrados por permisos", tDev, okData(ref("DashboardSummary")))},
		"/maps":                        map[string]any{"get": op("Listar mapas", "Mapas visibles con resumen", tMaps, okData(arr(ref("Map")))), "post": op("Crear mapa", "Nuevo mapa o submapa", tMaps, requestBody(ref("MapRequest")), createdData(ref("IdResponse")))},
		"/maps/import":                 map[string]any{"post": op("Importar mapa", "Importa un mapa exportado", tMaps, requestBody(ref("MapImportRequest")), createdData(ref("IdResponse")))},
		"/maps/{id}":                   map[string]any{"get": op("Obtener mapa", "Metadatos del mapa", tMaps, pathParams("id"), okData(ref("Map"))), "patch": op("Editar mapa", "Actualiza metadatos", tMaps, pathParams("id"), requestBody(ref("MapRequest"))), "put": op("Editar mapa", "Actualiza metadatos", tMaps, pathParams("id"), requestBody(ref("MapRequest"))), "delete": op("Eliminar mapa", "Elimina el mapa y sus elementos", tMaps, pathParams("id"))},
		"/maps/{id}/canvas":            map[string]any{"get": op("Canvas del mapa", "Elementos y enlaces con etiquetas renderizadas", tMaps, pathParams("id"), okData(ref("Canvas")))},
		"/maps/{id}/layout":            map[string]any{"patch": op("Guardar layout", "Posiciones, tamaños, zonas y viewport", tMaps, pathParams("id"), requestBody(ref("MapLayoutRequest")))},
		"/maps/{id}/elements":          map[string]any{"post": op("Crear elemento", "Añade un nodo al mapa", tMaps, pathParams("id"), requestBody(ref("MapElementRequest")), createdData(ref("IdResponse")))},
		"/maps/{id}/elements/{elemID}": map[string]any{"patch": op("Editar elemento", "Actualiza un nodo", tMaps, pathParams("id", "elemID"), requestBody(ref("MapElementRequest"))), "delete": op("Eliminar elemento", "Quita un nodo del mapa", tMaps, pathParams("id", "elemID"))},
		"/maps/{id}/links":             map[string]any{"post": op("Crear enlace", "Crea un enlace entre elementos", tMaps, pathParams("id"), requestBody(ref("MapLinkRequest")), createdData(ref("IdResponse")))},
		"/maps/{id}/links/{linkID}":    map[string]any{"patch": op("Editar enlace", "Actualiza un enlace", tMaps, pathParams("id", "linkID"), requestBody(ref("MapLinkRequest"))), "delete": op("Eliminar enlace", "Borra un enlace", tMaps, pathParams("id", "linkID"))},
		"/maps/{id}/background":        map[string]any{"post": op("Subir fondo", "Imagen PNG/JPG/WebP hasta 12 MB", tMaps, pathParams("id"), multipartBody(obj(map[string]any{"file": map[string]any{"type": "string", "format": "binary"}}), "file"), okData(obj(map[string]any{"background_image": str("URL del fondo")})))},
		"/maps/{id}/export":            map[string]any{"get": op("Exportar mapa", "Exporta mapa en formato netmonitor-map/v1", tMaps, pathParams("id"), okData(freeObj("Mapa exportado")))},

		"/networks":                   map[string]any{"get": op("Listar redes", "Descubrimientos programados", tTool, okData(arr(ref("Network")))), "post": op("Crear red", "Crea un descubrimiento programado", tTool, requestBody(ref("NetworkRequest")), createdData(ref("IdResponse")))},
		"/networks/{id}":              map[string]any{"put": op("Editar red", "Actualiza el descubrimiento", tTool, pathParams("id"), requestBody(ref("NetworkRequest"))), "delete": op("Eliminar red", "Borra el descubrimiento", tTool, pathParams("id"))},
		"/networks/{id}/scan":         map[string]any{"post": op("Escanear red", "Ejecuta el descubrimiento ahora", tTool, pathParams("id"), okData(ref("NetworkScanRun")))},
		"/networks/{id}/runs":         map[string]any{"get": op("Historial de escaneos", "Últimas ejecuciones", tTool, pathParams("id"), okData(arr(ref("NetworkScanRun"))))},
		"/networks/{id}/runs/{runID}": map[string]any{"get": op("Detalle de escaneo", "Resultado de una ejecución", tTool, pathParams("id", "runID"), okData(ref("NetworkScanRun")))},
		"/networks/{id}/apply":        map[string]any{"post": op("Aplicar descubrimiento", "Crea los hosts seleccionados", tTool, pathParams("id"), requestBody(obj(map[string]any{"run_id": str("Ejecución"), "ips": arr(str("IPs seleccionadas"))})))},

		"/address-lists":                        map[string]any{"get": op("Listar listas", "Listas de direcciones", tMaps, okData(arr(ref("AddressList")))), "post": op("Crear lista", "Nueva lista", tMaps, requestBody(ref("AddressListRequest")), createdData(ref("IdResponse")))},
		"/address-lists/{id}":                   map[string]any{"get": op("Obtener lista", "Lista y entradas", tMaps, pathParams("id"), okData(ref("AddressList"))), "put": op("Editar lista", "Actualiza metadatos", tMaps, pathParams("id"), requestBody(ref("AddressListRequest"))), "delete": op("Eliminar lista", "Borra la lista", tMaps, pathParams("id"))},
		"/address-lists/{id}/entries":           map[string]any{"post": op("Añadir entrada", "Añade una IP o CIDR", tMaps, pathParams("id"), requestBody(ref("AddressListEntryRequest")), createdData(ref("IdResponse")))},
		"/address-lists/{id}/entries/{entryID}": map[string]any{"delete": op("Eliminar entrada", "Quita una entrada", tMaps, pathParams("id", "entryID"))},
		"/address-lists/{id}/import":            map[string]any{"post": op("Importar lista", "Importa texto/CSV de entradas", tMaps, pathParams("id"), requestBody(obj(map[string]any{"text": str("Contenido"), "replace": boolean("Reemplazar")})))},
		"/address-lists/{id}/export":            map[string]any{"get": op("Exportar lista", "Exporta entradas", tMaps, pathParams("id"), query("format", "csv o json"))},

		"/panels":      map[string]any{"get": op("Listar paneles", "Paneles propios y compartidos", tMaps, okData(arr(ref("Panel")))), "post": op("Crear panel", "Nuevo panel de widgets", tMaps, requestBody(ref("PanelRequest")), createdData(ref("IdResponse")))},
		"/panels/{id}": map[string]any{"put": op("Editar panel", "Actualiza widgets y compartición", tMaps, pathParams("id"), requestBody(ref("PanelRequest"))), "delete": op("Eliminar panel", "Borra el panel", tMaps, pathParams("id"))},

		"/metrics/catalog":      map[string]any{"get": op("Catálogo de métricas", "Series disponibles", tDev, okData(arr(ref("MetricCatalogEntry"))))},
		"/metrics/compare":      map[string]any{"get": op("Comparar métricas", "Devuelve series históricas", tDev, query("series", "IDs separados por coma"), query("range", "1h, 6h, 24h, 7d, 30d"), query("from", "ISO8601"), query("to", "ISO8601"), okData(ref("MetricCompareResponse")))},
		"/metrics/service/{id}": map[string]any{"get": op("Métricas de servicio", "Histórico de un servicio", tDev, pathParams("id"), query("range", "Rango temporal"), okData(arr(ref("MetricPoint"))))},
		"/metrics/link/{id}":    map[string]any{"get": op("Métricas de enlace", "Histórico de tráfico", tDev, pathParams("id"), query("range", "Rango temporal"), okData(arr(ref("MetricPoint"))))},
		"/metrics/device/{id}":  map[string]any{"get": op("Métricas de dispositivo", "Histórico agregado", tDev, pathParams("id"), query("range", "Rango temporal"), okData(arr(ref("MetricPoint"))))},

		"/notification-sounds":      map[string]any{"get": op("Listar sonidos", "Sonidos NOC subidos", tDev, okData(arr(ref("NotificationSound")))), "post": op("Subir sonido", "MP3/WAV/OGG/WebM/M4A hasta 8 MB", tDev, multipartBody(obj(map[string]any{"file": map[string]any{"type": "string", "format": "binary"}, "name": str("Nombre opcional")}), "file"), createdData(ref("NotificationSound")))},
		"/notification-sounds/{id}": map[string]any{"delete": op("Eliminar sonido", "Borra sonido y archivo", tDev, pathParams("id"))},
		"/settings/noc":             map[string]any{"get": op("Ajustes NOC", "Popup, flash y sonido", tDev, okData(ref("NOCSettings"))), "put": op("Guardar ajustes NOC", "Actualiza preferencias NOC", tDev, requestBody(ref("NOCSettings")))},
		"/mibs/label":               map[string]any{"post": op("Añadir OID a etiqueta", "Crea/reutiliza función DSL y la añade al nodo", tPrb, requestBody(ref("MibLabelRequest")))},

		"/devices":                                map[string]any{"get": op("Listar dispositivos", "Inventario filtrado por permisos", tDev, query("q", "Texto"), query("status", "Estado"), query("limit", "Máximo"), okData(arr(ref("Device")))), "post": op("Crear dispositivo", "Alta de dispositivo", tDev, requestBody(ref("DeviceRequest")), createdData(ref("IdResponse")))},
		"/devices/bulk":                           map[string]any{"post": op("Acciones masivas", "Perfil SNMP, etiquetas, monitorización, ACK, sondeo o borrado", tDev, requestBody(ref("BulkDeviceRequest")))},
		"/devices/{id}":                           map[string]any{"get": op("Obtener dispositivo", "Detalle completo", tDev, pathParams("id"), okData(ref("Device"))), "put": op("Editar dispositivo", "Actualiza configuración", tDev, pathParams("id"), requestBody(ref("DeviceUpdateRequest"))), "delete": op("Borrar dispositivo", "Elimina dispositivo y recursos asociados", tDev, pathParams("id"))},
		"/devices/{id}/acknowledge":               map[string]any{"post": op("Reconocer dispositivo", "Marca ACK manual", tDev, pathParams("id"), requestBody(ref("AckRequest"))), "delete": op("Quitar ACK", "Desmarca ACK", tDev, pathParams("id"))},
		"/devices/{id}/poll-now":                  map[string]any{"post": op("Sondear ahora", "Fuerza comprobación de servicios", tDev, pathParams("id"))},
		"/devices/{id}/maintenance":               map[string]any{"post": op("Mantenimiento", "Programa mantenimiento temporal", tDev, pathParams("id"), requestBody(ref("MaintenanceRequest")))},
		"/devices/{id}/interfaces":                map[string]any{"get": op("Interfaces SNMP", "Lista de interfaces", tDev, pathParams("id"), okData(arr(freeObj("Interfaz"))))},
		"/devices/{id}/snmp-info":                 map[string]any{"get": op("Inventario SNMP", "Sistema, IPs, interfaces, ARP y rutas", tDev, pathParams("id"), okData(ref("SnmpInfo")))},
		"/devices/{id}/services":                  map[string]any{"get": op("Servicios", "Sondas asignadas", tDev, pathParams("id"), okData(arr(ref("DeviceService")))), "post": op("Añadir servicio", "Asigna una sonda", tDev, pathParams("id"), requestBody(ref("DeviceServiceRequest")))},
		"/devices/{id}/services/{serviceID}":      map[string]any{"patch": op("Editar servicio", "Modifica intervalo, timeout, reintentos, criticidad o estado", tDev, pathParams("id", "serviceID"), requestBody(ref("DeviceServiceUpdateRequest"))), "delete": op("Eliminar servicio", "Quita la sonda del dispositivo", tDev, pathParams("id", "serviceID"))},
		"/devices/{id}/ensure-probe":              map[string]any{"post": op("Ajustar sonda", "Crea la sonda ICMP/TCP/SNMP adecuada", tDev, pathParams("id"), requestBody(obj(map[string]any{"method": str("icmp, tcp o snmp"), "tcp_port": integer("Puerto")})))},
		"/devices/{id}/credentials":               map[string]any{"get": op("Accesos", "Credenciales efectivas Winbox/Web/SSH", tDev, pathParams("id"), okData(arr(ref("DeviceCredential"))))},
		"/devices/{id}/credentials/{kind}":        map[string]any{"put": op("Guardar acceso", "Cifra credencial por tipo", tDev, pathParams("id", "kind"), requestBody(ref("DeviceCredentialRequest"))), "delete": op("Quitar acceso", "Vuelve al respaldo RouterOS", tDev, pathParams("id", "kind"))},
		"/devices/{id}/credentials/{kind}/reveal": map[string]any{"post": op("Revelar acceso", "Devuelve la contraseña explícitamente", tDev, pathParams("id", "kind"), okData(obj(map[string]any{"password": str("Contraseña")})))},

		"/device-types":                         map[string]any{"get": op("Tipos de equipo", "Catálogo de tipos", tDev, okData(arr(ref("DeviceType")))), "post": op("Crear tipo", "Solo admin", tAdm, requestBody(ref("DeviceTypeRequest")), createdData(ref("IdResponse")))},
		"/device-types/{id}":                    map[string]any{"put": op("Editar tipo", "Solo admin", tAdm, pathParams("id"), requestBody(ref("DeviceTypeRequest"))), "delete": op("Eliminar tipo", "Solo admin", tAdm, pathParams("id"))},
		"/device-types/{id}/credentials":        map[string]any{"get": op("Credenciales genéricas del tipo", "Winbox, Web y SSH heredables", tAdm, pathParams("id"), okData(arr(ref("DeviceCredential"))))},
		"/device-types/{id}/credentials/{kind}": map[string]any{"put": op("Guardar credencial genérica", "Cifra credencial por tipo de acceso", tAdm, pathParams("id", "kind"), requestBody(ref("DeviceCredentialRequest"))), "delete": op("Quitar credencial genérica", "Los dispositivos dejan de heredarla", tAdm, pathParams("id", "kind"))},
		"/custom-icons":                         map[string]any{"post": op("Subir icono SVG", "Guarda un SVG personalizado para tipos de dispositivo", tAdm, multipartBody(obj(map[string]any{"file": map[string]any{"type": "string", "format": "binary"}}), "file"), createdData(obj(map[string]any{"icon": str("/custom-icons/archivo.svg"), "filename": str("archivo.svg")})))},

		"/probes":             map[string]any{"get": op("Listar sondas", "Plantillas de comprobación", tPrb, okData(arr(ref("Probe")))), "post": op("Crear sonda", "Nueva plantilla", tPrb, requestBody(ref("ProbeRequest")), createdData(ref("IdResponse")))},
		"/probes/{id}":        map[string]any{"put": op("Editar sonda", "Actualiza plantilla", tPrb, pathParams("id"), requestBody(ref("ProbeRequest"))), "delete": op("Eliminar sonda", "No permite built-in ni asignadas", tPrb, pathParams("id"))},
		"/functions":          map[string]any{"get": op("Listar funciones", "Funciones DSL para etiquetas y sondas", tPrb, okData(arr(ref("FunctionDef")))), "post": op("Crear función", "Nueva función DSL", tPrb, requestBody(ref("FunctionRequest")), createdData(ref("IdResponse")))},
		"/functions/{id}":     map[string]any{"put": op("Editar función", "Actualiza expresión, descripción y unidad", tPrb, pathParams("id"), requestBody(ref("FunctionRequest"))), "delete": op("Eliminar función", "No permite built-in", tPrb, pathParams("id"))},
		"/snmp-profiles":      map[string]any{"get": op("Perfiles SNMP", "Perfiles v1/v2c/v3", tPrb, okData(arr(ref("SnmpProfile")))), "post": op("Crear perfil SNMP", "Solo admin; secretos cifrados", tAdm, requestBody(ref("SnmpProfileRequest")), createdData(ref("IdResponse")))},
		"/snmp-profiles/{id}": map[string]any{"put": op("Editar perfil SNMP", "Solo admin; conserva secretos omitidos", tAdm, pathParams("id"), requestBody(ref("SnmpProfileRequest"))), "delete": op("Eliminar perfil SNMP", "Solo admin", tAdm, pathParams("id"))},
		"/mibs":               map[string]any{"get": op("Listar MIBs", "Módulos importados", tPrb, okData(arr(ref("MibModule"))))},
		"/mibs/import":        map[string]any{"post": op("Importar MIB", "Sube un archivo MIB", tPrb, requestBody(ref("MibImportRequest")), createdData(ref("MibImportResult")))},
		"/mibs/import-batch":  map[string]any{"post": op("Importar lote MIB", "Varios módulos", tPrb, requestBody(obj(map[string]any{"files": arr(ref("MibImportRequest"))})), createdData(freeObj("Resultado")))},
		"/mibs/{module}":      map[string]any{"delete": op("Eliminar MIB", "Elimina módulo importado", tPrb, pathParams("module"))},
		"/mibs/objects":       map[string]any{"get": op("Buscar objetos MIB", "Árbol/consulta de OIDs", tPrb, query("q", "Texto"), query("module", "Módulo"), query("limit", "Máximo"), okData(arr(ref("MibObject"))))},

		"/users":               map[string]any{"get": op("Listar usuarios", "Solo admin", tAdm, okData(arr(ref("User")))), "post": op("Crear usuario", "Solo admin", tAdm, requestBody(ref("UserRequest")), createdData(ref("IdResponse")))},
		"/users/{id}":          map[string]any{"put": op("Editar usuario", "Nombre, rol, contraseña y restricciones", tAdm, pathParams("id"), requestBody(ref("UserUpdateRequest"))), "delete": op("Eliminar usuario", "Solo admin", tAdm, pathParams("id"))},
		"/users/{id}/maps":     map[string]any{"get": op("Mapas de usuario", "Mapas permitidos", tAdm, pathParams("id"), okData(arr(str("ID de mapa")))), "put": op("Asignar mapas", "Restringe a mapas concretos", tAdm, pathParams("id"), requestBody(ref("UserScopeRequest")))},
		"/users/{id}/groups":   map[string]any{"get": op("Grupos de usuario", "Grupos permitidos", tAdm, pathParams("id"), okData(arr(str("ID de grupo")))), "put": op("Asignar grupos", "Restringe a grupos", tAdm, pathParams("id"), requestBody(ref("UserScopeRequest")))},
		"/users/{id}/devices":  map[string]any{"get": op("Dispositivos de usuario", "Dispositivos permitidos", tAdm, pathParams("id"), okData(arr(str("ID de dispositivo")))), "put": op("Asignar dispositivos", "Restringe a dispositivos", tAdm, pathParams("id"), requestBody(ref("UserScopeRequest")))},
		"/device-groups":       map[string]any{"get": op("Listar grupos", "Grupos de dispositivos", tAdm, okData(arr(ref("DeviceGroup")))), "post": op("Crear grupo", "Solo admin", tAdm, requestBody(ref("DeviceGroupRequest")), createdData(ref("IdResponse")))},
		"/device-groups/{id}":  map[string]any{"put": op("Editar grupo", "Solo admin", tAdm, pathParams("id"), requestBody(ref("DeviceGroupRequest"))), "delete": op("Eliminar grupo", "Solo admin", tAdm, pathParams("id"))},
		"/audit":               map[string]any{"get": op("Auditoría", "Últimas acciones auditadas", tAdm, query("limit", "Máximo"), okData(arr(ref("AuditEntry"))))},
		"/api-keys":            map[string]any{"get": op("Listar API keys", "Solo admin", tAdm, okData(arr(ref("ApiKey")))), "post": op("Crear API key", "Devuelve token una sola vez", tAdm, requestBody(ref("ApiKeyRequest")), createdData(ref("ApiKeyCreated")))},
		"/api-keys/{id}":       map[string]any{"put": op("Editar API key", "Rol, ámbito y estado", tAdm, pathParams("id"), requestBody(ref("ApiKeyRequest"))), "delete": op("Eliminar API key", "Revoca la clave", tAdm, pathParams("id"))},
		"/agents":              map[string]any{"get": op("Listar agentes", "Agentes remotos", tAdm, okData(arr(ref("Agent")))), "post": op("Crear agente", "Devuelve token una sola vez", tAdm, requestBody(ref("AgentRequest")), createdData(ref("AgentCreated")))},
		"/agents/{id}":         map[string]any{"put": op("Editar agente", "Cuota o nombre", tAdm, pathParams("id"), requestBody(ref("AgentRequest"))), "delete": op("Eliminar agente", "Borra el agente", tAdm, pathParams("id"))},
		"/agents/{id}/update":  map[string]any{"post": op("Actualizar binario", "Envía orden de actualización firmada", tAdm, pathParams("id"), requestBody(ref("AgentUpdateRequest")))},
		"/agent-releases":      map[string]any{"get": op("Listar releases", "Versiones publicadas", tAdm, okData(arr(ref("AgentRelease")))), "post": op("Publicar release", "Registra versión firmada", tAdm, requestBody(ref("AgentReleaseRequest")), createdData(ref("IdResponse")))},
		"/agent-releases/{id}": map[string]any{"delete": op("Eliminar release", "Borra release", tAdm, pathParams("id"))},
		"/agents/update":       map[string]any{"post": op("Despliegue de agentes", "Actualiza por canal o release", tAdm, requestBody(ref("AgentBatchUpdateRequest")))},

		"/routeros/inventory":         map[string]any{"get": op("Inventario RouterOS", "Versión, modelo, credencial y sincronización", tROS, okData(ref("RouterOSInventory")))},
		"/routeros/inventory/refresh": map[string]any{"post": op("Sincronizar RouterOS", "Lectura de identidad y snapshot", tROS, requestBody(obj(map[string]any{"device_ids": arr(str("IDs"))})), okData(arr(ref("RouterOSRefreshResult"))))},
		"/routeros/credentials":       map[string]any{"get": op("Credenciales RouterOS", "Listado sin contraseñas", tROS, okData(arr(ref("RouterOSCredential")))), "post": op("Crear credencial RouterOS", "Cifrada en reposo", tROS, requestBody(ref("RouterOSCredentialRequest")), createdData(ref("IdResponse")))},
		"/routeros/credentials/{id}":  map[string]any{"put": op("Editar credencial RouterOS", "Contraseña vacía = mantener", tROS, pathParams("id"), requestBody(ref("RouterOSCredentialRequest"))), "delete": op("Eliminar credencial RouterOS", "Desasigna equipos", tROS, pathParams("id"))},
		"/routeros/assign":            map[string]any{"post": op("Asignar credencial", "Asocia credencial a un dispositivo", tROS, requestBody(ref("RouterOSAssignRequest")))},
		"/routeros/test":              map[string]any{"post": op("Probar RouterOS", "Comprueba conexión", tROS, requestBody(obj(map[string]any{"device_id": str("Dispositivo"), "credential_id": str("Credencial"), "host": str("IP"), "port": integer("Puerto")})), okData(freeObj("Resultado de conexión")))},
		"/routeros/templates":         map[string]any{"get": op("Plantillas RouterOS", "Integradas y personalizadas", tROS, okData(arr(ref("RouterOSTemplate")))), "post": op("Crear plantilla RouterOS", "Plantilla Go validada", tROS, requestBody(ref("RouterOSTemplateRequest")), createdData(ref("IdResponse")))},
		"/routeros/templates/{id}":    map[string]any{"put": op("Editar plantilla RouterOS", "Solo admin", tROS, pathParams("id"), requestBody(ref("RouterOSTemplateRequest"))), "delete": op("Eliminar plantilla RouterOS", "No permite integradas", tROS, pathParams("id"))},
		"/routeros/templates/preview": map[string]any{"post": op("Previsualizar plantilla", "Renderiza variables por equipo", tROS, requestBody(ref("RouterOSTemplatePreviewRequest")), okData(obj(map[string]any{"content": str("Script renderizado"), "device": str("Equipo"), "variables": freeObj("Variables")})))},
		"/routeros/jobs":              map[string]any{"get": op("Trabajos RouterOS", "Listado con estado y estadísticas", tROS, okData(arr(ref("RouterOSJob")))), "post": op("Crear trabajo RouterOS", "Genera plan y exige aprobación", tROS, requestBody(ref("RouterOSJobRequest")), createdData(ref("RouterOSJobCreated")))},
		"/routeros/jobs/{id}":         map[string]any{"get": op("Detalle de trabajo", "Plan, targets y resultado", tROS, pathParams("id"), okData(ref("RouterOSJob"))), "delete": op("Eliminar trabajo", "Solo finalizados o cancelados", tROS, pathParams("id"))},
		"/routeros/jobs/{id}/approve": map[string]any{"post": op("Aprobar trabajo", "Pasa a approved", tROS, pathParams("id"))},
		"/routeros/jobs/{id}/dry-run": map[string]any{"post": op("Dry-run RouterOS", "Comprueba conectividad y snapshot", tROS, pathParams("id"), okData(arr(freeObj("Resultado dry-run"))))},
		"/routeros/jobs/{id}/run":     map[string]any{"post": op("Ejecutar trabajo", "Inicia despliegue aprobado", tROS, pathParams("id"))},
		"/routeros/jobs/{id}/cancel":  map[string]any{"post": op("Cancelar trabajo", "Solo pendientes o aprobados", tROS, pathParams("id"))},

		"/settings/key-status":      map[string]any{"get": op("Estado de clave", "Antigüedad y rotación de cifrado", tAdm, okData(freeObj("Estado de clave")))},
		"/settings/holidays":        map[string]any{"get": op("Festivos globales", "Lista de fechas", tAdm, okData(arr(str("Fecha")))), "put": op("Guardar festivos", "Actualiza calendario", tAdm, requestBody(obj(map[string]any{"holidays": arr(str("Fecha ISO"))})))},
		"/settings/snmp-refresh":    map[string]any{"get": op("Refresco SNMP global", "Intervalos por categoría", tAdm, okData(ref("SnmpRefreshSettings"))), "put": op("Guardar refresco SNMP", "Actualiza intervalos", tAdm, requestBody(ref("SnmpRefreshSettings")))},
		"/maintenance-windows":      map[string]any{"get": op("Ventanas de mantenimiento", "Listado", tDev, okData(arr(ref("MaintenanceWindow")))), "post": op("Crear mantenimiento", "Programa una ventana", tDev, requestBody(ref("MaintenanceWindowRequest")), createdData(ref("IdResponse")))},
		"/maintenance-windows/{id}": map[string]any{"delete": op("Eliminar mantenimiento", "Quita la ventana", tDev, pathParams("id"))},

		"/reports/sla":                map[string]any{"get": op("Informe SLA (obsoleto)", "Compatibilidad: usar /reports/devices. Cabecera Deprecation: true", tRep, query("from", "ISO8601"), query("to", "ISO8601"), query("map_id", "Mapa"), query("format", "json o csv"), okData(ref("LegacySlaReport")))},
		"/reports/overview":           map[string]any{"get": op("Resumen de disponibilidad", "KPIs de incidentes y disponibilidad", tRep, query("from", "ISO8601"), query("to", "ISO8601"), query("map_id", "Mapa"), okData(ref("ReportSummary")))},
		"/reports/devices":            map[string]any{"get": op("Disponibilidad por dispositivo", "Detalle por equipo", tRep, query("from", "ISO8601"), query("to", "ISO8601"), query("map_id", "Mapa"), okData(obj(map[string]any{"from": datetime(""), "to": datetime(""), "devices": arr(ref("ReportDevice"))})))},
		"/reports/interfaces":         map[string]any{"get": op("Disponibilidad por interfaz", "Métricas de enlaces", tRep, query("from", "ISO8601"), query("to", "ISO8601"), query("map_id", "Mapa"), okData(obj(map[string]any{"from": datetime(""), "to": datetime(""), "interfaces": arr(ref("ReportInterface"))})))},
		"/reports/monthly":            map[string]any{"get": op("Comparativa mensual", "Evolución mensual", tRep, query("months", "Número de meses"), query("map_id", "Mapa"), okData(arr(ref("ReportMonthlyRow"))))},
		"/reports/clients":            map[string]any{"get": op("SLA por cliente", "Cumplimiento por cliente", tRep, query("from", "ISO8601"), query("to", "ISO8601"), query("client_id", "Cliente"), okData(obj(map[string]any{"from": datetime(""), "to": datetime(""), "clients": arr(ref("ReportClientRow"))})))},
		"/reports/sla-clients":        map[string]any{"get": op("Clientes SLA", "Configuración de clientes", tRep, okData(arr(ref("SLAClient")))), "post": op("Crear cliente SLA", "Solo admin", tAdm, requestBody(ref("SLAClientRequest")), createdData(ref("IdResponse")))},
		"/reports/sla-clients/{id}":   map[string]any{"put": op("Editar cliente SLA", "Solo admin", tAdm, pathParams("id"), requestBody(ref("SLAClientRequest"))), "delete": op("Eliminar cliente SLA", "Solo admin", tAdm, pathParams("id"))},
		"/reports/schedules":          map[string]any{"get": op("Programaciones", "Informes programados", tAdm, okData(arr(ref("ReportSchedule")))), "post": op("Programar informe", "Solo admin", tAdm, requestBody(ref("ReportScheduleRequest")), createdData(ref("IdResponse")))},
		"/reports/schedules/{id}":     map[string]any{"put": op("Editar programación", "Solo admin", tAdm, pathParams("id"), requestBody(ref("ReportScheduleRequest"))), "delete": op("Eliminar programación", "Solo admin", tAdm, pathParams("id"))},
		"/reports/schedules/{id}/run": map[string]any{"post": op("Ejecutar programación", "Genera el informe ahora", tAdm, pathParams("id"), okData(ref("ReportRun")))},
		"/reports/runs":               map[string]any{"get": op("Ejecuciones de informe", "Historial", tRep, okData(arr(ref("ReportRun"))))},
		"/reports/runs/{id}/download": map[string]any{"get": op("Descargar informe", "Archivo PDF/CSV generado", tRep, pathParams("id"), fileResponse("application/octet-stream", "Archivo"))},
		"/reports/generate":           map[string]any{"post": op("Generar informe", "Genera PDF/CSV en servidor", tRep, requestBody(ref("ReportGenerateRequest")), createdData(ref("ReportRun")))},
		"/reports/storage":            map[string]any{"get": op("Almacenamiento de informes", "Configuración local/S3", tAdm, okData(ref("ReportStorageResponse"))), "put": op("Guardar almacenamiento", "Solo admin", tAdm, requestBody(ref("ReportStorage")))},
		"/reports/storage/test":       map[string]any{"post": op("Probar almacenamiento", "Escribe archivo de prueba", tAdm, requestBody(ref("ReportStorage")))},

		"/outages":                  map[string]any{"get": op("Listar incidencias", "Historial de caídas", tDev, query("limit", "Máximo"), okData(arr(ref("Outage"))))},
		"/outages/active":           map[string]any{"get": op("Incidencias activas", "Caídas sin cerrar", tDev, okData(arr(ref("Outage"))))},
		"/outages/{id}/acknowledge": map[string]any{"post": op("Reconocer incidencia", "Marca ACK de la incidencia", tDev, pathParams("id"), requestBody(ref("AckRequest")))},
		"/events":                   map[string]any{"get": op("Eventos", "Feed general de eventos", tDev, query("limit", "Máximo"), okData(arr(ref("Event"))))},
		"/traps":                    map[string]any{"get": op("Feed de traps", "Traps SNMP decodificados", tDev, query("severity", "Filtro"), query("device_id", "Dispositivo"), query("limit", "Máximo"), okData(arr(ref("TrapEvent"))))},
		"/traps/{id}":               map[string]any{"get": op("Detalle de trap", "Varbinds y raw", tDev, pathParams("id"), okData(ref("TrapEvent")))},
		"/traps/rules":              map[string]any{"get": op("Reglas de traps", "Listado", tDev, okData(arr(ref("TrapRule")))), "post": op("Crear regla de trap", "Solo admin", tAdm, requestBody(ref("TrapRuleRequest")), createdData(ref("IdResponse")))},
		"/traps/rules/{id}":         map[string]any{"put": op("Editar regla de trap", "Solo admin", tAdm, pathParams("id"), requestBody(ref("TrapRuleRequest"))), "delete": op("Eliminar regla de trap", "Solo admin", tAdm, pathParams("id"))},
		"/traps/notifications":      map[string]any{"get": op("Notificaciones MIB", "NOTIFICATION-TYPE importados", tDev, okData(arr(ref("MibNotification"))))},
		"/traps/settings":           map[string]any{"get": op("Ajustes de traps", "Comunidad y estado", tDev, okData(ref("TrapSettings"))), "put": op("Guardar ajustes de traps", "Comunidad en caliente; solo admin", tAdm, requestBody(ref("TrapSettings")))},
		"/traps/test":               map[string]any{"post": op("Probar trap", "Inyecta trap sintético", tAdm, requestBody(ref("TrapTestRequest")))},
		"/correlation/root/{id}":    map[string]any{"get": op("Causa raíz", "Resuelve el origen de una caída", tDev, pathParams("id"), okData(ref("CorrelationResolution")))},
		"/correlation/impact/{id}":  map[string]any{"get": op("Impacto de causa raíz", "Padres, L2 y equipos afectados", tDev, pathParams("id"), okData(ref("CorrelationImpact")))},
		"/correlation/recompute":    map[string]any{"post": op("Recalcular correlación", "Solo admin", tAdm)},
		"/imports/dude":             map[string]any{"get": op("Importaciones The Dude", "Historial", tAdm, okData(arr(freeObj("Importación"))))},
		"/imports/dude/preview":     map[string]any{"post": op("Preview The Dude", "Analiza SQLite o XML", tAdm, multipartBody(obj(map[string]any{"file": map[string]any{"type": "string", "format": "binary"}}), "file"), createdData(freeObj("Preview")))},
		"/imports/dude/{id}":        map[string]any{"get": op("Detalle de importación", "Preview guardado", tAdm, pathParams("id"), okData(freeObj("Importación")))},
		"/imports/dude/{id}/apply":  map[string]any{"post": op("Aplicar importación", "Crea mapas, dispositivos y enlaces", tAdm, pathParams("id"), requestBody(freeObj("Selección de importación")))},

		"/digest-rules":                                map[string]any{"get": op("Resúmenes", "Reglas de resumen periódico", tAlr, okData(arr(ref("DigestRule")))), "post": op("Crear resumen", "Nueva regla de resumen", tAlr, requestBody(ref("DigestRuleRequest")), createdData(ref("IdResponse")))},
		"/digest-rules/{id}":                           map[string]any{"put": op("Editar resumen", "Actualiza regla", tAlr, pathParams("id"), requestBody(ref("DigestRuleRequest"))), "delete": op("Eliminar resumen", "Borra regla", tAlr, pathParams("id"))},
		"/alert-rules":                                 map[string]any{"get": op("Listar reglas", "Reglas de alerta", tAlr, okData(arr(ref("AlertRule")))), "post": op("Crear regla", "Nueva regla de alerta", tAlr, requestBody(ref("AlertRuleRequest")), createdData(ref("IdResponse")))},
		"/alert-rules/{id}":                            map[string]any{"put": op("Editar regla", "Actualiza regla", tAlr, pathParams("id"), requestBody(ref("AlertRuleRequest"))), "delete": op("Eliminar regla", "Borra regla", tAlr, pathParams("id"))},
		"/notification-channels":                       map[string]any{"get": op("Listar canales", "Canales de notificación", tAlr, okData(arr(ref("NotificationChannel")))), "post": op("Crear canal", "Solo admin", tAdm, requestBody(ref("NotificationChannelRequest")), createdData(ref("IdResponse")))},
		"/notification-channels/{id}":                  map[string]any{"put": op("Editar canal", "Incluye plantillas y configuración", tAdm, pathParams("id"), requestBody(ref("NotificationChannelRequest"))), "delete": op("Eliminar canal", "Lo quita de las reglas", tAdm, pathParams("id"))},
		"/notification-channels/{id}/test":             map[string]any{"post": op("Probar canal", "Envía mensaje de prueba y registra entrega", tAdm, pathParams("id"))},
		"/notification-channels/{id}/telegram-webhook": map[string]any{"post": op("Configurar webhook Telegram", "Registra botones interactivos", tAdm, pathParams("id"), okData(obj(map[string]any{"webhook_url": str("URL del webhook")})))},
		"/notification-deliveries":                     map[string]any{"get": op("Historial de entregas", "Resultado, intentos y errores de notificaciones y pruebas", tAdm, query("channel_id", "Canal"), query("status", "success, failed o skipped"), query("event_type", "Tipo de evento"), query("q", "Texto a buscar"), query("from", "Desde RFC3339"), query("to", "Hasta RFC3339"), query("page", "Página desde 1"), query("page_size", "Cantidad por página, máximo 500"), query("limit", "Alias de page_size"), okData(arr(ref("NotificationDelivery"))))},

		"/tools/snmp-walk":     map[string]any{"post": op("SNMP Walk", "Explora un subárbol SNMP o todo el árbol si se omite el OID", tTool, requestBody(ref("ToolRequest")), okData(freeObj("Resultado SNMP")))},
		"/tools/evaluate-dsl":  map[string]any{"post": op("Evaluar DSL", "Ejecuta una expresión sobre un dispositivo", tTool, requestBody(ref("DslEvalRequest")), okData(obj(map[string]any{"result": str("Resultado"), "type": str("Tipo")})))},
		"/tools/winbox/ticket": map[string]any{"post": op("Preparar Winbox", "Crea ticket de un solo uso", tTool, requestBody(ref("WinboxTicketRequest")), createdData(ref("WinboxTicket")))},
		"/tools/winbox/bridge": map[string]any{"get": op("Descargar puente Winbox", "Instalador PowerShell", tTool, fileResponse("text/plain", "Script"))},
		"/tools/ping":          map[string]any{"post": op("Ping", "ICMP desde el core", tTool, requestBody(ref("ToolRequest")), okData(freeObj("Resultado ping")))},
		"/tools/dns":           map[string]any{"post": op("DNS", "Consulta DNS", tTool, requestBody(ref("ToolRequest")), okData(freeObj("Resultado DNS")))},
		"/tools/tcp":           map[string]any{"post": op("TCP", "Comprueba puerto TCP", tTool, requestBody(ref("ToolRequest")), okData(freeObj("Resultado TCP")))},
		"/tools/http":          map[string]any{"post": op("HTTP", "Comprueba URL HTTP/HTTPS", tTool, requestBody(ref("ToolRequest")), okData(freeObj("Resultado HTTP")))},
		"/tools/traceroute":    map[string]any{"post": op("Traceroute", "Traza ruta hasta el destino", tTool, requestBody(ref("ToolRequest")), okData(freeObj("Resultado traceroute")))},
		"/discovery/scan":      map[string]any{"post": op("Descubrir red", "Barrido ICMP/SNMP/TCP", tTool, requestBody(ref("DiscoveryScanRequest")), okData(arr(ref("DiscoveryHost"))))},
		"/discovery/links":     map[string]any{"post": op("Descubrir enlaces L2", "LLDP/CDP/MNDP/FDB", tTool, requestBody(obj(map[string]any{"map_id": str("Mapa"), "device_ids": arr(str("Dispositivos"))})), okData(freeObj("Enlaces descubiertos")))},
	}
}

func openAPISchemas() map[string]any {
	idObj := obj(map[string]any{"id": str("UUID")}, "id")
	success := obj(map[string]any{"success": boolean(""), "message": str(""), "data": freeObj("Datos")}, "success")
	return map[string]any{
		"ErrorResponse":   obj(map[string]any{"error": str("Mensaje de error"), "success": boolean("")}, "error"),
		"SuccessResponse": success,
		"IdResponse":      idObj,
		"LoginRequest":    obj(map[string]any{"username": str("Usuario"), "password": str("Contraseña")}, "username", "password"),
		"LoginResponse":   obj(map[string]any{"token": str("JWT"), "user": ref("User")}, "token", "user"),
		"User": obj(map[string]any{
			"id": str("UUID"), "username": str("Usuario"), "display_name": str("Nombre visible"), "role": map[string]any{"type": "string", "enum": []string{"admin", "operator", "viewer"}},
			"restrict_maps": boolean(""), "restrict_groups": boolean(""), "restrict_devices": boolean(""), "allowed_probe_types": arr(str("Tipo de sonda")),
			"created_at": datetime(""), "last_login_at": datetime(""),
		}),
		"UserRequest":       obj(map[string]any{"username": str("Usuario"), "password": str("Mínimo 8 caracteres"), "display_name": str(""), "role": str("admin, operator o viewer"), "restrict_maps": boolean(""), "restrict_groups": boolean(""), "restrict_devices": boolean(""), "allowed_probe_types": arr(str(""))}, "username", "password"),
		"UserUpdateRequest": obj(map[string]any{"display_name": str(""), "role": str("admin, operator o viewer"), "password": str("Opcional, mínimo 8"), "restrict_maps": boolean(""), "restrict_groups": boolean(""), "restrict_devices": boolean(""), "allowed_probe_types": arr(str(""))}),
		"UserScopeRequest":  obj(map[string]any{"map_ids": arr(str("UUID")), "group_ids": arr(str("UUID")), "device_ids": arr(str("UUID"))}),
		"DashboardSummary":  obj(map[string]any{"devices": freeObj("Contadores de dispositivos"), "maps": integer(""), "probes": integer(""), "active_outages": integer(""), "active_outages_acknowledged": integer(""), "active_outages_unacknowledged": integer(""), "server_time": datetime("")}),
		"Device": obj(map[string]any{
			"id": str("UUID"), "name": str(""), "primary_ip": str(""), "secondary_ips": arr(str("")), "dns_name": str(""), "device_type": str(""),
			"status": str("up, warning, down, unreachable, acknowledged, disabled o unknown"), "status_reason": str(""), "is_acknowledged": boolean(""),
			"snmp_profile_id": str(""), "snmp_profile_mode": str("inherit, custom o none"), "effective_snmp_profile_id": str(""), "snmp_profile_name": str(""), "agent_id": str(""), "tags": arr(str("")), "custom_fields": freeObj("Campos personalizados"),
			"parent_ids": arr(str("UUID")), "secondary_ips_configured": arr(str("")), "services": arr(ref("DeviceService")), "last_seen_up_at": datetime(""),
		}),
		"DeviceRequest":              obj(map[string]any{"name": str(""), "primary_ip": str("IPv4/CIDR"), "secondary_ips": arr(str("")), "dns_name": str(""), "device_type": str(""), "snmp_profile_id": str(""), "snmp_profile_mode": str("inherit, custom o none"), "agent_id": str(""), "tags": arr(str("")), "notes": str(""), "poll_interval_sec": integer("")}, "name", "primary_ip"),
		"DeviceUpdateRequest":        obj(map[string]any{"name": str(""), "primary_ip": str(""), "secondary_ips": arr(str("")), "dns_name": str(""), "device_type": str(""), "snmp_profile_id": str(""), "snmp_profile_mode": str("inherit, custom o none"), "agent_id": str(""), "tags": arr(str("")), "notes": str(""), "parent_ids": arr(str("")), "is_monitoring_enabled": boolean(""), "poll_interval_sec": integer(""), "poll_down_retries": integer(""), "poll_notifications": integer("-1 heredar, 0 no, 1 sí"), "snmp_system_refresh_sec": integer(""), "snmp_interfaces_refresh_sec": integer(""), "snmp_ips_refresh_sec": integer(""), "snmp_arp_refresh_sec": integer(""), "snmp_routes_refresh_sec": integer("")}),
		"BulkDeviceRequest":          obj(map[string]any{"device_ids": arr(str("UUID")), "action": map[string]any{"type": "string", "enum": []string{"snmp_profile", "tags_add", "tags_remove", "monitoring", "acknowledge", "unacknowledge", "poll_now", "delete"}}, "snmp_profile_id": str(""), "snmp_profile_mode": str("inherit, custom o none"), "tags": arr(str("")), "enabled": boolean(""), "note": str(""), "duration_minutes": integer("")}, "device_ids", "action"),
		"AckRequest":                 obj(map[string]any{"note": str(""), "duration_minutes": integer("")}),
		"MaintenanceRequest":         obj(map[string]any{"minutes": integer(""), "note": str("")}),
		"DeviceService":              obj(map[string]any{"id": str("UUID"), "probe_id": str("UUID"), "probe_name": str(""), "probe_type": str(""), "name": str(""), "status": str(""), "last_value": num(""), "last_value_text": str(""), "last_output_message": str(""), "unit": str(""), "is_text": boolean(""), "last_check_at": datetime(""), "interval_sec": integer(""), "timeout_ms": integer(""), "down_retries": integer(""), "up_retries": integer(""), "is_critical": boolean(""), "affects_device_status": boolean(""), "is_enabled": boolean("")}),
		"DeviceServiceRequest":       obj(map[string]any{"probe_id": str("UUID"), "custom_name": str(""), "interval_sec": integer(""), "timeout_ms": integer(""), "down_retries": integer(""), "up_retries": integer(""), "is_critical": boolean(""), "affects_device_status": boolean(""), "config_overrides": freeObj("Configuración")}, "probe_id"),
		"DeviceServiceUpdateRequest": obj(map[string]any{"custom_name": str(""), "interval_sec": integer(""), "timeout_ms": integer(""), "down_retries": integer(""), "up_retries": integer(""), "is_critical": boolean(""), "affects_device_status": boolean(""), "is_enabled": boolean(""), "config_overrides": freeObj("Configuración")}),
		"DeviceCredential":           obj(map[string]any{"kind": str("winbox, web, ssh, api u other"), "username": str(""), "has_password": boolean(""), "source": str("device, type, routeros o none"), "mode": str("custom, inherit o none"), "host": str("")}),
		"DeviceCredentialRequest":    obj(map[string]any{"username": str(""), "password": str(""), "host": str(""), "port": integer(""), "use_tls": boolean(""), "insecure_tls": boolean(""), "path": str(""), "notes": str(""), "mode": str("custom o none")}),
		"SnmpInfo":                   freeObj("Sistema, interfaces, IPs, ARP y rutas SNMP"),
		"DeviceType":                 obj(map[string]any{"id": str("UUID"), "name": str(""), "label": str(""), "icon": str(""), "shape": str(""), "color": str(""), "description": str(""), "is_builtin": boolean(""), "probe_ids": arr(str("UUID")), "snmp_profile_id": str(""), "snmp_profile_name": str("")}),
		"DeviceTypeRequest":          obj(map[string]any{"name": str(""), "label": str(""), "icon": str(""), "shape": str(""), "color": str(""), "description": str(""), "probe_ids": arr(str("UUID")), "snmp_profile_id": str("")}, "name", "label"),
		"Map":                        obj(map[string]any{"id": str(""), "parent_map_id": str(""), "name": str(""), "slug": str(""), "description": str(""), "background_color": str(""), "background_image": str(""), "background_opacity": num(""), "grid_enabled": boolean(""), "grid_size": integer(""), "snap_to_grid": boolean(""), "default_device_label": str(""), "default_device_shape": str(""), "poll_interval_sec": integer(""), "poll_down_retries": integer(""), "poll_notifications": integer(""), "counts": freeObj("Contadores"), "status": str("")}),
		"MapRequest":                 obj(map[string]any{"name": str(""), "parent_map_id": str(""), "description": str(""), "slug": str(""), "grid_enabled": boolean(""), "grid_size": integer(""), "snap_to_grid": boolean(""), "background_color": str(""), "default_device_label": str(""), "default_device_shape": str(""), "background_image": str(""), "background_opacity": num(""), "poll_interval_sec": integer(""), "poll_down_retries": integer(""), "poll_agent_id": str(""), "poll_notifications": integer("")}, "name"),
		"MapImportRequest":           obj(map[string]any{"format": str("netmonitor-map/v1"), "map": freeObj("Metadatos"), "elements": arr(freeObj("Elementos")), "links": arr(freeObj("Enlaces")), "parent_map_id": str("")}),
		"Canvas":                     obj(map[string]any{"map": ref("Map"), "elements": arr(freeObj("Elemento de canvas")), "links": arr(freeObj("Enlace"))}),
		"MapLayoutRequest":           obj(map[string]any{"nodes": arr(obj(map[string]any{"id": str(""), "pos_x": num(""), "pos_y": num(""), "width": num(""), "height": num(""), "rotation": num(""), "zone_id": str(""), "z_index": integer("")})), "viewport": freeObj("Viewport")}),
		"MapElementRequest":          obj(map[string]any{"element_type": str("device, submap, network, zone o text_label"), "device_id": str(""), "target_submap_id": str(""), "network_cidr": str(""), "pos_x": num(""), "pos_y": num(""), "width": num(""), "height": num(""), "shape": str(""), "icon_name": str(""), "show_icon": boolean(""), "label_template": str(""), "label_position": str(""), "z_index": integer(""), "custom_style": freeObj("")}, "element_type"),
		"MapLinkRequest":             obj(map[string]any{"source_element_id": str(""), "target_element_id": str(""), "source_handle": str(""), "target_handle": str(""), "mastering_type": str("simple o snmp"), "master_device_id": str(""), "snmp_if_index": integer(""), "snmp_if_name": str(""), "link_type": str(""), "max_speed_bps": integer(""), "warning_utilization_pct": num(""), "critical_utilization_pct": num(""), "label_template": str(""), "routing_style": str(""), "color_by_traffic": boolean("")}, "source_element_id", "target_element_id"),
		"Network":                    obj(map[string]any{"id": str(""), "name": str(""), "cidr": str(""), "address_list_id": str(""), "map_id": str(""), "agent_id": str(""), "snmp_profile_id": str(""), "probe_ids": arr(str("")), "interval_sec": integer(""), "mode": str("fast o reliable"), "name_preference": str(""), "auto_create": boolean(""), "is_enabled": boolean(""), "last_status": str(""), "last_error": str(""), "last_scan_at": datetime(""), "next_scan_at": datetime("")}),
		"NetworkRequest":             obj(map[string]any{"name": str(""), "cidr": str(""), "address_list_id": str(""), "map_id": str(""), "agent_id": str(""), "snmp_profile_id": str(""), "probe_ids": arr(str("")), "interval_sec": integer(""), "mode": str("fast o reliable"), "name_preference": str("dns_snmp_ip"), "auto_create": boolean(""), "is_enabled": boolean("")}, "name"),
		"NetworkScanRun":             obj(map[string]any{"id": str(""), "network_id": str(""), "started_at": datetime(""), "finished_at": datetime(""), "status": str(""), "mode": str(""), "agent_id": str(""), "scanned_count": integer(""), "alive_count": integer(""), "created_count": integer(""), "error": str(""), "results": arr(ref("DiscoveryHost"))}),
		"AddressList":                obj(map[string]any{"id": str(""), "name": str(""), "kind": str("allow o block"), "description": str(""), "color": str(""), "entry_count": integer(""), "entries": arr(ref("AddressListEntry"))}),
		"AddressListRequest":         obj(map[string]any{"name": str(""), "kind": str("allow o block"), "description": str(""), "color": str("")}, "name"),
		"AddressListEntry":           obj(map[string]any{"id": str(""), "value": str("IP/CIDR"), "label": str(""), "created_at": datetime("")}),
		"AddressListEntryRequest":    obj(map[string]any{"value": str("IP/CIDR"), "label": str("")}, "value"),
		"Panel":                      obj(map[string]any{"id": str(""), "name": str(""), "description": str(""), "widgets": arr(freeObj("Widget")), "is_shared": boolean(""), "is_noc": boolean(""), "user_id": str(""), "owner": str("")}),
		"PanelRequest":               obj(map[string]any{"name": str(""), "description": str(""), "widgets": arr(freeObj("Widget")), "is_shared": boolean(""), "is_noc": boolean("")}, "name"),
		"Probe":                      obj(map[string]any{"id": str(""), "name": str(""), "probe_type": str("icmp, snmp, tcp, http, dns, udp, ssh, smtp, ftp, function o logic"), "description": str(""), "config": freeObj("Configuración"), "available_expression": str(""), "warning_expression": str(""), "error_expression": str(""), "value_expression": str(""), "unit": str(""), "default_interval_sec": integer(""), "default_timeout_ms": integer(""), "default_down_retries": integer(""), "is_builtin": boolean("")}),
		"ProbeRequest":               obj(map[string]any{"name": str(""), "probe_type": str(""), "description": str(""), "config": freeObj(""), "available_expression": str(""), "warning_expression": str(""), "error_expression": str(""), "value_expression": str(""), "unit": str(""), "default_interval_sec": integer(""), "default_timeout_ms": integer(""), "default_down_retries": integer("")}, "name", "probe_type"),
		"FunctionDef":                obj(map[string]any{"id": str(""), "name": str(""), "description": str(""), "expression_code": str(""), "unit": str(""), "is_builtin": boolean("")}),
		"FunctionRequest":            obj(map[string]any{"name": str(""), "description": str(""), "expression_code": str(""), "unit": str("")}, "name", "expression_code"),
		"SnmpProfile":                obj(map[string]any{"id": str(""), "name": str(""), "version": str("v1, v2c o v3"), "port": integer(""), "timeout_ms": integer(""), "retries": integer(""), "community": str("Solo admin"), "is_default": boolean(""), "v3_username": str(""), "v3_security_level": str(""), "v3_auth_protocol": str(""), "v3_priv_protocol": str(""), "v3_context_name": str(""), "has_auth_pass": boolean(""), "has_priv_pass": boolean(""), "has_community": boolean("")}),
		"SnmpProfileRequest":         obj(map[string]any{"name": str(""), "version": str("v1, v2c o v3"), "port": integer(""), "community": str(""), "v3_username": str(""), "v3_security_level": str(""), "v3_auth_protocol": str(""), "v3_auth_pass": str(""), "v3_priv_protocol": str(""), "v3_priv_pass": str(""), "v3_context_name": str(""), "is_default": boolean("")}, "name"),
		"MibModule":                  obj(map[string]any{"module": str(""), "objects": integer(""), "imported_at": datetime("")}),
		"MibObject":                  obj(map[string]any{"module": str(""), "oid": str(""), "name": str(""), "syntax": str(""), "access": str(""), "description": str("")}),
		"MibImportRequest":           obj(map[string]any{"filename": str(""), "content": str("MIB en texto")}, "content"),
		"MibImportResult":            obj(map[string]any{"module": str(""), "objects": integer(""), "notifications": integer("")}),
		"MibLabelRequest":            obj(map[string]any{"oid": str(""), "name": str(""), "map_id": str(""), "element_id": str("")}, "oid", "name", "map_id", "element_id"),
		"MibNotification":            obj(map[string]any{"module": str(""), "oid": str(""), "name": str(""), "description": str(""), "objects": arr(str(""))}),
		"NotificationChannel":        obj(map[string]any{"id": str(""), "name": str(""), "channel_type": str("telegram, email, webhook, slack, discord, teams, ntfy, syslog, web_audio, pagerduty, opsgenie, sms, agent_action o runbook"), "config": freeObj("Configuración (secretos redactados para no admin)"), "title_template": str(""), "body_template": str(""), "is_enabled": boolean(""), "has_secrets": boolean("")}),
		"NotificationChannelRequest": obj(map[string]any{"name": str(""), "channel_type": str(""), "config": freeObj(""), "title_template": str(""), "body_template": str(""), "is_enabled": boolean("")}, "name", "channel_type"),
		"NotificationDelivery":       obj(map[string]any{"id": integer(""), "at": datetime(""), "channel_id": str(""), "channel_name": str(""), "channel_type": str(""), "event_type": str("down, recovered, warning, acknowledged, flapping, snmp_trap o test"), "device_id": str(""), "device_name": str(""), "title": str(""), "status": str("success, failed o skipped"), "attempts": integer(""), "error": str(""), "duration_ms": integer("")}),
		"AlertRule":                  obj(map[string]any{"id": str(""), "name": str(""), "priority": integer(""), "trigger_transitions": arr(str("")), "channel_ids": arr(str("")), "delay_sec": integer(""), "repeat_interval_sec": integer(""), "max_repeats": integer(""), "active_schedule": freeObj("Horario"), "group_by": str("none, map, tag, submap o zone"), "group_window_sec": integer(""), "filter_device_ids": arr(str("")), "filter_tags": arr(str("")), "filter_map_ids": arr(str("")), "filter_address_list_ids": arr(str("")), "is_enabled": boolean("")}),
		"AlertRuleRequest":           obj(map[string]any{"name": str(""), "priority": integer(""), "trigger_transitions": arr(str("")), "channel_ids": arr(str("")), "delay_sec": integer(""), "repeat_interval_sec": integer(""), "max_repeats": integer(""), "active_schedule": freeObj(""), "group_by": str(""), "group_window_sec": integer(""), "filter_device_ids": arr(str("")), "filter_tags": arr(str("")), "filter_map_ids": arr(str("")), "filter_address_list_ids": arr(str("")), "is_enabled": boolean("")}, "name"),
		"DigestRule":                 obj(map[string]any{"id": str(""), "name": str(""), "interval_sec": integer(""), "channel_ids": arr(str("")), "is_enabled": boolean("")}),
		"DigestRuleRequest":          obj(map[string]any{"name": str(""), "interval_sec": integer(""), "channel_ids": arr(str("")), "is_enabled": boolean("")}, "name"),
		"TrapRule":                   obj(map[string]any{"id": str(""), "name": str(""), "priority": integer(""), "match_oid": str(""), "match_name": str(""), "severity": str(""), "event_type": str(""), "message_template": str(""), "filter_device_ids": arr(str("")), "filter_tags": arr(str("")), "filter_map_ids": arr(str("")), "channel_ids": arr(str("")), "notify": boolean(""), "suppress": boolean(""), "is_enabled": boolean("")}),
		"TrapRuleRequest":            obj(map[string]any{"name": str(""), "priority": integer(""), "match_oid": str(""), "match_name": str(""), "severity": str("info, ok, warning o critical"), "event_type": str(""), "message_template": str(""), "filter_device_ids": arr(str("")), "filter_tags": arr(str("")), "filter_map_ids": arr(str("")), "channel_ids": arr(str("")), "notify": boolean(""), "suppress": boolean(""), "is_enabled": boolean("")}, "name"),
		"TrapSettings":               obj(map[string]any{"community": str(""), "has_community": boolean(""), "requires_restart": boolean("Siempre false: se aplica en caliente")}),
		"TrapTestRequest":            obj(map[string]any{"device_id": str(""), "source_ip": str(""), "trap_oid": str(""), "trap_name": str("")}),
		"TrapEvent":                  obj(map[string]any{"id": integer(""), "at": datetime(""), "source_ip": str(""), "device_id": str(""), "device_name": str(""), "map_id": str(""), "map_name": str(""), "trap_oid": str(""), "trap_name": str(""), "severity": str(""), "event_type": str(""), "message": str(""), "version": str(""), "variables": arr(ref("TrapVarbind")), "suppressed": boolean(""), "root_cause_device_id": str(""), "root_cause": str(""), "matched_rule_id": str(""), "matched_rule": str("")}),
		"TrapVarbind":                obj(map[string]any{"oid": str(""), "name": str(""), "type": str(""), "value": str("")}),
		"Event":                      obj(map[string]any{"id": integer(""), "at": datetime(""), "device_id": str(""), "device_name": str(""), "severity": str(""), "event_type": str(""), "message": str(""), "map_name": str("")}),
		"Outage":                     obj(map[string]any{"id": str(""), "device_id": str(""), "device_name": str(""), "primary_ip": str(""), "severity": str(""), "started_at": datetime(""), "ended_at": datetime(""), "duration_sec": integer(""), "error_message": str(""), "acknowledged": boolean(""), "acknowledged_by": str(""), "map_name": str(""), "map_id": str(""), "root_cause": str(""), "suppressed": boolean(""), "active": boolean("")}),
		"CorrelationResolution":      obj(map[string]any{"root": freeObj("Nodo raíz"), "has_root": boolean(""), "via": str("parents o l2"), "depth": integer(""), "root_cause": str("")}),
		"CorrelationImpact":          obj(map[string]any{"root": freeObj(""), "impacted": arr(freeObj("")), "chain": arr(freeObj("")), "map_ids": arr(str("")), "parent_hops": integer(""), "l2_hops": integer("")}),
		"ReportSummary":              obj(map[string]any{"from": datetime(""), "to": datetime(""), "devices": integer(""), "up": integer(""), "warning": integer(""), "down": integer(""), "unreachable": integer(""), "disabled": integer(""), "unknown": integer(""), "incidents": integer(""), "active_outages": integer(""), "downtime_sec": num(""), "availability_pct": num(""), "mttr_sec": num(""), "maxtime_sec": num(""), "top_down": arr(ref("ReportDevice"))}),
		"ReportDevice":               obj(map[string]any{"device_id": str(""), "device_name": str(""), "primary_ip": str(""), "status": str(""), "device_type": str(""), "tags": arr(str("")), "incidents": integer(""), "downtime_sec": num(""), "availability_pct": num(""), "root_cause_device_id": str(""), "root_cause": str("")}),
		"ReportInterface":            freeObj("Disponibilidad de interfaz"),
		"ReportMonthlyRow":           freeObj("Fila mensual"),
		"ReportClientRow":            obj(map[string]any{"id": str(""), "name": str(""), "description": str(""), "target_pct": num(""), "devices": integer(""), "incidents": integer(""), "downtime_sec": num(""), "availability_pct": num(""), "compliant": boolean("")}),
		"SLAClient":                  obj(map[string]any{"id": str(""), "name": str(""), "description": str(""), "device_ids": arr(str("")), "map_ids": arr(str("")), "tags": arr(str("")), "target_pct": num("")}),
		"SLAClientRequest":           obj(map[string]any{"name": str(""), "description": str(""), "device_ids": arr(str("")), "map_ids": arr(str("")), "tags": arr(str("")), "target_pct": num("")}, "name"),
		"ReportSchedule":             obj(map[string]any{"id": str(""), "name": str(""), "report_type": str("sla, availability o interfaces"), "format": str("pdf o csv"), "frequency": str("daily, weekly or monthly"), "hour_utc": integer(""), "day_of_week": integer(""), "day_of_month": integer(""), "range_days": integer(""), "map_id": str(""), "client_id": str(""), "include_interfaces": boolean(""), "export_external": boolean(""), "is_enabled": boolean(""), "next_run_at": datetime("")}),
		"ReportScheduleRequest":      obj(map[string]any{"name": str(""), "report_type": str(""), "format": str(""), "frequency": str(""), "hour_utc": integer(""), "day_of_week": integer(""), "day_of_month": integer(""), "range_days": integer(""), "map_id": str(""), "client_id": str(""), "include_interfaces": boolean(""), "export_external": boolean(""), "is_enabled": boolean("")}, "name"),
		"ReportRun":                  obj(map[string]any{"id": str(""), "schedule_id": str(""), "report_type": str(""), "format": str(""), "status": str("running, completed o failed"), "period_from": datetime(""), "period_to": datetime(""), "filename": str(""), "path": str(""), "size_bytes": integer(""), "external_url": str(""), "error": str(""), "generated_by": str(""), "created_at": datetime(""), "finished_at": datetime("")}),
		"ReportGenerateRequest":      obj(map[string]any{"type": str("sla, availability o interfaces"), "format": str("pdf o csv"), "from": datetime(""), "to": datetime(""), "map_id": str(""), "client_id": str(""), "include_interfaces": boolean(""), "export_external": boolean("")}),
		"ReportStorage":              obj(map[string]any{"type": str("local o s3"), "path": str("Dentro de REPORT_DIR"), "endpoint": str(""), "region": str(""), "bucket": str(""), "prefix": str(""), "access_key": str(""), "secret_key": str(""), "public_base_url": str(""), "path_style": boolean("")}),
		"ReportStorageResponse":      obj(map[string]any{"config": ref("ReportStorage"), "has_secret": boolean(""), "report_dir": str("Valor de REPORT_DIR")}),
		"LegacySlaReport": obj(map[string]any{
			"from": datetime(""), "to": datetime(""),
			"devices": arr(obj(map[string]any{"device_id": str(""), "device_name": str(""), "incidents": integer(""), "downtime_sec": num(""), "availability_pct": num("")})),
		}),
		"RouterOSInventory":              obj(map[string]any{"devices": arr(freeObj("Equipo RouterOS")), "managed": integer(""), "total": integer("")}),
		"RouterOSRefreshResult":          freeObj("Resultado de sincronización"),
		"RouterOSCredential":             obj(map[string]any{"id": str(""), "name": str(""), "username": str(""), "port": integer(""), "use_tls": boolean(""), "insecure_tls": boolean(""), "description": str(""), "created_at": datetime("")}),
		"RouterOSCredentialRequest":      obj(map[string]any{"name": str(""), "username": str(""), "password": str("Vacío conserva"), "port": integer(""), "use_tls": boolean(""), "insecure_tls": boolean(""), "description": str("")}, "name", "username"),
		"RouterOSAssignRequest":          obj(map[string]any{"device_id": str(""), "credential_id": str(""), "api_port": integer("")}, "device_id"),
		"RouterOSTemplate":               obj(map[string]any{"id": str(""), "name": str(""), "description": str(""), "category": str(""), "content": str("Plantilla Go"), "variables": arr(freeObj("Variable")), "is_builtin": boolean(""), "created_by": str(""), "updated_at": datetime("")}),
		"RouterOSTemplateRequest":        obj(map[string]any{"name": str(""), "description": str(""), "category": str(""), "content": str(""), "variables": arr(freeObj("Variable"))}, "name", "content"),
		"RouterOSTemplatePreviewRequest": obj(map[string]any{"content": str(""), "template_id": str(""), "device_id": str(""), "variables": freeObj("")}),
		"RouterOSJob":                    obj(map[string]any{"id": str(""), "name": str(""), "template_name": str(""), "status": str("pending_approval, approved, running, completed, failed o cancelled"), "requires_approval": boolean(""), "target_device_ids": arr(str("")), "created_by": str(""), "approved_by": str(""), "created_at": datetime(""), "started_at": datetime(""), "finished_at": datetime(""), "stats": freeObj(""), "plan": arr(freeObj("Plan")), "target_rows": arr(freeObj("Resultado por equipo"))}),
		"RouterOSJobRequest":             obj(map[string]any{"name": str(""), "template_id": str(""), "content": str(""), "variables": freeObj(""), "target_device_ids": arr(str("")), "requires_approval": boolean("Debe ser true"), "notes": str("")}, "name", "target_device_ids"),
		"RouterOSJobCreated":             obj(map[string]any{"id": str(""), "status": str("pending_approval"), "plan": arr(freeObj("Plan"))}),
		"DeviceGroup":                    obj(map[string]any{"id": str(""), "name": str(""), "description": str(""), "color": str(""), "device_count": integer(""), "device_ids": arr(str("")), "poll_interval_sec": integer(""), "poll_down_retries": integer(""), "poll_agent_id": str(""), "poll_notifications": integer("")}),
		"DeviceGroupRequest":             obj(map[string]any{"name": str(""), "description": str(""), "color": str(""), "device_ids": arr(str("")), "poll_interval_sec": integer(""), "poll_down_retries": integer(""), "poll_agent_id": str(""), "poll_notifications": integer("")}, "name"),
		"AuditEntry":                     obj(map[string]any{"id": integer(""), "at": datetime(""), "username": str(""), "method": str(""), "path": str(""), "status": integer(""), "resource_type": str(""), "resource_id": str(""), "details": freeObj("")}),
		"ApiKey":                         obj(map[string]any{"id": str(""), "name": str(""), "role": str(""), "is_enabled": boolean(""), "owner_user_id": str(""), "owner_username": str(""), "created_at": datetime(""), "last_used_at": datetime("")}),
		"ApiKeyRequest":                  obj(map[string]any{"name": str(""), "role": str("admin, operator o viewer"), "is_enabled": boolean(""), "owner_user_id": str("")}, "name"),
		"ApiKeyCreated":                  obj(map[string]any{"id": str(""), "token": str("Solo se muestra al crearla")}),
		"Agent":                          obj(map[string]any{"id": str(""), "name": str(""), "version": str(""), "online": boolean(""), "last_seen_at": datetime(""), "max_devices": integer(""), "device_count": integer(""), "is_enabled": boolean("")}),
		"AgentRequest":                   obj(map[string]any{"name": str(""), "max_devices": integer(""), "is_enabled": boolean("")}, "name"),
		"AgentCreated":                   obj(map[string]any{"id": str(""), "token": str("Solo se muestra al crearlo")}),
		"AgentUpdateRequest":             obj(map[string]any{"url": str(""), "sha256": str(""), "signature": str(""), "version": str("")}),
		"AgentRelease":                   obj(map[string]any{"id": str(""), "version": str(""), "url": str(""), "sha256": str(""), "created_at": datetime("")}),
		"AgentReleaseRequest":            obj(map[string]any{"version": str(""), "url": str(""), "sha256": str(""), "signature": str("")}, "version", "url", "sha256"),
		"AgentBatchUpdateRequest":        obj(map[string]any{"agent_ids": arr(str("")), "release_id": str(""), "url": str(""), "sha256": str(""), "signature": str("")}),
		"SnmpRefreshSettings":            obj(map[string]any{"system_sec": integer(""), "interfaces_sec": integer(""), "ips_sec": integer(""), "arp_sec": integer(""), "routes_sec": integer("")}),
		"MaintenanceWindow":              obj(map[string]any{"id": str(""), "name": str(""), "scope_type": str("device, map, tag o address_list"), "scope_id": str(""), "scope_tag": str(""), "starts_at": datetime(""), "ends_at": datetime(""), "reason": str("")}),
		"MaintenanceWindowRequest":       obj(map[string]any{"name": str(""), "scope_type": str(""), "scope_id": str(""), "scope_tag": str(""), "starts_at": datetime(""), "ends_at": datetime(""), "reason": str("")}, "name", "scope_type"),
		"NOCSettings":                    obj(map[string]any{"sound_url": str(""), "popup": boolean(""), "flash": boolean("")}),
		"NotificationSound":              obj(map[string]any{"id": str(""), "name": str(""), "filename": str(""), "url": str(""), "created_by": str(""), "created_at": datetime("")}),
		"MetricCatalogEntry":             obj(map[string]any{"id": str(""), "kind": str("service, device o link"), "label": str(""), "unit": str(""), "device_name": str(""), "probe_type": str("")}),
		"MetricPoint":                    obj(map[string]any{"time": datetime(""), "value": num("")}),
		"MetricCompareResponse":          obj(map[string]any{"series": arr(freeObj("Serie con id, label, unit y points"))}),
		"ToolRequest":                    obj(map[string]any{"host": str("IP o host"), "device_id": str(""), "port": integer(""), "count": integer(""), "timeout_ms": integer(""), "url": str(""), "path": str(""), "send": str(""), "expect_regex": str("")}),
		"DslEvalRequest":                 obj(map[string]any{"device_id": str(""), "expression": str(""), "type": str("")}, "device_id", "expression"),
		"DiscoveryScanRequest":           obj(map[string]any{"cidr": str("Uno o varios CIDR IPv4"), "snmp_profile_id": str(""), "snmp_profile_ids": arr(str(""))}, "cidr"),
		"DiscoveryHost":                  obj(map[string]any{"ip": str(""), "alive": boolean(""), "name": str(""), "name_source": str(""), "sys_descr": str(""), "sys_object_id": str(""), "latency_ms": num(""), "existing_device_id": str(""), "existing_device_name": str(""), "existing_device_ip": str(""), "ip_mismatch": boolean(""), "method": str("icmp, snmp o tcp"), "snmp_profile_id": str(""), "tcp_port": integer("")}),
		"WinboxTicketRequest":            obj(map[string]any{"device_id": str("")}, "device_id"),
		"WinboxTicket":                   obj(map[string]any{"ticket": str(""), "expires_at": datetime(""), "host": str(""), "username": str(""), "password": str("")}),
		"WinboxRedeemRequest":            obj(map[string]any{"ticket": str("")}, "ticket"),
	}
}
