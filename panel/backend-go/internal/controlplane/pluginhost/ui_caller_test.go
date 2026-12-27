package pluginhost

import "testing"

func TestActiveUICallerOnlyProjectsPublishedIdentity(t *testing.T) {
	c := Candidate{InstanceID: "instance", IncarnationID: "runtime", ResourceGroupID: "default",
		Identity: Identity{Generation: "new", PluginID: "waf", Scopes: []string{"policy.control"}},
		Grants:   []string{"policy.control"}, Config: []byte("private"), LogSecrets: []string{"private"},
		Endpoint: Endpoint{Cookie: "private"}, Environment: []string{"private"}}
	inst := &Instance{ID: c.InstanceID, Generation: c.Identity.Generation, candidate: c, State: "healthy"}
	h := &Host{active: map[string]*Instance{c.InstanceID: inst}}
	view, ok := h.ActiveUICaller("instance", "new")
	if !ok || view.IncarnationID != c.IncarnationID || len(view.Config) != 0 || len(view.LogSecrets) != 0 || view.Endpoint.Cookie != "" || len(view.Environment) != 0 {
		t.Fatal("unexpected access projection")
	}
	view.Grants[0] = "changed"
	view.Identity.Scopes[0] = "changed"
	if c.Grants[0] == "changed" || c.Identity.Scopes[0] == "changed" {
		t.Fatal("caller could mutate published authority")
	}
	if _, ok := h.ActiveUICaller("instance", "old"); ok {
		t.Fatal("inactive generation returned")
	}
	inst.State = "stopping"
	if _, ok := h.ActiveUICaller("instance", "new"); ok {
		t.Fatal("stopping generation returned")
	}
}
