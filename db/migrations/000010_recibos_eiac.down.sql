BEGIN;

ALTER TABLE recibo
    DROP CONSTRAINT recibo_liquidacion_ck,
    DROP COLUMN retenido_cia,
    DROP COLUMN fecha_liquidacion,
    DROP COLUMN liquidado_cia;

-- Las clases sin equivalente en los cuatro tipos iniciales quedan sin tipo.
ALTER TABLE recibo DROP CONSTRAINT recibo_tipo_ck;
UPDATE recibo SET tipo = CASE tipo
        WHEN 'PRE_CARTERA' THEN 'CARTERA'
        WHEN 'MOVIMIENTOS' THEN 'SUPLEMENTO'
        WHEN 'NUEVA_PRODUCCION' THEN tipo
        WHEN 'CARTERA' THEN tipo
        WHEN 'SUPLEMENTO' THEN tipo
        WHEN 'EXTORNO' THEN tipo
    END
WHERE tipo IS NOT NULL;
ALTER TABLE recibo ALTER COLUMN tipo TYPE VARCHAR(20);
ALTER TABLE recibo ADD CONSTRAINT recibo_tipo_ck
    CHECK (tipo IN ('NUEVA_PRODUCCION', 'CARTERA', 'SUPLEMENTO', 'EXTORNO'));

COMMIT;
