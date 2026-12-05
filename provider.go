//go:build !demo

package main

import (
	"log/slog"

	"github.com/nycholasmarques/screenops/internal/platform"
)

const singleInstanceID = "io.github.nycholasmarques.screenops"

func newProvider(log *slog.Logger) platform.Provider { return platform.NewProvider(log) }
