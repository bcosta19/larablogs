package main

import (
	"context"
	"io"

	"github.com/bcosta19/gblog/internal/config"
	"github.com/bcosta19/gblog/internal/db"
)

func serve(ctx context.Context, cfg config.Config, database *db.DB, stderr io.Writer) int { return 1 }

func healthcheck(stderr io.Writer) int { return 1 }
