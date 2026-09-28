package clientip

import (
	"net/http"
	"net/netip"
	"strings"
)

// Resolver détermine l'adresse cliente à partir du pair TCP. RemoteAddr reste
// l'autorité hors proxy fiable : un client direct ne peut pas choisir sa clé de
// rate limit en forgeant X-Real-IP. X-Forwarded-For n'est jamais interprété ici.
type Resolver struct {
	trustedProxies []netip.Prefix
}

func NewResolver(trustedProxies []netip.Prefix) Resolver {
	prefixes := make([]netip.Prefix, len(trustedProxies))
	copy(prefixes, trustedProxies)
	return Resolver{trustedProxies: prefixes}
}

func (r Resolver) ClientIP(request *http.Request) netip.Addr {
	peer, ok := parseRemoteAddr(request.RemoteAddr)
	if !ok || !r.isTrusted(peer) {
		return peer
	}
	values := request.Header.Values("X-Real-IP")
	// Le proxy de confiance doit fournir une valeur unique. Les doublons et listes
	// ambiguës retombent sur le pair TCP au lieu de choisir une adresse attaquant.
	if len(values) != 1 || strings.Contains(values[0], ",") {
		return peer
	}
	forwarded, err := netip.ParseAddr(values[0])
	if err != nil {
		return peer
	}
	return forwarded.Unmap()
}

func (r Resolver) isTrusted(peer netip.Addr) bool {
	if !peer.IsValid() {
		return false
	}
	for _, prefix := range r.trustedProxies {
		if prefix.Contains(peer) {
			return true
		}
	}
	return false
}

func parseRemoteAddr(value string) (netip.Addr, bool) {
	if addressPort, err := netip.ParseAddrPort(value); err == nil {
		return addressPort.Addr().Unmap(), true
	}
	address, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Addr{}, false
	}
	return address.Unmap(), true
}

// Key retourne une clé canonique et bornée pour les limiteurs. Une adresse
// RemoteAddr impossible à parser partage volontairement la clé sûre "unknown".
func (r Resolver) Key(request *http.Request) string {
	address := r.ClientIP(request)
	if !address.IsValid() {
		return "unknown"
	}
	return address.String()
}
