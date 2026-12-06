BEGIN;

DROP TRIGGER cliente_auditar ON cliente;
DROP TRIGGER contacto_cliente_auditar ON contacto_cliente;
DROP TRIGGER comunicacion_auditar ON comunicacion;
DROP TRIGGER poliza_auditar ON poliza;
DROP TRIGGER poliza_interviniente_auditar ON poliza_interviniente;
DROP TRIGGER recibo_auditar ON recibo;
DROP TRIGGER siniestro_auditar ON siniestro;
DROP TRIGGER nota_siniestro_auditar ON nota_siniestro;
DROP TRIGGER documento_auditar ON documento;
DROP FUNCTION auditar();
DROP TABLE auditoria;

COMMIT;
