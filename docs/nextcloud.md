# Publicación en Nextcloud

Guía de operación del segundo canal de publicación: qué publica CorreduCloud en Nextcloud, cómo se configura, cómo se lanza y cómo se comprueba. El detalle interno de cada pieza está en [publicador.md](publicador.md). Las decisiones de diseño están en los ADR [0003](adr/0003-publicacion-nextcloud.md), [0004](adr/0004-version-markdown-puro.md) y [0005](adr/0005-agenda-carddav.md). El despliegue de un Nextcloud propio está en [deploy/nextcloud/](../deploy/nextcloud/README.md).

## Canales

Obsidian sigue siendo la interfaz completa. Nextcloud da acceso desde el navegador o el móvil a quien no usa Obsidian. Hay tres canales independientes:

| Canal | Qué publica | Dónde, en Nextcloud | Protocolo | Necesita |
|---|---|---|---|---|
| `obsidian` | El vault tal cual: notas con propiedades, wikilinks, paneles `.base` y adjuntos | Carpeta `NEXTCLOUD_DIR` (por defecto `eiac`) de los ficheros del usuario de servicio | WebDAV (`/remote.php/dav/files/<usuario>/`) | `VAULT_DIR` |
| `markdown` | Versión en **Markdown puro** del vault (ver más abajo) | Carpeta `NEXTCLOUD_MD_DIR` (por defecto `markEiac`), raíz de la app Markdown Wiki | WebDAV | `VAULT_DIR`, `MARKDOWN_DIR` |
| `contactos` | **Agenda de contactos**: una tarjeta vCard por persona que interviene en alguna póliza, agrupadas por tomador | Libreta `NEXTCLOUD_CONTACTOS_LIBRETA` (por defecto `correducloud`, que se muestra como «Clientes CorreduCloud») | CardDAV (`/remote.php/dav/addressbooks/users/<usuario>/`) | `DB_DSN` |

La versión Markdown puro no lleva propiedades, etiquetas, wikilinks ni callouts. Los enlaces son relativos y los paneles van como tablas.

Todos los canales siguen el mismo principio: **solo suben lo que cambió** y **solo borran lo suyo**.

- **`obsidian` y `markdown`:**
  - comparan el SHA-1 que Nextcloud guarda de cada fichero;
  - borran del destino lo que ya no existe en el origen, pero nunca nada fuera de su carpeta.
- **`contactos`:**
  - compara la huella `X-CORREDUCLOUD-SHA` de cada tarjeta;
  - solo toca tarjetas con UID `correducloud-…`, así que las tarjetas que cree el usuario en la libreta se conservan.

### Qué ve cada usuario en Nextcloud

- **App Markdown Wiki** (raíz `markEiac`): portada con los paneles (también el de Compañías) e índices de clientes e informes de ingesta. Las fichas de cliente y las notas de póliza, recibo, siniestro y compañía se navegan con enlaces. Los paneles (Vencimientos, Recibos pendientes, Compañías, DGSFP por ejercicio…) son tablas con sus datos.
- **App Archivos:** las carpetas `eiac` y `markEiac`, con los adjuntos (PDF de partes, documentación).
- **App Contactos:**
  - la libreta «Clientes CorreduCloud», con un grupo «Tomador <documento> - <nombre>» por cada tomador;
  - cada grupo reúne al tomador (contacto principal) con los asegurados, conductores y beneficiarios de sus pólizas;
  - cada tarjeta lleva todos los teléfonos, emails y domicilios de la persona, con los principales marcados como preferidos, más una nota con sus pólizas y roles.

  Cualquier cliente CardDAV (DAVx⁵ en Android, Contactos de iOS/macOS, Thunderbird) puede suscribirse a la libreta.

## Configuración

Las variables van en el `.env` de CorreduCloud (plantilla en [.env.example](../.env.example)):

| Variable | Por defecto | Uso |
|---|---|---|
| `NEXTCLOUD_URL` | — | Raíz de Nextcloud (`https://nube.example.com`). Sin ella no se publica nada en Nextcloud. Sin credenciales en la URL. |
| `NEXTCLOUD_USER` | — | Usuario de servicio, sin privilegios de administración. |
| `NEXTCLOUD_PASSWORD` | — | **Contraseña de aplicación** del usuario de servicio (no la de inicio de sesión). |
| `NEXTCLOUD_DIR` | `eiac` | Carpeta del canal `obsidian`. |
| `MARKDOWN_DIR` | — | Directorio local donde se genera la versión Markdown, fuera de `VAULT_DIR`. Con él, el `worker` y `publish-nextcloud` sin `-canal` generan la versión Markdown aunque no se replique (también sin `NEXTCLOUD_URL`, en el worker); `export-markdown` la genera siempre. `-canal obsidian` no la genera. |
| `NEXTCLOUD_MD_DIR` | `markEiac` | Carpeta del canal `markdown`. No puede solaparse con `NEXTCLOUD_DIR`. |
| `NEXTCLOUD_CONTACTOS_LIBRETA` | `correducloud` | URI de la libreta del canal `contactos`. Definirla añade el canal a los canales por defecto (con `DB_DSN`). El canal también se activa con `NEXTCLOUD_CANALES=contactos` o `-canal contactos`, y entonces usa este valor por defecto. |
| `NEXTCLOUD_CONTACTOS_GRUPO` | — | Grupo de Nextcloud con el que se comparte la libreta **de solo lectura**. Vacío: no se comparte. |
| `NEXTCLOUD_CANALES` | ver abajo | Canales que se publican, separados por comas: `obsidian`, `markdown`, `contactos`. |

Si `NEXTCLOUD_CANALES` está vacía se publican:

- `obsidian`;
- `markdown`, si hay `MARKDOWN_DIR`;
- `contactos`, si hay `DB_DSN` y está definida `NEXTCLOUD_CONTACTOS_LIBRETA`.

La agenda publica datos personales, así que nunca se activa solo por tener base de datos.

Ejemplo completo:

```bash
NEXTCLOUD_URL=https://nube.example.com
NEXTCLOUD_USER=correducloud
NEXTCLOUD_PASSWORD=<contraseña de aplicación>
NEXTCLOUD_DIR=eiac
MARKDOWN_DIR=/data/markdown
NEXTCLOUD_MD_DIR=markEiac
NEXTCLOUD_CONTACTOS_LIBRETA=correducloud
NEXTCLOUD_CONTACTOS_GRUPO=correduria
```

## Cómo se publica

### Con el worker (operación normal)

Con `NEXTCLOUD_URL` definida, `correducloud worker` publica en Nextcloud **al arrancar** y **tras cada pasada que publicó algo en el vault**, cuando la outbox queda vacía.

- Genera la versión Markdown y replica los canales `obsidian` y `markdown`.
- Sincroniza el canal `contactos`.
- Si falla, reintenta al cabo de 1 minuto y dobla la espera con cada fallo seguido, hasta un máximo de 30 minutos.
- Con `-una-vez` publica al final, aunque haya habido eventos fallidos.

Usa **un solo proceso de publicación**: el `worker` o `publish-nextcloud -vigilar`, nunca los dos a la vez.

### A demanda

```bash
correducloud publish-nextcloud                   # todos los canales configurados, una vez
correducloud publish-nextcloud -canal obsidian   # solo el vault
correducloud publish-nextcloud -canal markdown   # genera y replica la versión Markdown
correducloud publish-nextcloud -canal contactos  # solo la agenda CardDAV
correducloud publish-nextcloud -vigilar          # repite cada -intervalo (5m por defecto)
correducloud publish-nextcloud -forzar           # ver «Salvaguardas»
correducloud export-markdown                     # solo genera MARKDOWN_DIR, sin Nextcloud
make publish-nextcloud                           # igual que el primero, con el .env cargado
```

`-canal contactos` exige `DB_DSN`. `publish-nextcloud` solo abre la base de datos si el canal `contactos` va a publicarse, así que las réplicas de ficheros no dependen de ella.

### Primer volcado contra un Nextcloud local

Para probar contra una instancia local (por ejemplo, la de [deploy/nextcloud/](../deploy/nextcloud/README.md) o cualquier Nextcloud en `http://localhost:<puerto>`):

```bash
export VAULT_DIR=… MARKDOWN_DIR=… DB_DSN=…
export NEXTCLOUD_URL=http://localhost:8080 NEXTCLOUD_USER=correducloud NEXTCLOUD_PASSWORD=…
export NEXTCLOUD_MD_DIR=MarkdownEIAC                  # carpeta de destino de la versión Markdown
correducloud publish-nextcloud -canal markdown
NEXTCLOUD_CONTACTOS_LIBRETA=correducloud correducloud publish-nextcloud -canal contactos
```

Con `http`, CorreduCloud avisa de que la contraseña viaja sin cifrar salvo si el host es local. Cuentan como locales: `localhost`, las IP de loopback y privadas (por ejemplo `192.168.x.x`) y los nombres sin punto (por ejemplo, un contenedor `nextcloud` de la misma red de Docker).

## Salvaguardas

| Situación | Qué hace | Cómo forzar |
|---|---|---|
| Directorio de origen sin su marca (`.obsidian/` en el canal `obsidian`, `.correducloud-markdown` en el canal `markdown`) o sin ficheros | No replica ese canal (`ErrNoEsVault`, `ErrVaultVacio`) | Corrige `VAULT_DIR` o `MARKDOWN_DIR` (o ejecuta `export-markdown`) |
| `MARKDOWN_DIR` con ficheros ajenos (sin la marca `.correducloud-markdown`) o dentro del vault | No genera ni replica el canal `markdown` | Usa un directorio vacío |
| La réplica borraría más de la mitad de los ficheros remotos (y más de 20) | Se detiene sin tocar nada (`ErrBorradoMasivo`) | `-forzar` |
| Regenerar `MARKDOWN_DIR` borraría más de la mitad de sus ficheros (y más de 20) | No genera ni replica el canal `markdown` (`ErrBorradoMasivo`) | `-forzar` |
| La agenda no tiene personas pero la libreta tiene tarjetas propias | No borra nada (`ErrAgendaVacia`) | `-forzar` |
| La sincronización borraría más de la mitad de las tarjetas propias (y al menos 5) | Se detiene (`ErrBorradoMasivoContactos`) | `-forzar`, que además vuelve a subir todas las tarjetas |
| `NEXTCLOUD_DIR` y `NEXTCLOUD_MD_DIR` solapadas | Error de configuración | Usa carpetas distintas |
| Un fichero o tarjeta falla | Sigue con el resto y devuelve el error agregado | — |

Además, el cliente WebDAV/CardDAV hace estas comprobaciones:

- valida cada ruta y cada `href` que devuelve el servidor;
- no sigue redirecciones: una redirección se informa como error, con su destino;
- nunca escribe la contraseña en logs ni errores.

## Comprobar el resultado

En los logs, cada canal deja una línea de resumen:

```text
"msg":"versión Markdown generada" … "notas":520,"escritos":6,"iguales":515,"enlaces":9100,"sin_resolver":0
"msg":"réplica en Nextcloud","canal":"markdown" … "ficheros":521,"subidos":6,"iguales":515,"borrados":0,"fallidos":0
"msg":"agenda de contactos en Nextcloud" … "personas":44,"subidas":0,"iguales":44,"borradas":0,"fallidas":0
```

Una segunda pasada sin cambios debe dar `subidos: 0` y `subidas: 0`. Desde la línea de comandos:

```bash
# Entradas del primer nivel del canal markdown (el recuento incluye la propia carpeta: resta 1)
curl -s -u "$NEXTCLOUD_USER:$NEXTCLOUD_PASSWORD" -X PROPFIND -H 'Depth: 1' \
  "$NEXTCLOUD_URL/remote.php/dav/files/$NEXTCLOUD_USER/markEiac/" | grep -c '<d:response>'
# Tarjeta de un cliente (UID correducloud-<uuid del cliente>)
curl -s -u "$NEXTCLOUD_USER:$NEXTCLOUD_PASSWORD" \
  "$NEXTCLOUD_URL/remote.php/dav/addressbooks/users/$NEXTCLOUD_USER/correducloud/correducloud-<uuid>.vcf"
# Con quién está compartida la libreta
curl -s -u "$NEXTCLOUD_USER:$NEXTCLOUD_PASSWORD" -X PROPFIND -H 'Depth: 0' -H 'Content-Type: application/xml' \
  --data '<d:propfind xmlns:d="DAV:" xmlns:oc="http://owncloud.org/ns"><d:prop><oc:invite/></d:prop></d:propfind>' \
  "$NEXTCLOUD_URL/remote.php/dav/addressbooks/users/$NEXTCLOUD_USER/correducloud/"
```

## Problemas frecuentes

| Síntoma | Causa | Solución |
|---|---|---|
| `401 Unauthorized` y «revisa NEXTCLOUD_USER y NEXTCLOUD_PASSWORD» | Credenciales incorrectas, o 2FA activo con la contraseña de inicio de sesión | Crea una contraseña de aplicación (*Configuración personal › Seguridad*) |
| `redirige a https://…: corrige NEXTCLOUD_URL` | La URL es `http` y Nextcloud redirige a `https`, o falta o sobra un prefijo | Usa la URL final, sin `/index.php` |
| `415 Unsupported Media Type: No connection to anti virus` en cada `PUT` | La app antivirus de Nextcloud (ClamAV) no responde y bloquea las subidas de ficheros. CardDAV no se ve afectado. | Arranca o repara el antivirus y relanza `publish-nextcloud`: la réplica solo sube lo que falta |
| `la réplica borraría más de la mitad…` | Vault o `MARKDOWN_DIR` equivocado, o un cambio masivo legítimo (por ejemplo, una regeneración completa) | Revisa la configuración; si el cambio es legítimo, `-forzar` |
| La libreta no aparece en la app Contactos | La app Contactos no está instalada (CardDAV funciona igual sin ella) | `occ app:install contacts`, o usa un cliente CardDAV |
| `canal contactos: falta DB_DSN` | Se pidió el canal sin base de datos | Define `DB_DSN`, o quita `contactos` de `NEXTCLOUD_CANALES` |
| Los grupos de un tomador cambian de nombre | El nombre del tomador cambió: los grupos se derivan de él | Normal: la siguiente sincronización actualiza las tarjetas |

## Seguridad

- El usuario de servicio solo escribe en sus carpetas (`eiac`, `markEiac`) y en su libreta. Compártelas **en solo lectura** y solo con el grupo autorizado: el vault contiene datos de salud y la agenda contiene datos personales (documento, teléfonos, emails y pólizas).
- Fuera del entorno local, usa siempre `https`.
- Con `NEXTCLOUD_CONTACTOS_GRUPO` definida, la compartición de la libreta se reafirma en cada sincronización: si solo se retira en Nextcloud, la siguiente sincronización la vuelve a crear. Para dejar de compartirla hay que hacer las dos cosas: quitar la variable, que solo deja de reafirmarla y **no revoca** lo ya compartido, y retirar la compartición en Nextcloud (app Contactos › libreta › Compartir).
- Las carpetas y la libreta se pueden reconstruir en cualquier momento desde el vault y la base de datos (`publish-nextcloud -forzar`). No hace falta incluirlas en las copias de seguridad.
