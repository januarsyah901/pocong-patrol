// Command seed installs local admin credentials and synthetic Sleman reports.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/januarsyah901/pocong-patrol/internal/crypto"
)

func main() {
	adminOnly := flag.Bool("admin-only", false, "refresh the admin password without inserting demo issues")
	flag.Parse()
	if err := seed(*adminOnly); err != nil {
		log.Fatal(err)
	}
	log.Print("Seed complete")
}

func seed(adminOnly bool) error {
	url, user, pass := os.Getenv("DATABASE_URL"), os.Getenv("SEED_ADMIN_USER"), os.Getenv("SEED_ADMIN_PASS")
	if url == "" || user == "" || pass == "" {
		return errors.New("DATABASE_URL, SEED_ADMIN_USER and SEED_ADMIN_PASS are required")
	}
	hash, err := crypto.HashPassword(pass)
	if err != nil {
		return errors.New("could not hash seed admin password")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return errors.New("could not connect to seed database")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO admins (username,password_hash) VALUES ($1,$2)
 ON CONFLICT (username) DO UPDATE SET password_hash=excluded.password_hash`, user, string(hash)); err != nil {
		return err
	}
	if !adminOnly {
		if _, err := tx.Exec(ctx, fixtures); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
