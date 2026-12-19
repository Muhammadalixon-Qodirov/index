// Package db bazaning SQL migratsiyalarini binar ichiga joylaydi.
package db

import "embed"

// Migrations — db/migrations katalogidagi NNNN_nomi.sql fayllar, nomi bo'yicha tartibda qo'llanadi.
//
//go:embed migrations/*.sql
var Migrations embed.FS
