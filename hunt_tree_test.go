package gin

import (
	"testing"
)

// findCaseInsensitivePath must only return paths the tree can
// actually serve, and must find routes below a param node even when
// the param's first child does not match.
func TestFindCaseInsensitivePathParamChildren(t *testing.T) {
	tree := &node{}
	routes := []string{
		"/info/:user/public",
		"/info/:user/project/:project",
	}
	for _, route := range routes {
		tree.addRoute(route, fakeHandler(route))
	}

	// "/info/0" is not a registered route: the lookup must not
	// recommend a redirect to it.
	if out, found := tree.findCaseInsensitivePath("/INFO/0/", true); found && string(out) == "/info/0" {
		t.Fatalf("recommended redirect to unserved path %q", out)
	}

	// The param node has two static children; the lookup must try
	// all of them, not only the first one.
	if out, found := tree.findCaseInsensitivePath("/INFO/0/PROJECT/go", true); !found || string(out) != "/info/0/project/go" {
		t.Fatalf("findCaseInsensitivePath = %q, %v; want %q, true", out, found, "/info/0/project/go")
	}

	// Trimming a trailing slash below a param node is only valid
	// when the param node itself has a handler.
	tree2 := &node{}
	for _, route := range []string{"/info/:user", "/info/:user/public"} {
		tree2.addRoute(route, fakeHandler(route))
	}
	if out, found := tree2.findCaseInsensitivePath("/INFO/0/", true); !found || string(out) != "/info/0" {
		t.Fatalf("findCaseInsensitivePath = %q, %v; want %q, true", out, found, "/info/0")
	}
}

// A trailing-slash recommendation must point at a served route:
// getValue reported tsr for "/info//" although neither "/info/" nor
// "/info" is registered (httprouter-style segment nodes confused the
// unmatched-node check).
func TestGetValueTSRRecommendations(t *testing.T) {
	tree := &node{}
	routes := []string{
		"/hi",
		"/x",
		"/x/y",
		"/info/:user/public",
		"/info/:user/project/:project",
	}
	for _, route := range routes {
		tree.addRoute(route, fakeHandler(route))
	}

	var skipped []skippedNode
	if v := tree.getValue("/info//", nil, &skipped, false); v.tsr {
		t.Fatal("tsr for /info// recommends /info/, which is not served")
	}

	skipped = nil
	if v := tree.getValue("/hi/", nil, &skipped, false); !v.tsr {
		t.Fatal("tsr for /hi/ should recommend /hi")
	}

	skipped = nil
	if v := tree.getValue("/hi", nil, &skipped, false); v.tsr {
		t.Fatal("tsr for /hi (already served) should not be set")
	}

	// Regression: a param route must not recommend a trimmed path
	// whose param value would be empty.
	ptree := &node{}
	ptree.addRoute("/search/:query", fakeHandler("/search/:query"))
	skipped = nil
	if v := ptree.getValue("/search//", nil, &skipped, false); v.tsr {
		t.Fatal("tsr for /search// recommends /search/, which is not served")
	}

	skipped = nil
	if v := ptree.getValue("/search/foo/", nil, &skipped, false); !v.tsr {
		t.Fatal("tsr for /search/foo/ should recommend /search/foo")
	}
}

// Regression: wildcard/static separator nodes with no handler must
// not recommend trimming to an unserved path.
func TestGetValueTSRSeparatorNodes(t *testing.T) {
	tree := &node{}
	for _, r := range []string{"/admin", "/admin/:category", "/admin/:category/:page"} {
		tree.addRoute(r, fakeHandler(r))
	}
	var skipped []skippedNode
	if v := tree.getValue("/admin//", nil, &skipped, false); v.tsr {
		t.Fatal("tsr for /admin// recommends /admin/, which is not served")
	}
	skipped = nil
	if v := tree.getValue("/admin/", nil, &skipped, false); !v.tsr {
		t.Fatal("tsr for /admin/ should recommend /admin")
	}
}

// Regression: a case-insensitive match found only through a
// wildcard branch must not be recommended when static-priority
// routing cannot serve it (redirect to a 404 or to the same URL).
func TestFindCaseInsensitivePathShadowed(t *testing.T) {
	tree := &node{}
	for _, r := range []string{"/posts/:b/:c", "/posts/b/:c/d/"} {
		tree.addRoute(r, fakeHandler(r))
	}
	if out, ok := tree.findCaseInsensitivePath("/POSTS/B/0/", true); ok {
		t.Fatalf("recommended %q, which the router does not serve", out)
	}
	if out, ok := tree.findCaseInsensitivePath("/posts/b/0", false); ok {
		t.Fatalf("recommended %q, which redirects to the same unserved URL", out)
	}
	// Positive control: a served correction is still recommended.
	if _, ok := tree.findCaseInsensitivePath("/POSTS/X/0", true); !ok {
		t.Fatal("/POSTS/X/0 should still correct to /posts/x/0")
	}
}
