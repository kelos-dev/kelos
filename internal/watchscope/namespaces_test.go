package watchscope

import "testing"

func TestNamespaces(t *testing.T) {
	var n Namespaces
	if !n.Allows("outside") {
		t.Fatal("omitted flag should watch all namespaces")
	}
	if err := n.Set("team-a,team-b"); err != nil {
		t.Fatal(err)
	}
	if n.String() != "team-a,team-b" || !n.Allows("team-a") || !n.Allows("team-b") || n.Allows("outside") || n.Allows("") {
		t.Fatalf("unexpected namespace selection %v", n)
	}
	for _, bad := range []string{"", "a,", "a,,b", "a,a", "*", "team.A", "a, b"} {
		if err := n.Set(bad); err == nil {
			t.Errorf("accepted invalid namespaces %q", bad)
		}
	}
}
