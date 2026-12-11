// Package chaos runs end-to-end tests against the running dev stack (make up):
// the direct NATS mesh, permissions, partitions and restarts.
//
//	cd backend && go test -tags chaos -count=1 ./test/chaos/
package chaos
