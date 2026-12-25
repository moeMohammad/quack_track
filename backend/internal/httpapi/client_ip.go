package httpapi

import (
	"net/http"
	"net/netip"
	"strings"
)

// Addresses Cloudflare connects to origins from (https://www.cloudflare.com/ips/).
var cloudflarePrefixes = parsePrefixes(
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
)

// WARP and iCloud Private Relay visitors browse from this Cloudflare range, so
// an address in it is a visitor, not a proxy whose header can be believed.
var cloudflareVisitorPrefix = netip.MustParsePrefix("104.28.0.0/16")

// forwardedClientIP reads X-Forwarded-For from the right, because each proxy
// appends the address it saw and everything further left can be forged. Google's
// front end appends the last entry: the visitor on the run.app URL, or a
// Cloudflare edge on api.quacktrack.tv. Only in the second case is the entry
// before it, which Cloudflare appended, the visitor. Cloudflare marks requests
// made by a Worker with CF-Worker; those have no visitor entry, so they are
// identified by the edge address.
func forwardedClientIP(header http.Header) (string, bool) {
	entries := strings.Split(strings.Join(header.Values("X-Forwarded-For"), ","), ",")
	last, err := netip.ParseAddr(strings.TrimSpace(entries[len(entries)-1]))
	if err != nil {
		return "", false
	}
	if len(entries) > 1 && isCloudflareEdge(last) && len(header.Values("CF-Worker")) == 0 {
		if visitor, err := netip.ParseAddr(strings.TrimSpace(entries[len(entries)-2])); err == nil {
			return visitor.String(), true
		}
	}
	return last.String(), true
}

func isCloudflareEdge(ip netip.Addr) bool {
	ip = ip.Unmap()
	if cloudflareVisitorPrefix.Contains(ip) {
		return false
	}
	for _, prefix := range cloudflarePrefixes {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func parsePrefixes(values ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, len(values))
	for i, value := range values {
		prefixes[i] = netip.MustParsePrefix(value)
	}
	return prefixes
}
