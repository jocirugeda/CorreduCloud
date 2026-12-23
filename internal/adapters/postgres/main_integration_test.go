package postgres_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moby/moby/client"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// testDSN es la base de datos de los tests de integración:
//
//   - TEST_DB_DSN, si está definida (una base de datos ya migrada y con
//     semillas: make db-up migrate-up seed);
//   - si no, un PostgreSQL efímero en Docker (testcontainers-go) al que se le
//     aplican db/migrations/*.up.sql y db/seed/*.sql;
//   - vacía si no hay Docker o TEST_CONTAINERS=0: los tests se omiten.
var testDSN string

// imagenPostgres es la misma versión que deploy/docker-compose.yml.
const imagenPostgres = "postgres:16-alpine"

func TestMain(m *testing.M) {
	os.Exit(ejecutar(m))
}

func ejecutar(m *testing.M) int {
	flag.Parse()
	testDSN = os.Getenv("TEST_DB_DSN")
	if testDSN != "" || os.Getenv("TEST_CONTAINERS") == "0" || testing.Short() {
		return m.Run()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ctr, dsn, err := arrancarPostgres(ctx)
	if ctr != nil {
		defer func() {
			if err := testcontainers.TerminateContainer(ctr); err != nil {
				fmt.Fprintf(os.Stderr, "parar el PostgreSQL de los tests: %v\n", err)
			}
		}()
	}
	if err != nil {
		// Sin Docker no es un fallo: los tests de integración se omiten.
		fmt.Fprintf(os.Stderr, "tests de integración sin base de datos (%v); define TEST_DB_DSN o arranca Docker\n", err)
		return m.Run()
	}
	testDSN = dsn
	return m.Run()
}

// arrancarPostgres levanta el contenedor y le aplica migraciones y semillas.
func arrancarPostgres(ctx context.Context) (*tcpostgres.PostgresContainer, string, error) {
	if err := comprobarDocker(); err != nil {
		return nil, "", err
	}
	ctr, err := tcpostgres.Run(ctx, imagenPostgres,
		tcpostgres.WithDatabase("corredu"),
		tcpostgres.WithUsername("corredu"),
		tcpostgres.WithPassword("corredu"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return ctr, "", fmt.Errorf("arrancar %s: %w", imagenPostgres, err)
	}
	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return ctr, "", fmt.Errorf("cadena de conexión: %w", err)
	}
	if err := prepararBD(ctx, dsn); err != nil {
		return ctr, "", err
	}
	return ctr, dsn, nil
}

// comprobarDocker evita que testcontainers entre en pánico sin Docker.
func comprobarDocker() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("docker no disponible: %v", r)
		}
	}()
	cli, err := testcontainers.NewDockerClientWithOpts(context.Background())
	if err != nil {
		return fmt.Errorf("docker no disponible: %w", err)
	}
	defer func() { _ = cli.Close() }()
	if _, err := cli.Ping(context.Background(), client.PingOptions{}); err != nil {
		return fmt.Errorf("docker no disponible: %w", err)
	}
	return nil
}

// prepararBD aplica, en orden, las migraciones de subida y las semillas: los
// mismos ficheros que make migrate-up seed (sin metacomandos de psql).
func prepararBD(ctx context.Context, dsn string) error {
	raiz := filepath.Join("..", "..", "..", "db")
	migraciones, err := filepath.Glob(filepath.Join(raiz, "migrations", "*.up.sql"))
	if err != nil {
		return err
	}
	semillas, err := filepath.Glob(filepath.Join(raiz, "seed", "*.sql"))
	if err != nil {
		return err
	}
	if len(migraciones) == 0 {
		return fmt.Errorf("no hay migraciones en %s", raiz)
	}
	sort.Strings(migraciones)
	sort.Strings(semillas)

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("conectar al PostgreSQL de los tests: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	for _, f := range append(migraciones, semillas...) {
		sql, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		// Sin argumentos, pgx usa el protocolo simple: admite varias sentencias.
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("aplicar %s: %w", filepath.Base(f), err)
		}
	}
	return nil
}
