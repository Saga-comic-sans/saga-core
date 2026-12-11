package mtls

import (
	"crypto/x509"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// TrustDomain is the SPIFFE trust domain of every saga identity.
const TrustDomain = "saga"

var (
	nodePattern    = regexp.MustCompile(`^node-[a-z0-9]+$`)
	servicePattern = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
)

// ErrPeerIdentity wraps every failure to read a peer's identity.
var ErrPeerIdentity = errors.New("mtls: invalid peer identity")

// ErrServiceNotAllowed is returned by RequireService checks.
var ErrServiceNotAllowed = errors.New("mtls: peer service not allowed")

// PeerNodeID returns the node and service of a peer certificate from its
// SPIFFE URI SAN spiffe://saga/<node>/<service>.
//
// The certificate must also carry the DNS SAN <service>.<node>.saga. Name
// constraints on a node's intermediate cover DNS names only, so this check is
// what stops one node's intermediate from issuing a URI that claims another
// node.
func PeerNodeID(cert *x509.Certificate) (node, service string, err error) {
	if cert == nil {
		return "", "", fmt.Errorf("%w: no certificate", ErrPeerIdentity)
	}
	found := 0
	for _, u := range cert.URIs {
		if u.Scheme != "spiffe" {
			continue
		}
		found++
		if u.Host != TrustDomain || u.User != nil || u.Port() != "" || u.RawQuery != "" || u.Fragment != "" {
			return "", "", fmt.Errorf("%w: %s is not in trust domain %q", ErrPeerIdentity, u, TrustDomain)
		}
		parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
		if len(parts) != 2 || !nodePattern.MatchString(parts[0]) || !servicePattern.MatchString(parts[1]) {
			return "", "", fmt.Errorf("%w: malformed SPIFFE ID %s", ErrPeerIdentity, u)
		}
		node, service = parts[0], parts[1]
	}
	switch {
	case found == 0:
		return "", "", fmt.Errorf("%w: no SPIFFE URI SAN", ErrPeerIdentity)
	case found > 1:
		return "", "", fmt.Errorf("%w: %d SPIFFE URI SANs", ErrPeerIdentity, found)
	}
	dns := service + "." + node + "." + TrustDomain
	if !slices.Contains(cert.DNSNames, dns) {
		return "", "", fmt.Errorf("%w: SPIFFE ID %s/%s without DNS SAN %s", ErrPeerIdentity, node, service, dns)
	}
	return node, service, nil
}

// RequireService returns a peer check that accepts only peers whose service
// is one of allowed (e.g. the backup agent accepts only "backup" peers).
func RequireService(allowed ...string) PeerCheck {
	return func(peer *x509.Certificate) error {
		node, service, err := PeerNodeID(peer)
		if err != nil {
			return err
		}
		if !slices.Contains(allowed, service) {
			return fmt.Errorf("%w: %s/%s (allowed: %s)", ErrServiceNotAllowed, node, service, strings.Join(allowed, ", "))
		}
		return nil
	}
}
