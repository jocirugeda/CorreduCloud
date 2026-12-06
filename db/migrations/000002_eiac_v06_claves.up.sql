-- CC-12 · Amplía los enumerados con los valores que llegan en EIAC V06:
--   * claves_fraccionpago incluye fracciones bimestral (BI) y cuatrimestral (CU).
--   * claves_tipoidentificacion incluye "Otro" (OT), que se guarda como OTR.
BEGIN;

ALTER TABLE poliza DROP CONSTRAINT poliza_forma_pago_ck;
ALTER TABLE poliza ADD CONSTRAINT poliza_forma_pago_ck CHECK (forma_pago IN
    ('ANUAL', 'SEMESTRAL', 'CUATRIMESTRAL', 'TRIMESTRAL', 'BIMESTRAL', 'MENSUAL', 'UNICA'));

ALTER TABLE cliente DROP CONSTRAINT cliente_tipo_documento_ck;
ALTER TABLE cliente ADD CONSTRAINT cliente_tipo_documento_ck
    CHECK (tipo_documento IN ('NIF', 'NIE', 'CIF', 'PAS', 'OTR'));

COMMIT;
