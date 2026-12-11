package mtls

import (
	"crypto/x509"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const TrustDomain = "saga"

var (
	nodePattern    = regexp.MustCompile(`^node-[a-z0-9]+$`)
	servicePattern = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
)

var ErrPeerIdentity = errors.New("mtls: invalid peer identity")

var ErrServiceNotAllowed = errors.New("mtls: peer service not allowed")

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
