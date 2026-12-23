-- Notas partidas (ADR 0009): un agregado puede publicar, además de su nota
-- principal (parte = ''), notas parciales con su propia ruta y suma de
-- control, para que un cambio no reescriba un fichero grande entero:
--   * POLIZA    'recibos/<año>'       recibos de la póliza de un ejercicio;
--   * SINIESTRO 'movimiento/<n>'      cada objeto EIAC recibido;
--   * SINIESTRO 'mensaje/<id>'        cada mensaje de tramitación (V07.1);
--   * COMPANIA  'ramo/<código>'       pólizas de la compañía en un ramo.
BEGIN;

ALTER TABLE documento ADD COLUMN parte VARCHAR(120) NOT NULL DEFAULT '';

DROP INDEX documento_agregado_uk;
CREATE UNIQUE INDEX documento_agregado_uk ON documento (agregado, agregado_id, parte)
    WHERE agregado IS NOT NULL;

-- Las notas cambian de ruta y de contenido (recibos por año, siniestros y
-- compañías partidos): se republican todas las afectadas.
INSERT INTO outbox (agregado, agregado_id, evento)
SELECT 'RECIBO', r.id, 'UPSERT' FROM recibo r
UNION ALL
SELECT 'POLIZA', p.id, 'UPSERT' FROM poliza p
UNION ALL
SELECT 'SINIESTRO', s.id, 'UPSERT' FROM siniestro s
UNION ALL
SELECT 'COMPANIA', c.id, 'UPSERT'
FROM compania c
WHERE EXISTS (SELECT 1 FROM poliza p WHERE p.compania_id = c.id);

COMMIT;
