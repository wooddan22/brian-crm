package postgres

const InitialMigration = "server/migrations/0001_initial.sql"

var MigrationFiles = []string{
	"server/migrations/0001_initial.sql",
	"server/migrations/0002_user_management.sql",
	"server/migrations/0003_authentication.sql",
	"server/migrations/0004_sync_devices.sql",
	"server/migrations/0005_ingestion_api_contract.sql",
}
