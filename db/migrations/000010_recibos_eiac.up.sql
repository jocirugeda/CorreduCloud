-- Recibos EIAC (PENDIENTES 1.8).
--
-- * recibo.tipo admite las 11 clases de recibo de EIAC (claves_claserecibo),
--   no solo las cuatro iniciales.
-- * SituacionRecibo LI (liquidado: saldado en la liquidación con la compañía)
--   se guarda como COBRADO con liquidado_cia y fecha_liquidacion, para no
--   perder la trazabilidad contable.
-- * SituacionRecibo RE (retenido o en incidencia en la compañía) se guarda
--   como PENDIENTE, o DEVUELTO si ya lo estaba, con retenido_cia.
BEGIN;

ALTER TABLE recibo DROP CONSTRAINT recibo_tipo_ck;
ALTER TABLE recibo ALTER COLUMN tipo TYPE VARCHAR(30);
ALTER TABLE recibo ADD CONSTRAINT recibo_tipo_ck CHECK (tipo IN (
    'NUEVA_PRODUCCION',          -- NP
    'CARTERA',                   -- CA
    'PRE_CARTERA',               -- PC
    'SUPLEMENTO',                -- SU
    'MOVIMIENTOS',               -- MO
    'EXTORNO',                   -- EX
    'PAGO_ANTICIPADO',           -- PA (seguro decenal y transportes)
    'PARTICIPACION_BENEFICIOS',  -- PB
    'APORTACION_EXTRAORDINARIA', -- AE
    'APORTACION_PERIODICA',      -- AP
    'TRASPASO'                   -- TR
));

ALTER TABLE recibo
    ADD COLUMN liquidado_cia     BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN fecha_liquidacion DATE,
    ADD COLUMN retenido_cia      BOOLEAN NOT NULL DEFAULT false,
    ADD CONSTRAINT recibo_liquidacion_ck CHECK (fecha_liquidacion IS NULL OR liquidado_cia);

COMMIT;
