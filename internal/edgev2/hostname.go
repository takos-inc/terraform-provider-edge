package edgev2

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

var (
	dnsLabel          = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	dnsInput          = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
	ipv4NumericEnding = regexp.MustCompile(`^(?:[0-9]+|0x[0-9a-f]*)$`)
	urlIDNA           = idna.New(idna.MapForLookup(), idna.StrictDomainName(false),
		idna.CheckHyphens(false), idna.BidiRule())

	reservedHostSuffixes = [...]string{
		".localhost",
		".local",
		".internal",
		".invalid",
		".test",
		".example",
		".home.arpa",
		".lan",
	}

	nonPublicPrefixes = [...]netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("224.0.0.0/4"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("::/128"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("::ffff:0:0/96"),
		netip.MustParsePrefix("64:ff9b::/96"),
		netip.MustParsePrefix("100::/64"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("fc00::/7"),
		netip.MustParsePrefix("fe80::/10"),
		netip.MustParsePrefix("ff00::/8"),
	}
)

// CanonicalCustomDomainHostname validates a public ASCII DNS hostname (without a
// trailing dot, IP literal, wildcard, or reserved local/test suffix) and returns
// its canonical lowercase form.
func CanonicalCustomDomainHostname(input string) (string, bool) {
	if !dnsInput.MatchString(input) || strings.HasSuffix(input, ".") {
		return "", false
	}
	name := strings.ToLower(input)
	if !validPublicDNSName(name) {
		return "", false
	}
	if _, err := urlIDNA.ToASCII(name); err != nil {
		return "", false
	}
	return name, true
}

func validDNSName(name string) bool {
	if len(name) > 253 || !strings.Contains(name, ".") {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if !dnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func isReservedHost(name string) bool {
	if name == "localhost" {
		return true
	}
	for _, suffix := range reservedHostSuffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func validPublicDNSName(name string) bool {
	return validDNSName(name) && !isURLIPv4Spelling(name) && !isReservedHost(name)
}

func validFetchHost(input string) bool {
	if strings.HasSuffix(input, ".") {
		return false
	}
	name, err := urlIDNA.ToASCII(input)
	if err != nil {
		return false
	}
	name = strings.ToLower(name)
	return validPublicDNSName(name)
}

// isURLIPv4Spelling rejects hostnames that URL parsers interpret as IPv4,
// including abbreviated, octal, hexadecimal, and single-integer forms.
func isURLIPv4Spelling(name string) bool {
	lastLabel := name[strings.LastIndexByte(name, '.')+1:]
	return ipv4NumericEnding.MatchString(lastLabel)
}

// validArtifactURL validates a public HTTPS URL without userinfo, IP literals,
// reserved hosts, query, or fragment.
func validArtifactURL(input string) bool {
	const prefix = "https://"
	if len(input) < len(prefix) || !strings.EqualFold(input[:len(prefix)], prefix) || strings.ContainsAny(input, "?#\\") {
		return false
	}
	for i := 0; i < len(input); i++ {
		if input[i] < '!' || input[i] > '~' {
			return false
		}
	}
	authority, _, _ := strings.Cut(input[len(prefix):], "/")
	if authority == "" || strings.Contains(authority, "@") {
		return false
	}
	host, port, hasPort := strings.Cut(authority, ":")
	if hasPort {
		if port == "" || port[0] == '0' {
			return false
		}
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
	}
	decodedHost, err := url.PathUnescape(host)
	return err == nil && utf8.ValidString(decodedHost) && validFetchHost(decodedHost)
}

// validPublicUnicastAddr reports whether addr is a public unicast IPv4 or IPv6 address.
func validPublicUnicastAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	if addr.Is4In6() {
		return false
	}
	for _, blocked := range nonPublicPrefixes {
		if blocked.Contains(addr) {
			return false
		}
	}
	return addr.IsGlobalUnicast()
}

// validPublicUnicastPrefix reports whether prefix contains only public unicast addresses
// and does not overlap any reserved/private/loopback/link-local/metadata block.
func validPublicUnicastPrefix(prefix netip.Prefix) bool {
	if !prefix.IsValid() || prefix.Addr().Zone() != "" || prefix.Addr().Is4In6() {
		return false
	}
	if prefix.Bits() == 0 {
		return false
	}
	masked := prefix.Masked()
	for _, blocked := range nonPublicPrefixes {
		if blocked.Overlaps(masked) {
			return false
		}
	}
	return masked.Addr().IsGlobalUnicast()
}

// canonicalEgressAllowlistEntry validates a public DNS hostname, public unicast IP,
// or public unicast CIDR block for Container.spec.egressAllowlist.
func canonicalEgressAllowlistEntry(raw string) (string, bool) {
	if len(raw) == 0 || len(raw) > 255 || strings.ContainsAny(raw, " \t\r\n?#\\@") {
		return "", false
	}
	if strings.Contains(raw, "/") {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || !validPublicUnicastPrefix(prefix) {
			return "", false
		}
		return prefix.Masked().String(), true
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		if !validPublicUnicastAddr(addr) {
			return "", false
		}
		return addr.String(), true
	}
	return CanonicalCustomDomainHostname(raw)
}
