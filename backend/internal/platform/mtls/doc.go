// Package mtls builds mutual-TLS configs for saga services.
//
// Every service (grpc, nats, pd, backup) of a node presents a chain file (its
// certificate followed by its node's intermediate) and trusts only the root
// certificate. ServerConfig and ClientConfig require TLS 1.3 and a verified
// peer chain on both sides, reload the key pair when its files change, and run
// a pluggable revocation check plus optional peer checks on every handshake.
// PeerNodeID reads the peer's node and service from its SPIFFE URI SAN
// (spiffe://saga/<node>/<service>). See docs/pki-and-mtls.md.
package mtls
