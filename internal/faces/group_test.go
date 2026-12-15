package faces

import "testing"

func TestGroups(t *testing.T) {
	a, b := []float32{1, 0, 0}, []float32{0, 1, 0}
	var g Groups
	g.Add("ana", "Ana", "photo1", a)
	g.Add("bob", "", "photo1", b)
	if id, ok := g.Match(a, nil); !ok || id != "ana" {
		t.Fatal(id, ok)
	}
	if id, ok := g.Match(a, map[string]bool{"ana": true}); ok {
		t.Fatal(id)
	}
	// Split in two, but never in the same photo: joined into the bigger one.
	g.Add("ana", "Ana", "photo2", a)
	g.Add("again", "", "photo3", a)
	if joins := g.Joins(); len(joins) != 1 || joins[0] != (Join{Into: "ana", From: "again"}) {
		t.Fatal(joins)
	}
}
