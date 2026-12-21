package eventlog

// The big title is a short sentence: the name of whoever is on top, then what happened.
// actor: the one on top did it ("Name created a channel").
// subject: it happened to the one on top ("Name got banned").
// A phrase starting with ' is put right after the name ("Name's message was deleted").
// Titles missing here, or an empty phrase, fall back to "Name · Title".
type titlePhrase struct{ actor, subject string }

var titlePhrases = map[string]titlePhrase{
	// messages
	"Message Edited":   {"edited a message", "edited a message"},
	"Message Deleted":  {"'s message was deleted", "'s message was deleted"},
	"Message Pinned":   {"pinned a message", "had a message pinned"},
	"Message Unpinned": {"unpinned a message", "had a message unpinned"},

	// members
	"Member Joined":        {"joined the server", "joined the server"},
	"Member Left":          {"left the server", "left the server"},
	"Member Kicked":        {"kicked a member", "got kicked"},
	"Members Pruned":       {"pruned inactive members", ""},
	"Member Banned":        {"banned a member", "got banned"},
	"Member Unbanned":      {"unbanned a member", "got unbanned"},
	"Member Updated":       {"updated a member", "had their profile updated"},
	"Member Roles Updated": {"changed a member's roles", "had their roles changed"},
	"Member Timed Out":     {"timed out a member", "got timed out"},
	"Bot Added":            {"added a bot", "was added to the server"},

	// voice
	"Voice Joined":         {"joined a voice channel", "joined a voice channel"},
	"Voice Left":           {"left a voice channel", "left a voice channel"},
	"Voice Switched":       {"switched voice channels", "switched voice channels"},
	"Member Moved":         {"moved a member", "was moved to another voice channel"},
	"Member Disconnected":  {"disconnected a member", "was disconnected from voice"},
	"Members Moved":        {"moved members", ""},
	"Members Disconnected": {"disconnected members", ""},

	// server
	"Server Updated":              {"updated the server", ""},
	"Channel Created":             {"created a channel", ""},
	"Channel Updated":             {"updated a channel", ""},
	"Channel Deleted":             {"deleted a channel", ""},
	"Channel Permissions Added":   {"changed channel permissions", ""},
	"Channel Permissions Updated": {"changed channel permissions", ""},
	"Channel Permissions Removed": {"changed channel permissions", ""},
	"Role Created":                {"created a role", ""},
	"Role Updated":                {"updated a role", ""},
	"Role Deleted":                {"deleted a role", ""},
	"Emoji Added":                 {"added an emoji", ""},
	"Emoji Updated":               {"updated an emoji", ""},
	"Emoji Removed":               {"removed an emoji", ""},
	"Sticker Added":               {"added a sticker", ""},
	"Sticker Removed":             {"removed a sticker", ""},
	"Webhook Created":             {"created a webhook", ""},
	"Webhook Deleted":             {"deleted a webhook", ""},
	"Invite Created":              {"created an invite", ""},
	"Invite Deleted":              {"deleted an invite", ""},
	"Thread Created":              {"created a thread", ""},
	"Thread Deleted":              {"deleted a thread", ""},
	"Integration Added":           {"added an integration", ""},
	"Integration Removed":         {"removed an integration", ""},
}

// titleRest is what follows the name in the big title.
func titleRest(title, phrase string) string {
	switch {
	case phrase == "":
		return " · " + title
	case phrase[0] == '\'':
		return phrase
	}
	return " " + phrase
}
