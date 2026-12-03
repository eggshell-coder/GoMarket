package main

import "testing"

func TestMigrationSourceURLWindowsDriveAndSpaces(t *testing.T) {
	got := migrationSourceURL(`E:\capstone app\crud app\db\migrations`, true)
	want := "file://E:/capstone%20app/crud%20app/db/migrations"
	if got != want {
		t.Fatalf("migrationSourceURL() = %q, want %q", got, want)
	}
}

func TestMigrationSourceURLUnixPathAndSpaces(t *testing.T) {
	got := migrationSourceURL("/workspace/GoMarket project/db/migrations", false)
	want := "file:///workspace/GoMarket%20project/db/migrations"
	if got != want {
		t.Fatalf("migrationSourceURL() = %q, want %q", got, want)
	}
}
