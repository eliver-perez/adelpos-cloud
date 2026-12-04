package db

// MigrateUpTo deja que las pruebas del paquete db_test apliquen las migraciones solo hasta
// una dada, para probar la siguiente sobre una base con datos.
var MigrateUpTo = migrateUpTo
