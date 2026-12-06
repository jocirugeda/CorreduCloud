-- PENDIENTES 1.5 · FraccionPago = EX (extraordinaria: recibos fuera del
-- calendario periódico) se guarda como forma de pago IRREGULAR.
BEGIN;

ALTER TABLE poliza DROP CONSTRAINT poliza_forma_pago_ck;
ALTER TABLE poliza ADD CONSTRAINT poliza_forma_pago_ck CHECK (forma_pago IN
    ('ANUAL', 'SEMESTRAL', 'CUATRIMESTRAL', 'TRIMESTRAL', 'BIMESTRAL', 'MENSUAL', 'UNICA', 'IRREGULAR'));

COMMIT;
