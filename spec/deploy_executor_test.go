package spec

import "testing"

// TestEmitOptsFromResolveTargetAdd_ParentNode pins the host-side completion of the final
// EmitOpts: the node directly above the target in the ancestor chain must reach EmitOpts, because
// the nested overlay prep projects exactly that node's local volume placements onto the parent
// image's label (D-VOL-1/D-VOL-2). The plugin cannot send a live node; the host's wire-safe
// ancestor copies are the form it carries.
func TestEmitOptsFromResolveTargetAdd_ParentNode(t *testing.T) {
	ancestors := []DeployNode{
		{Image: "grandparent"},
		{Image: "parent", Volume: []DeployVolume{{Name: "project", Type: "bind", Host: "/srv/project"}}},
	}
	req := DeployResolveTargetAddRequest{AncestorPaths: []string{"grandparent", "parent"}, AncestorNodes: ancestors}

	got := EmitOptsFromResolveTargetAdd(req, nil)
	if got.ParentNode == nil {
		t.Fatalf("ParentNode is nil; the immediate parent must be carried")
	}
	if got.ParentNode.Image != "parent" {
		t.Errorf("ParentNode.Image = %q, want the immediate parent %q", got.ParentNode.Image, "parent")
	}
	if len(got.ParentNode.Volume) != 1 || got.ParentNode.Volume[0].Host != "/srv/project" {
		t.Errorf("ParentNode volumes = %+v, want the parent's project placement", got.ParentNode.Volume)
	}
	// The carried node must be a COPY — scalar fields and the Volume slice's backing both,
	// because the reader projects the placements.
	req.AncestorNodes[1].Image = "mutated"
	req.AncestorNodes[1].Volume[0].Host = "/mutated"
	if got.ParentNode.Image != "parent" {
		t.Errorf("ParentNode.Image aliases the request slice: now %q", got.ParentNode.Image)
	}
	if got.ParentNode.Volume[0].Host != "/srv/project" {
		t.Errorf("ParentNode.Volume aliases the request slice: now %q", got.ParentNode.Volume[0].Host)
	}

	if got := EmitOptsFromResolveTargetAdd(DeployResolveTargetAddRequest{}, nil); got.ParentNode != nil {
		t.Errorf("a root add has no parent node, got %+v", got.ParentNode)
	}
}
