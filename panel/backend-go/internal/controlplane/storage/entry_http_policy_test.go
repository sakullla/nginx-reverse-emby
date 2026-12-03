package storage

import "testing"

func TestUnauthorizedHTTPPolicyWithholdsOnlyPossibleFallbacks(t *testing.T) {
	catalog := &agentPluginPolicyCatalog{unauthorizedChains: map[string]struct{}{"withdrawn": {}}}
	for _, test := range []struct {
		name      string
		withheld  string
		candidate string
		remove    bool
	}{
		{"root fallback", "http://node.example/admin", "http://NODE.example:80/", true},
		{"ancestor fallback", "http://node.example/admin/console", "http://node.example/admin", true},
		{"normalized equal path", "http://node.example/a/../admin/", "http://node.example/%61dmin", true},
		{"decoded normalized path", "http://node.example/admin%2fconsole", "http://node.example/admin//", true},
		{"disjoint segment", "http://node.example/admin", "http://node.example/administrator", false},
		{"disjoint case", "http://node.example/admin", "http://node.example/Admin", false},
		{"more specific", "http://node.example/admin", "http://node.example/admin/metrics", false},
		{"unrelated host", "http://node.example/admin", "http://other.example/", false},
		{"different port", "http://node.example/admin", "http://node.example:8081/", false},
		{"different scheme", "https://node.example/admin", "http://node.example:443/", false},
		{"ephemeral listener", "http://node.example:0/admin", "http://node.example:0/", true},
		{"HTTPS fallback even with SNI", "https://node.example/admin", "https://node.example:443/", true},
		{"HTTPS wildcard fallback", "https://node.example/admin", "https://*.example/admin/metrics", true},
		{"HTTPS wildcard other domain", "https://node.example/admin", "https://*.other.example/", false},
		{"HTTPS wildcard single label", "https://node.other.example/admin", "https://*.example/", false},
		{"loopback host bucket", "http://localhost/admin", "http://127.0.0.1/admin/metrics", true},
		{"IPv6 loopback host bucket", "http://[::1]/admin", "http://localhost/admin/metrics", true},
		{"equivalent hosts disjoint paths", "http://127.0.0.1/admin", "http://localhost/public", false},
		{"normalized IPv6 authority", "http://[::1]/admin", "http://[::1]:80/", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			rules := []HTTPRule{
				{ID: 1, FrontendURL: test.withheld, PolicyRef: &PolicyRef{ID: "withdrawn"}},
				{ID: 2, FrontendURL: test.candidate},
			}
			result := filterUnauthorizedHTTPPolicyRoutes(rules, catalog)
			if test.remove && len(result) != 0 || !test.remove && (len(result) != 1 || result[0].ID != 2) {
				t.Fatalf("remove fallback=%t, projected rules=%+v", test.remove, result)
			}
		})
	}
}
