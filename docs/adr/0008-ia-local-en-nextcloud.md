# ADR 0008 · Distribuir la wiki de la IA local por Nextcloud

- **Estado:** aceptada e implementada (canal `ia_local` de `NEXTCLOUD_CANALES`, `publish-nextcloud -canal ia_local`, worker)
- **Fecha:** 2026-12-23
- **Modifica a:** [ADR 0006](0006-wiki-ia-local.md), punto 1 de la decisión («no se replica en Nextcloud») y la consecuencia «sin sincronizar con nubes»
- **Afecta a:** configuración (`NEXTCLOUD_CANALES`, `NEXTCLOUD_IA_DIR`), despliegue (`CORREDU_NC_IA_DIR`, `CORREDU_NC_IA_GROUP`, volumen `corredu-ia`), guías [ia-local.md](../ia-local.md) y [nextcloud.md](../nextcloud.md)

## Contexto

El ADR 0006 genera la wiki de la cartera para una IA local en una carpeta del servidor (`IA_LOCAL_DIR`). Para que la IA la lea, la wiki tiene que estar en el equipo donde se ejecuta. Ese equipo no suele ser el servidor del motor: es un puesto con GPU o un portátil de la correduría. Con el ADR 0006 había que copiarla a mano (`rsync`, unidad compartida), sin control de acceso ni de versiones.

La correduría ya tiene un Nextcloud **propio** (el del compose del MVP, [ADR 0007](0007-contenedores-y-ci.md)). Allí se publican el vault y su versión Markdown, que contienen más datos personales que la wiki minimizada. El cliente de escritorio de Nextcloud sincroniza una carpeta en el equipo y baja solo lo que cambia.

## Decisión

1. **Nuevo valor `ia_local` en `NEXTCLOUD_CANALES`.** Con `IA_LOCAL_DIR`, la wiki se sigue generando siempre (worker, `export-ia`). Además se replica por WebDAV en la carpeta `NEXTCLOUD_IA_DIR` (por defecto `ia-local`) del usuario de servicio **si y solo si** `ia_local` está en `NEXTCLOUD_CANALES` o se pide `publish-nextcloud -canal ia_local`. No es un canal por defecto: con `NEXTCLOUD_CANALES` vacía no se replica. Con `NEXTCLOUD_IA_DIR` definida y vacía (`CORREDU_NC_IA_DIR=`, que también desactiva la carpeta en el *hook*), pedir el canal es un error de configuración: nunca se replica a una carpeta sin la compartición restringida.
2. **Mismo replicador que los demás canales** (`app.Replicador`, ADR 0003): sube solo lo que cambia (SHA-1), borra lo que sobra, exige la marca `.correducloud-ia` en `IA_LOCAL_DIR` y se detiene ante un borrado masivo salvo con `-forzar`. Si la generación falla, o la cartera está vacía, no se replica, para no subir una wiki a medias ni vaciar la remota.
3. **Carpetas sin solaparse:** `NEXTCLOUD_IA_DIR` no puede ser `NEXTCLOUD_DIR` ni `NEXTCLOUD_MD_DIR`, ni estar dentro de ellas ni contenerlas (lo comprueban el motor y el *hook* de Nextcloud).
4. **Acceso restringido a un grupo propio.** El *hook* crea la carpeta y un grupo vacío `CORREDU_NC_IA_GROUP` (por defecto `correduria-ia`). `nc-setup` comparte la carpeta **en solo lectura solo con ese grupo**, no con el de lectores del vault. El administrador añade a sabiendas el usuario de Nextcloud del equipo de la IA, que sincroniza la carpeta con el cliente de escritorio. El *hook* y `nc-setup` se niegan a arrancar si ese grupo es el de lectores (`CORREDU_NC_GROUP`). `nc-setup` no retira comparticiones creadas a mano con otros grupos: hay que revisarlas.
5. **En el compose del MVP** el worker genera la wiki en el volumen `corredu-ia` (`IA_LOCAL_DIR=/data/ia`) y la replica (`NEXTCLOUD_CANALES=obsidian,markdown,ia_local`). Quitar `ia_local` de la lista la deja solo generada.

```
BD ──ExportadorIA──► IA_LOCAL_DIR ──Replicador──► Nextcloud /ia-local ──(cliente de escritorio)──► equipo de la IA
                     (.correducloud-ia)           compartida en solo lectura con correduria-ia
```

## Consecuencias

**Positivas**

- La wiki llega al equipo de la IA sin copias manuales, y solo con lo que cambia: el cliente de escritorio baja los ficheros nuevos o modificados.
- El acceso se gestiona en Nextcloud: grupo propio, solo lectura, registro de actividad, y se puede revocar quitando al usuario del grupo.
- Un equipo de IA nuevo se prepara instalando el cliente de escritorio, sin acceso al servidor del motor.

**Negativas y riesgos**

| Riesgo | Mitigación |
|---|---|
| La wiki contiene datos personales (minimizados, ADR 0006), y ahora hay copias en Nextcloud y en el equipo de la IA | Solo en el Nextcloud **propio** de la correduría, nunca en nubes de terceros. Canal opcional, no incluido por defecto en `NEXTCLOUD_CANALES`, con un grupo propio que nace vacío. El equipo de la IA debe tener el disco cifrado. El tratamiento va al registro de actividades. |
| El cliente de escritorio crea los ficheros con los permisos de su usuario, no `0600` | Sincroniza en una carpeta del usuario que ejecuta la IA, en un disco cifrado y sin compartir con otros usuarios del equipo. |
| Un miembro del grupo con permisos de más podría editar la wiki | Se comparte con permiso 1 (solo lectura). Y aunque alguien la editase, la siguiente réplica deja la carpeta igual que `IA_LOCAL_DIR`. |
| Las versiones y la papelera de Nextcloud guardan copias antiguas | `NC_RETENCION` limita su retención en toda la instancia (ya lo hacía para los demás canales). |
| Las instalaciones que ya tienen `deploy/.env` conservan `NEXTCLOUD_CANALES=obsidian,markdown` | Hay que añadir `ia_local` a mano. Se documenta en [despliegue.md](../despliegue.md#actualizar-una-instalación). |
