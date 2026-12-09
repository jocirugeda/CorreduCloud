package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// guardarObjeto guarda el objeto EIAC completo de un agregado (objeto_eiac) y
// devuelve si cambia lo que publica su nota:
//
//   - ultimo (póliza y recibo): la nota muestra el último objeto recibido.
//     Cambia si este no es idéntico al último que había; si es idéntico a uno
//     anterior, ese pasa a ser el último.
//   - !ultimo (siniestro y sus mensajes): la nota muestra todos. Cambia si el
//     agregado no tenía ya uno idéntico.
//
// Sin objeto (registros construidos sin pasar por un lector) no hace nada.
func (l *lote) guardarObjeto(ctx context.Context, q *pgdb.Queries, agregado string, id uuid.UUID, obj *domain.NodoEIAC, ultimo bool) (bool, error) {
	if obj == nil {
		return false, nil
	}
	datos, huella, err := obj.JSON()
	if err != nil {
		return false, fmt.Errorf("serializar el objeto EIAC <%s>: %w", obj.Nombre, err)
	}
	params := pgdb.InsertObjetoEIACParams{
		Agregado: agregado, AgregadoID: id, Elemento: obj.Nombre,
		FicheroID: l.ficheroID, Huella: huella, Datos: datos,
	}

	if !ultimo {
		n, err := q.InsertObjetoEIAC(ctx, params)
		if err != nil {
			return false, fmt.Errorf("guardar el objeto EIAC <%s>: %w", obj.Nombre, err)
		}
		return n > 0, nil
	}

	anterior, err := q.GetUltimoObjetoEIAC(ctx, pgdb.GetUltimoObjetoEIACParams{Agregado: agregado, AgregadoID: id})
	switch {
	case err == nil && anterior.ObjetoEiac.Huella == huella:
		return false, nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return false, fmt.Errorf("buscar el último objeto EIAC de %s %s: %w", agregado, id, err)
	}
	if err := q.UpsertObjetoEIAC(ctx, pgdb.UpsertObjetoEIACParams(params)); err != nil {
		return false, fmt.Errorf("guardar el objeto EIAC <%s>: %w", obj.Nombre, err)
	}
	return true, nil
}

// objetoVault convierte una fila de objeto_eiac en lo que se publica.
func objetoVault(o pgdb.ObjetoEiac, fichero string) (ports.ObjetoEIACVault, error) {
	var nodo domain.NodoEIAC
	if err := json.Unmarshal(o.Datos, &nodo); err != nil {
		return ports.ObjetoEIACVault{}, infra(err, "objeto EIAC %d", o.ID)
	}
	return ports.ObjetoEIACVault{
		Fichero:  fichero,
		Recibido: o.RecibidoEn.Time,
		Objeto:   nodo,
	}, nil
}

// ultimoObjetoVault devuelve el último objeto EIAC de un agregado, o nil si no
// tiene (cargado antes de 000013 o sin pasar por un lector).
func ultimoObjetoVault(ctx context.Context, q *pgdb.Queries, agregado string, id uuid.UUID) (*ports.ObjetoEIACVault, error) {
	o, err := q.GetUltimoObjetoEIAC(ctx, pgdb.GetUltimoObjetoEIACParams{Agregado: agregado, AgregadoID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, infra(err, "objeto EIAC de %s %s", agregado, id)
	}
	v, err := objetoVault(o.ObjetoEiac, o.FicheroNombre)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// objetosVault devuelve todos los objetos EIAC de un agregado por orden de llegada.
func objetosVault(ctx context.Context, q *pgdb.Queries, agregado string, id uuid.UUID) ([]ports.ObjetoEIACVault, error) {
	filas, err := q.ListObjetosEIAC(ctx, pgdb.ListObjetosEIACParams{Agregado: agregado, AgregadoID: id})
	if err != nil {
		return nil, infra(err, "objetos EIAC de %s %s", agregado, id)
	}
	var out []ports.ObjetoEIACVault
	for _, f := range filas {
		v, err := objetoVault(f.ObjetoEiac, f.FicheroNombre)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
