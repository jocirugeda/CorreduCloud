# Guía Técnica: Métodos de Integración y Polling de Ficheros en CIMA (TIREA)

La documentación técnica detallada (WSDL, especificaciones OpenAPI/Swagger, rutas de *endpoints* y credenciales) de **CIMA (TIREA)** se encuentra alojada bajo acceso restringido en el portal de **Homologación CIMA (`homologacioncima.tirea.es`)** y en el portal de soporte de TIREA, previa adhesión y firma de acuerdos como corredor con software propio o proveedor tecnológico.

De acuerdo con la arquitectura funcional de CIMA/TIREA y los manuales de integración de ERPs homologados, a continuación se detalla el funcionamiento del **polling (sondeo) y descarga** de ficheros EIAC en la plataforma con persistencia en almacenamiento local.

## 1. Modelo de Integración: Web Service Estándar de Descarga Directa

CIMA unifica la comunicación con todas las aseguradoras mediante un **Web Service estándar** (basado en servicios SOAP/REST sobre HTTPS con autenticación mediante certificado digital / credenciales de entidad). El software del mediador no consulta a cada aseguradora individualmente, sino únicamente al *hub* central de TIREA/CIMA.

### Ciclo Transaccional de Polling (3 Fases)

```
+-------------------+       1. Consulta Pendientes        +--------------------+
|                   | ----------------------------------> |                    |
|   Worker / Cron   | <---------------------------------- |   Plataforma CIMA  |
|   (Software ERP)  |    Lista de Metadatos (id_fichero)  |      (TIREA)       |
|                   |                                     |                    |
|                   |       2. Descarga de Fichero        |                    |
|                   | ----------------------------------> |                    |
|                   | <---------------------------------- |                    |
|                   |      Contenido EIAC (.zip/Base64)   |                    |
+---------+---------+                                     +--------------------+
          |                                                         ^
          | (Escritura atómica en disco local)                      |
          v                                                         |
+-------------------+       3. Confirmación / Acuse                 |
|  Carpeta Local    | ----------------------------------------------+
| (/var/cima/inbox) |      Marca estado como DESCARGADO
+-------------------+

```

#### Fase 1: Consulta de Disponibilidad (Listado de Pendientes)

* El demonio (*worker* o *cron*) realiza una petición periódica de consulta filtrando por estado (`PENDIENTE` / `DISPONIBLE`), código de mediador (clave DGSFP) y, opcionalmente, entidad aseguradora o tipo de movimiento EIAC (pólizas, recibos, siniestros, liquidaciones).

* La API devuelve un manifiesto o lista de metadatos con los identificadores únicos de los lotes/ficheros pendientes (`id_fichero`, aseguradora origen, versión EIAC, fecha de puesta a disposición y tamaño).

#### Fase 2: Recuperación del Fichero (Descarga)

* Por cada identificador obtenido en la lista, el cliente invoca la operación de descarga enviando el `id_fichero`.

* El servicio devuelve el contenido del fichero EIAC (habitualmente comprimido en `.zip` o codificado en Base64/MTOM dentro de la respuesta, o mediante una URL temporal firmada según la versión del servicio).

#### Fase 3: Confirmación de Recepción (Acuse / Cambio de Estado)

* Una vez que el sistema ha guardado el fichero en el directorio local configurado (por ejemplo, `/var/cima/inbox/` o `C:\CIMA\Inbox\`) y verificado su escritura completa en disco (`fsync`), debe invocar una operación de **confirmación o acuse de recibo** pasando el `id_fichero`.

* Este paso marca el fichero como `DESCARGADO` en CIMA para evitar su reprocesamiento en el siguiente ciclo de *polling*.

* *Nota:* Se recomienda escribir primero en un archivo temporal (ej. `.tmp`) y renombrarlo al directorio definitivo una vez completada la descarga, asegurando que procesos posteriores no lean ficheros a medio escribir. Si un fichero presenta errores de formato durante la ingesta, CIMA dispone de flujos de notificación y consulta de "ficheros no procesados".

## 2. Familia de APIs en la Plataforma CIMA

Dentro del ecosistema técnico de CIMA (TIREA), las interfaces se dividen según el proceso de negocio:

| Familia de API / Servicio | Modalidad | Propósito Principal | 
| ----- | ----- | ----- | 
| **WS de Descarga de Ficheros EIAC** | Asíncrono (*Batch / Polling*) | Servicio principal para el *polling* e intercambio masivo de movimientos de cartera (pólizas, suplementos, recibos, liquidaciones y siniestros). | 
| **API de Bidireccionalidad de Recibos** | Asíncrono / Síncrono | Servicios habilitados para que el ERP envíe de vuelta a la aseguradora estados de gestión de cobro, devoluciones o liquidaciones de recibos. | 
| **API de Póliza Digital (CIMA Conectividad)** | Síncrono (*Tiempo Real*) | Operaciones online de tarificación, emisión, consulta puntual de póliza o siniestro e integración con proveedores de firma electrónica. | 

## 3. Pasos para Obtener los Contratos Técnicos (WSDL / OpenAPI)

Para obtener los contratos exactos (esquemas, URLs de entorno y diccionarios de datos) de las operaciones de búsqueda y descarga:

1. **Solicitar acceso al entorno de Homologación:** Tramitar la adhesión en [cimaseg.es](https://cimaseg.es/) indicando la modalidad **"Corredor con software propio"** o **"Proveedor de software"**.

2. **Acceso a `homologacioncima.tirea.es`:** TIREA proporcionará credenciales para acceder al repositorio documental privado donde se descargan:

   * Los ficheros **WSDL / XSD** o especificaciones **OpenAPI** del Web Service de descarga.

   * Los manuales de códigos de retorno y gestión de errores de ficheros no procesados.

   * Los certificados y parámetros de conexión para el entorno de **Preproducción (Homologación)**.

3. **Configuración de Credenciales de Aseguradoras:** Antes de iniciar el *polling* en producción, el corredor debe registrar en el portal web de CIMA sus claves de acceso por cada compañía aseguradora para que TIREA recolecte y encole los ficheros en su buzón.