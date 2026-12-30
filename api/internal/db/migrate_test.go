package db_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/omid/walletops/api/internal/db"
)

func TestConcurrentMigrateDoesNotRace(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://walletops:walletops@localhost:5432/walletops?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(admin.Close)
	if err := admin.Ping(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}

	dbName := fmt.Sprintf("walletops_migrate_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		_, _ = admin.Exec(dropCtx, "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
	})

	raceDSN := replaceDBName(dsn, dbName)
	pool, err := pgxpool.New(ctx, raceDSN)
	if err != nil {
		t.Fatalf("connect race db: %v", err)
	}
	t.Cleanup(pool.Close)

	const n = 8
	errCh := make(chan error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			errCh <- db.Migrate(ctx, pool)
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent migrate: %v", err)
		}
	}
}

func replaceDBName(dsn, dbName string) string {
	// postgres://user:pass@host:5432/walletops?sslmode=disable
	schemeSplit := dsn
	q := ""
	if i := indexByte(dsn, '?'); i >= 0 {
		schemeSplit = dsn[:i]
		q = dsn[i:]
	}
	slash := lastIndexByte(schemeSplit, '/')
	if slash < 0 {
		return dsn
	}
	return schemeSplit[:slash+1] + dbName + q
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func lastIndexByte(s string, c byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}
