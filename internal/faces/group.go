package faces

import (
	"cmp"
	"slices"
)

// Groups sorts faces into people, in memory.
type Groups struct {
	people []*person
	photos map[string]map[string]bool // by person
}

// Join is two people who are the same individual.
type Join struct{ Into, From string }

// Add counts a face that is of the person id.
func (g *Groups) Add(id, name, photoID string, embedding []float32) {
	if g.photos == nil {
		g.photos = map[string]map[string]bool{}
	}
	if g.photos[id] == nil {
		g.photos[id] = map[string]bool{}
		g.people = append(g.people, &person{id: id, name: name, centroid: embedding, samples: 1})
	} else {
		for _, p := range g.people {
			if p.id == id {
				p.centroid = Merge(p.centroid, p.samples, embedding)
				p.samples++
			}
		}
	}
	g.photos[id][photoID] = true
}

// Match returns who the face is, among the people not in skip.
func (g *Groups) Match(embedding []float32, skip map[string]bool) (string, bool) {
	best, similarity := bestPerson(g.people, embedding, skip)
	if best == nil || similarity < faceMatchThreshold {
		return "", false
	}
	return best.id, true
}

// Joins returns the people to merge, the bigger one keeping its id. Like
// MergeSimilarPeople, it never joins people that appear together in a photo or
// that have different names.
func (g *Groups) Joins() []Join {
	slices.SortStableFunc(g.people, func(a, b *person) int { return cmp.Compare(b.samples, a.samples) })
	var joins []Join
	gone := map[string]bool{}
	for i, a := range g.people {
		if gone[a.id] {
			continue
		}
	next:
		for _, b := range g.people[i+1:] {
			if gone[b.id] || Similarity(a.centroid, b.centroid) < personMergeThreshold {
				continue
			}
			if a.name != "" && b.name != "" && a.name != b.name {
				continue
			}
			for photo := range g.photos[b.id] {
				if g.photos[a.id][photo] {
					continue next
				}
			}
			a.centroid = weightedCentroid(a, b)
			a.samples += b.samples
			a.name = cmp.Or(a.name, b.name)
			for photo := range g.photos[b.id] {
				g.photos[a.id][photo] = true
			}
			gone[b.id] = true
			joins = append(joins, Join{Into: a.id, From: b.id})
		}
	}
	g.people = slices.DeleteFunc(g.people, func(p *person) bool { return gone[p.id] })
	return joins
}
