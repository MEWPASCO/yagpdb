package moderation

// AVARIA: the friendlier replies to moderation commands (see commands/replies_avaria.go).
// The bold line always says plainly what happened, the joke comes after it.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/eventlog"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func init() {
	commands.StyleReply = func(yc *commands.YAGCommand, data *dcmd.Data, text string) *discordgo.MessageEmbed {
		if _, ours := yc.Plugin.(*Plugin); !ours {
			return nil
		}
		e := moderationReply(yc.Name, text)
		if yc.Name == "Reason" && text == "👌" {
			// link to the post that was changed
			if config, err := FetchConfig(data.GuildData.GS.ID); err == nil && config.ActionChannel != 0 {
				e.Description += fmt.Sprintf("\n[Show me](https://discord.com/channels/%d/%d/%d)", data.GuildData.GS.ID, config.ActionChannel, data.Args[0].Int64())
			}
		}
		return e
	}
}

type funnyReply struct {
	match string // start of the plain reply
	color int
	fact  string
	jokes []string
}

// replies to an action on a member, as GenericCmdResp writes them: "🔨 Banned `name` for `1 day`"
var actionReply = regexp.MustCompile("(?s)^\\S+ (.+?) +(`[^`]*`)( for `[^`]+`| indefinitely)?$")

// fact: %s is the member
var actionReplies = []funnyReply{
	{MABanned.Prefix, eventlog.ColorRed, "🔨 %s got banned", []string{"And the crowd goes: ooooh.", "Please exit through the gift shop.", "Thank you for flying with us, goodbye!"}},
	{MAUnbanned.Prefix, eventlog.ColorGreen, "🔓 %s got unbanned", []string{"Second chances are a beautiful thing.", "Welcome back! We kept your seat warm.", "The door is open again, wipe your feet please."}},
	{MAKick.Prefix, eventlog.ColorRed, "👢 %s got kicked", []string{"A gentle boot, with love.", "They may come back once they've had a snack.", "Weeee, there they go!"}},
	{MAMute.Prefix, eventlog.ColorRed, "🔇 %s got muted", []string{"Enjoy the silence.", "Time to practice pantomime.", "Shhh, it's quiet time."}},
	{MAUnmute.Prefix, eventlog.ColorGreen, "🔊 %s got unmuted", []string{"Is this thing on? Yes, it is!", "The voice is back!", "Speak, friend, and enter."}},
	{MATimeoutAdded.Prefix, eventlog.ColorYellow, "⏱️ %s got a timeout", []string{"Have a cookie and a nap.", "A little break never hurt anybody.", "Go drink some water, see you soon!"}},
	{MATimeoutRemoved.Prefix, eventlog.ColorGreen, "⏱️ %s is out of timeout", []string{"Break's over, welcome back!", "Free as a bird!", "Hope the nap was nice."}},
	{MAWarned.Prefix, eventlog.ColorYellow, "⚠️ %s got warned", []string{"A friendly tap on the shoulder.", "Written down in the big book.", "We still like you, promise."}},
}

// other replies; the fact is complete, or empty to show the plain reply itself
var plainReplies = []funnyReply{
	{"You can't report yourself", eventlog.ColorYellow, "🪞 You can't report yourself, silly!", []string{"We do admire the honesty.", "Give yourself a hug instead."}},
	{"User reported to the proper", eventlog.ColorPurple, "🚩 Report delivered!", []string{"The staff is putting on their detective hats.", "Our finest pigeons are carrying it to the staff.", "Thanks for looking out for everybody!"}},
	{"User is not banned", eventlog.ColorYellow, "🤔 They aren't banned!", []string{"Good news: nothing to undo.", "Easiest unban of my life."}},
	{"Member is not timed out", eventlog.ColorYellow, "🤔 They aren't in timeout!", []string{"Already roaming free.", "That was easy."}},
	{"Member not found", eventlog.ColorYellow, "🔍 I can't find that member!", []string{"I even looked under the couch.", "They're really good at hide and seek."}},
	{"Couldn't find the specified role", eventlog.ColorYellow, "🔍 I can't find that role!", []string{"I even looked under the couch.", "Maybe a typo snuck in?"}},
	{"Could not find warning", eventlog.ColorYellow, "", []string{"I flipped through the whole book.", "Maybe it was never there. Spooky."}},
	{"That user already has that role", eventlog.ColorYellow, "🎽 They already have that role!", []string{"Two of the same would look silly.", "It suits them, though."}},
	{"Can't give roles", eventlog.ColorYellow, "", []string{"Nice try, though!", "That shelf is a bit too high."}},
	{"Can't remove roles", eventlog.ColorYellow, "", []string{"Nice try, though!", "That shelf is a bit too high."}},
	{"I didn't make that message", eventlog.ColorYellow, "🤷 I didn't write that message!", []string{"I only edit my own diary."}},
	{"This entry is either too old", eventlog.ColorYellow, "🕰️ I can't edit that one!", []string{"It's either ancient, or you're messing with me."}},
	{"Failed", eventlog.ColorRed, "", []string{"I tripped over a cable, please try again."}},
	{"Something went wrong", eventlog.ColorRed, "", []string{"I tripped over a cable, please try again."}},
}

func moderationReply(cmdName, text string) *discordgo.MessageEmbed {
	if text == "👌" {
		name := strings.ToLower(cmdName)
		switch {
		case name == "reason":
			return commands.ReplyEmbed(eventlog.ColorGreen, "📝 Reason updated!", "History has been rewritten.", "Nobody will ever know. Except the audit log.")
		case strings.Contains(name, "del"):
			return commands.ReplyEmbed(eventlog.ColorGreen, "🧽 Warning removed!", "Squeaky clean.", "What warning? I saw nothing.")
		case strings.Contains(name, "edit"):
			return commands.ReplyEmbed(eventlog.ColorGreen, "📝 Warning updated!", "My handwriting was awful anyway.", "Fresh ink, still drying.")
		}
		return commands.ReplyEmbed(eventlog.ColorGreen, "👌 Done!")
	}

	if m := actionReply.FindStringSubmatch(text); m != nil {
		what, member, duration := m[1], m[2], m[3]
		for _, r := range actionReplies {
			if what == r.match {
				return commands.ReplyEmbed(r.color, fmt.Sprintf(r.fact, member)+duration, r.jokes...)
			}
		}
		if role, ok := strings.CutPrefix(what, "Gave the role "); ok {
			role = strings.TrimSuffix(role, " to")
			return commands.ReplyEmbed(eventlog.ColorBlue, fmt.Sprintf("🎽 %s got the role `%s`%s", member, role, duration), "Looking sharp!", "Wear it with pride.", "Fits like a glove.")
		}
		if role, ok := strings.CutPrefix(what, "Removed the role "); ok {
			role = strings.TrimSuffix(role, " from")
			return commands.ReplyEmbed(eventlog.ColorBlue, fmt.Sprintf("🧺 %s lost the role `%s`", member, role), "Off to the laundry with it.", "Back on the shelf it goes.")
		}
	}

	var warnings, messages int
	if n, _ := fmt.Sscanf(text, "Deleted %d warnings.", &warnings); n == 1 && strings.HasSuffix(text, "warnings.") {
		return commands.ReplyEmbed(eventlog.ColorGreen, fmt.Sprintf("🧽 Warnings cleared: %d", warnings), "A fresh start! Smells like lemon.", "Clean slate, sparkling even.")
	}
	if n, _ := fmt.Sscanf(text, "Deleted %d", &messages); n == 1 && cmdName == "Clean" {
		return commands.ReplyEmbed(eventlog.ColorGreen, "🧹 "+text, "You could eat off this floor.", "Sweep sweep, all tidy!")
	}

	for _, r := range plainReplies {
		if strings.HasPrefix(text, r.match) {
			fact := r.fact
			if fact == "" {
				fact = text
			}
			return commands.ReplyEmbed(r.color, fact, r.jokes...)
		}
	}

	// anything else keeps its own words, just in the same kind of box
	return &discordgo.MessageEmbed{Color: eventlog.ColorBlue, Description: text}
}
