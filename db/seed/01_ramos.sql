-- Semilla de ramos (idempotente).
-- PROVISIONAL: los códigos deben sustituirse por los del diccionario de datos EIAC
-- (Biblioteca EIAC de CIMA) en cuanto se disponga de él. datos_salud = true marca
-- los ramos con datos de categoría especial (RGPD art. 9).
INSERT INTO ramo (codigo, nombre, datos_salud) VALUES
    ('AUTOS', 'Automóviles',                false),
    ('HOGAR', 'Hogar',                      false),
    ('COMUN', 'Comunidades',                false),
    ('COMER', 'Comercio',                   false),
    ('PYME',  'Pymes / Multirriesgo',       false),
    ('RC',    'Responsabilidad civil',      false),
    ('VIDA',  'Vida',                       true),
    ('SALUD', 'Salud',                      true),
    ('ACCID', 'Accidentes',                 true),
    ('DECES', 'Decesos',                    false),
    ('TRANS', 'Transportes',                false),
    ('OTROS', 'Otros',                      false)
ON CONFLICT (codigo) DO UPDATE
    SET nombre = EXCLUDED.nombre,
        datos_salud = EXCLUDED.datos_salud;
