package clientip

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolverIP(t *testing.T) {
	tests := []struct {
		name       string
		trusted    []string
		remoteAddr string
		xff        []string
		want       string
	}{
		{
			name:       "empty trust list ignores spoofed XFF",
			remoteAddr: "203.0.113.10:1234",
			xff:        []string{"1.2.3.4"},
			want:       "203.0.113.10",
		},
		{
			name:       "trusted peer with single XFF",
			trusted:    []string{"10.0.0.0/8"},
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"203.0.113.9"},
			want:       "203.0.113.9",
		},
		{
			name:       "multi-hop chain skips trusted entries",
			trusted:    []string{"10.0.0.0/8"},
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"203.0.113.9, 10.0.0.2, 10.0.0.3"},
			want:       "203.0.113.9",
		},
		{
			name:       "spoofed leftmost entry is not used",
			trusted:    []string{"10.0.0.0/8"},
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"1.2.3.4, 203.0.113.9"},
			want:       "203.0.113.9",
		},
		{
			name:       "malformed XFF falls back to peer",
			trusted:    []string{"10.0.0.0/8"},
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"203.0.113.9, not-an-ip"},
			want:       "10.0.0.5",
		},
		{
			name:       "all XFF entries trusted falls back to peer",
			trusted:    []string{"10.0.0.0/8"},
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"10.0.0.2, 10.0.0.3"},
			want:       "10.0.0.5",
		},
		{
			name:       "IPv6 client",
			trusted:    []string{"2001:db8::/32"},
			remoteAddr: "[2001:db8::1]:1234",
			xff:        []string{"2001:db9:1::5"},
			want:       "2001:db9:1::5",
		},
		{
			name:       "IPv4-mapped IPv6 is unmapped",
			trusted:    []string{"10.0.0.0/8"},
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"::ffff:192.0.2.7"},
			want:       "192.0.2.7",
		},
		{
			name:       "multiple XFF headers are joined",
			trusted:    []string{"10.0.0.0/8"},
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"203.0.113.9", "10.0.0.2"},
			want:       "203.0.113.9",
		},
		{
			name:       "RemoteAddr without port",
			remoteAddr: "203.0.113.10",
			want:       "203.0.113.10",
		},
		{
			name:       "invalid RemoteAddr returns nil",
			remoteAddr: "not-an-address",
			want:       "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver, err := New(tt.trusted)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			for _, value := range tt.xff {
				req.Header.Add("X-Forwarded-For", value)
			}

			got := resolver.IP(req)
			if tt.want == "" {
				if got != nil {
					t.Fatalf("IP() = %v, want nil", got)
				}
				return
			}
			if got == nil || got.String() != tt.want {
				t.Fatalf("IP() = %v, want %s", got, tt.want)
			}
		})
	}
}

func TestResolverKey(t *testing.T) {
	resolver, err := New(nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	tests := []struct {
		ip   string
		want string
	}{
		{ip: "203.0.113.7", want: "203.0.113.7"},
		{ip: "2001:db8:1:2::5", want: "2001:db8:1:2::"},
		{ip: "::ffff:192.0.2.7", want: "192.0.2.7"},
	}

	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			ip := parseIP(t, tt.ip)
			if got := resolver.Key(ip); got != tt.want {
				t.Fatalf("Key(%s) = %q, want %q", tt.ip, got, tt.want)
			}
		})
	}

	first := resolver.Key(parseIP(t, "2001:db8:1:2::5"))
	second := resolver.Key(parseIP(t, "2001:db8:1:2::99"))
	if first != second {
		t.Fatalf("/64 keys differ: %q != %q", first, second)
	}
}

func TestNewRejectsInvalidCIDR(t *testing.T) {
	if _, err := New([]string{"not-a-cidr"}); err == nil {
		t.Fatal("New() error = nil, want invalid CIDR error")
	}
}

func parseIP(t *testing.T, value string) net.IP {
	t.Helper()
	ip := net.ParseIP(value)
	if ip == nil {
		t.Fatalf("could not parse IP %q", value)
	}
	return ip
}
