-- Destino de la publicación: vault de Obsidian en lugar de Nextcloud (ADR 0002).
--
-- * Las rutas de carpeta y de documento pasan a ser rutas relativas a la raíz
--   del vault (vault_carpeta, vault_path).
-- * Desaparecen los identificadores propios de Nextcloud: fileid, id de etiqueta
--   colaborativa, UID de vCard y UID de evento CalDAV.
-- * Las etiquetas pasan al formato de Obsidian (etiquetas anidadas con "/";
--   Obsidian no admite ":" ni espacios): compañia:MAPFRE -> compania/MAPFRE.
-- * El canal de comunicación TALK (Nextcloud Talk) pasa a ser CHAT.
BEGIN;

-- Autor de las filas de auditoría que generen los UPDATE de esta migración.
SELECT set_config('correducloud.autor', 'migracion:000008_obsidian_vault', true);

-- Catálogos ------------------------------------------------------------------

ALTER TABLE compania RENAME COLUMN etiqueta_nc TO etiqueta;
UPDATE compania SET etiqueta = replace(replace(etiqueta, 'compañia:', 'compania/'), ':', '/');

ALTER TABLE ramo RENAME COLUMN etiqueta_nc TO etiqueta;
UPDATE ramo SET etiqueta = replace(etiqueta, ':', '/');

ALTER TABLE etiqueta DROP COLUMN nc_tag_id;
UPDATE etiqueta SET nombre = replace(replace(nombre, 'compañia:', 'compania/'), ':', '/');
ALTER TABLE etiqueta ADD CONSTRAINT etiqueta_nombre_ck
    CHECK (nombre !~ '[[:space:]:#,]');

-- Cliente, póliza y siniestro: carpeta dentro del vault ------------------------

ALTER TABLE cliente RENAME COLUMN nc_carpeta_path TO vault_carpeta;
ALTER TABLE cliente RENAME CONSTRAINT cliente_nc_carpeta_path_uk TO cliente_vault_carpeta_uk;
ALTER TABLE cliente DROP COLUMN nc_contacto_uid;

ALTER TABLE poliza RENAME COLUMN nc_carpeta_path TO vault_carpeta;
ALTER TABLE poliza RENAME CONSTRAINT poliza_nc_carpeta_path_uk TO poliza_vault_carpeta_uk;

ALTER TABLE siniestro RENAME COLUMN nc_carpeta_path TO vault_carpeta;
ALTER TABLE siniestro RENAME CONSTRAINT siniestro_nc_carpeta_path_uk TO siniestro_vault_carpeta_uk;

-- Recibo: sin evento de calendario CalDAV ---------------------------------------

ALTER TABLE recibo DROP COLUMN nc_evento_uid;

-- Documento: la ruta en el vault es la clave -----------------------------------

ALTER TABLE documento DROP COLUMN nc_file_id;
ALTER TABLE documento RENAME COLUMN nc_path TO vault_path;
ALTER TABLE documento ADD CONSTRAINT documento_vault_path_uk UNIQUE (vault_path);

-- Comunicación ----------------------------------------------------------------

ALTER TABLE comunicacion RENAME COLUMN nc_referencia TO referencia;
ALTER TABLE comunicacion DROP CONSTRAINT comunicacion_canal_ck;
UPDATE comunicacion SET canal = 'CHAT' WHERE canal = 'TALK';
ALTER TABLE comunicacion ADD CONSTRAINT comunicacion_canal_ck
    CHECK (canal IN ('EMAIL', 'TELEFONO', 'CHAT', 'CARTA'));

COMMIT;
