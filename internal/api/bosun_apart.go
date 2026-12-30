package api

// Bosun is free and closed, and its code is not in this repository. Built from here, the server has no route of it.

import (
	"log/slog"

	"underswell/internal/authweb"
	"underswell/internal/storage"
)

type bosunReads any

func bosunRoutes(*readsHandler) []authweb.Route { return nil }

// BosunSayRoutes gives no route in this build.
func BosunSayRoutes(any, storage.BosunPlace, any, *slog.Logger) []authweb.Route { return nil }
