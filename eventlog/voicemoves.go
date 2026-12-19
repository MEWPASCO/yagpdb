package eventlog

import (
	"sync"
	"time"
)

// Discord's audit log says "X moved 1 member to channel Y" but not who. The voice state
// update says "member Z is now in channel Y" but not who did it. We hold the voice log for
// a moment and pair the two: a move/disconnect entry is noted here by the audit handler,
// and the voice handler claims it when the channel matches.

const pairWait = 2500 * time.Millisecond

type pendingMove struct {
	channelID int64 // 0 for disconnects
	actorID   int64
	left      int // how many members this entry still covers
	at        time.Time
}

var (
	movesMu sync.Mutex
	moves   = map[int64][]*pendingMove{} // guild -> recent entries
)

func noteMove(guildID, channelID, actorID int64, count int) {
	if count < 1 {
		count = 1
	}
	movesMu.Lock()
	defer movesMu.Unlock()
	moves[guildID] = append(prune(moves[guildID]), &pendingMove{channelID: channelID, actorID: actorID, left: count, at: time.Now()})
}

// claimMove returns who moved (or disconnected, channelID 0) a member into channelID, or 0.
func claimMove(guildID, channelID int64) int64 {
	movesMu.Lock()
	defer movesMu.Unlock()
	list := prune(moves[guildID])
	moves[guildID] = list
	for _, m := range list {
		if m.channelID == channelID && m.left > 0 {
			m.left--
			return m.actorID
		}
	}
	return 0
}

func prune(list []*pendingMove) []*pendingMove {
	out := list[:0]
	for _, m := range list {
		if m.left > 0 && time.Since(m.at) < 15*time.Second {
			out = append(out, m)
		}
	}
	return out
}

// ---- generator hops ----
//
// Joining a "join to create" channel (Astro's VC-Generator) gives two voice events a
// second apart: you join the generator, then the bot moves you into your new channel.
// A join/switch is held for hopWait; if the member is moved out of that channel by
// someone else meanwhile, both are posted as one entry ("via VC-Generator").

const hopWait = 4 * time.Second

type voiceHop struct {
	from, to       int64
	fromRef, toRef string
	taken          bool
}

var (
	hopsMu sync.Mutex
	hops   = map[[2]int64]*voiceHop{} // guild, user -> last self-made join/switch
)

func holdHop(guildID, userID int64, h *voiceHop) {
	hopsMu.Lock()
	hops[[2]int64{guildID, userID}] = h
	hopsMu.Unlock()
}

// releaseHop reports whether h should still be posted on its own (nobody merged it).
func releaseHop(guildID, userID int64, h *voiceHop) bool {
	hopsMu.Lock()
	defer hopsMu.Unlock()
	key := [2]int64{guildID, userID}
	if hops[key] == h {
		delete(hops, key)
	}
	return !h.taken
}

// takeHop returns the held join/switch into channelID, if there is one, and marks it merged.
func takeHop(guildID, userID, channelID int64) *voiceHop {
	hopsMu.Lock()
	defer hopsMu.Unlock()
	key := [2]int64{guildID, userID}
	h := hops[key]
	if h == nil || h.taken || h.to != channelID {
		return nil
	}
	h.taken = true
	delete(hops, key)
	return h
}
