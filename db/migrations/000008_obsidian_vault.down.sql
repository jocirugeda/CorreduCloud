-- Revierte 000008. Los identificadores de Nextcloud eliminados (fileid, id de
-- etiqueta, UID de vCard y de evento) vuelven como columnas vacías.
BEGIN;

SELECT set_config('correducloud.autor', 'migracion:000008_obsidian_vault (down)', true);

ALTER TABLE comunicacion DROP CONSTRAINT comunicacion_canal_ck;
UPDATE comunicacion SET canal = 'TALK' WHERE canal = 'CHAT';
ALTER TABLE comunicacion ADD CONSTRAINT comunicacion_canal_ck
    CHECK (canal IN ('EMAIL', 'TELEFONO', 'TALK', 'CARTA'));
ALTER TABLE comunicacion RENAME COLUMN referencia TO nc_referencia;

ALTER TABLE documento DROP CONSTRAINT documento_vault_path_uk;
ALTER TABLE documento RENAME COLUMN vault_path TO nc_path;
ALTER TABLE documento ADD COLUMN nc_file_id VARCHAR(50);
ALTER TABLE documento ADD CONSTRAINT documento_nc_file_id_uk UNIQUE (nc_file_id);

ALTER TABLE recibo ADD COLUMN nc_evento_uid VARCHAR(255);

ALTER TABLE siniestro RENAME CONSTRAINT siniestro_vault_carpeta_uk TO siniestro_nc_carpeta_path_uk;
ALTER TABLE siniestro RENAME COLUMN vault_carpeta TO nc_carpeta_path;

ALTER TABLE poliza RENAME CONSTRAINT poliza_vault_carpeta_uk TO poliza_nc_carpeta_path_uk;
ALTER TABLE poliza RENAME COLUMN vault_carpeta TO nc_carpeta_path;

ALTER TABLE cliente ADD COLUMN nc_contacto_uid VARCHAR(255);
ALTER TABLE cliente ADD CONSTRAINT cliente_nc_contacto_uid_uk UNIQUE (nc_contacto_uid);
ALTER TABLE cliente RENAME CONSTRAINT cliente_vault_carpeta_uk TO cliente_nc_carpeta_path_uk;
ALTER TABLE cliente RENAME COLUMN vault_carpeta TO nc_carpeta_path;

ALTER TABLE etiqueta DROP CONSTRAINT etiqueta_nombre_ck;
UPDATE etiqueta SET nombre = replace(replace(nombre, 'compania/', 'compañia:'), '/', ':');
ALTER TABLE etiqueta ADD COLUMN nc_tag_id INT;
ALTER TABLE etiqueta ADD CONSTRAINT etiqueta_nc_tag_id_uk UNIQUE (nc_tag_id);

UPDATE ramo SET etiqueta = replace(etiqueta, '/', ':');
ALTER TABLE ramo RENAME COLUMN etiqueta TO etiqueta_nc;

UPDATE compania SET etiqueta = replace(replace(etiqueta, 'compania/', 'compañia:'), '/', ':');
ALTER TABLE compania RENAME COLUMN etiqueta TO etiqueta_nc;

COMMIT;
