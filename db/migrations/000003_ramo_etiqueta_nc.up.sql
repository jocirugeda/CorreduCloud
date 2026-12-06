-- Etiqueta de Nextcloud de cada ramo, como compania.etiqueta_nc. Varios ramos
-- pueden compartir etiqueta (agrupaciones comerciales: ramo:auto, ramo:salud,
-- ramo:multirriesgo); la asigna la semilla db/seed/01_ramos.sql.
BEGIN;

ALTER TABLE ramo ADD COLUMN etiqueta_nc VARCHAR(100);
UPDATE ramo SET etiqueta_nc = 'ramo:' || lower(codigo);
ALTER TABLE ramo ALTER COLUMN etiqueta_nc SET NOT NULL;

COMMIT;
