-- Semilla de etiquetas base (idempotente).
-- Formato de etiqueta de Obsidian: anidadas con "/", sin espacios ni ":"
-- (se escriben en la propiedad `tags` de cada nota del vault).

-- Etiquetas de compañía y de ramo, tomadas de los catálogos (varios ramos pueden
-- compartir etiqueta: ramo/auto, ramo/salud, ramo/multirriesgo).
INSERT INTO etiqueta (nombre, categoria)
SELECT etiqueta, 'COMPANIA' FROM compania
ON CONFLICT (nombre) DO NOTHING;

INSERT INTO etiqueta (nombre, categoria)
SELECT DISTINCT etiqueta, 'RAMO' FROM ramo
ON CONFLICT (nombre) DO NOTHING;

-- Etiquetas de ramo huérfanas (p. ej. las antiguas ramo/<código>) que ningún
-- documento usa; las asignadas a algún documento se conservan.
DELETE FROM etiqueta e
 WHERE e.categoria = 'RAMO'
   AND NOT EXISTS (SELECT 1 FROM ramo r WHERE r.etiqueta = e.nombre)
   AND NOT EXISTS (SELECT 1 FROM documento_etiqueta de WHERE de.etiqueta_id = e.id);

-- Estados y tipos de documento.
INSERT INTO etiqueta (nombre, categoria) VALUES
    ('estado/vigente',           'ESTADO'),
    ('estado/anulada',           'ESTADO'),
    ('estado/suspendida',        'ESTADO'),
    ('estado/vencida',           'ESTADO'),
    ('estado/pendiente_cobro',   'ESTADO'),
    ('estado/devuelto',          'ESTADO'),
    ('estado/siniestro_abierto', 'ESTADO'),
    ('tipo_doc/ficha',           'TIPO_DOC'),
    ('tipo_doc/condicionado',    'TIPO_DOC'),
    ('tipo_doc/recibo',          'TIPO_DOC'),
    ('tipo_doc/parte',           'TIPO_DOC'),
    ('tipo_doc/identificacion',  'TIPO_DOC'),
    ('tipo_doc/otro',            'TIPO_DOC')
ON CONFLICT (nombre) DO NOTHING;
