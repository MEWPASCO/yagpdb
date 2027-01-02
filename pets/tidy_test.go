package pets

import (
	"maps"
	"testing"
)

func TestSortOut(t *testing.T) {
	c := func(name string, ping bool) oldCard { return oldCard{name: name, ping: ping} }
	for i, x := range []struct {
		cards        []oldCard
		stable       []string
		keep         []int
		live, shrunk int
	}{
		{nil, nil, nil, -1, -1},
		{[]oldCard{c("Luna", false)}, nil, []int{0}, 0, -1},
		{[]oldCard{c("Luna", false), c("Luna", false), c("Luna", false)}, nil, []int{0}, 0, -1},
		{[]oldCard{c("Luna", false), c("Luna", true), c("Luna", true)}, nil, []int{0}, 0, 1}, // only the last ping
		{[]oldCard{c("Luna", true), c("Luna", true)}, nil, []int{0}, 0, -1},
		{[]oldCard{c("Fishing", false), c("Luna", false)}, nil, []int{0}, 0, -1},
		{[]oldCard{c("Luna", false), c("Pip", false), c("pip", false), c("Luna", false)}, []string{"Pip"}, []int{0, 1}, 0, -1},
		{[]oldCard{c("Pip", false), c("Luna", false), c("Pip", false)}, []string{"Pip"}, []int{0, 1}, 1, -1}, // nobody loses a pet
		{[]oldCard{c("Pip", false)}, []string{"Pip"}, []int{0}, -1, -1},
	} {
		keep, live, shrunk := sortOut(x.cards, x.stable)
		maps.DeleteFunc(keep, func(_ int, k bool) bool { return !k })
		ok := len(keep) == len(x.keep) && live == x.live && shrunk == x.shrunk
		for _, k := range x.keep {
			ok = ok && keep[k]
		}
		if !ok {
			t.Errorf("%d: %v %d %d", i, keep, live, shrunk)
		}
	}
}

func TestWithNewer(t *testing.T) {
	cards := []oldCard{{liveMessage: liveMessage{id: 1}}, {liveMessage: liveMessage{id: 3}}, {liveMessage: liveMessage{id: 2}}}
	if got := withNewer(cards, []liveMessage{{id: 3}}); len(got) != 3 || got[0].id != 3 || got[2].id != 1 {
		t.Error(got)
	}
	if got := withNewer(cards, []liveMessage{{id: 9}, {id: 3}}); len(got) != 4 || got[0].id != 9 {
		t.Error(got)
	}
}

func TestPing(t *testing.T) {
	for _, w := range []waitingPing{{1, 2, true}, {1, 2, false}} {
		if parsePing(w.String()) != w {
			t.Error(w)
		}
	}
	if parsePing("") != (waitingPing{}) || parsePing("x:1:true") != (waitingPing{}) {
		t.Error("that's no ping")
	}
}
