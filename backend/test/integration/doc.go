// Package integration holds the API and store tests that need PostgreSQL.
// They are built with the integration tag and run against a dedicated test
// database (testdb_test.go), never the dev stack's:
//
//	go test -tags integration ./test/integration/
package integration
