package commands

import (
	"strings"
	"testing"
)

func TestProblemEmbed(t *testing.T) {
	usage := "```\nreason <message-id:Whole number> <reason:Text>\n```"
	cases := []struct{ text, start, contains string }{
		{usage + "\nInvalid arguments provided: Not enough arguments passed", "**🧩 Something's missing there!**\n", "Here's how it works:\n" + usage},
		{"\nInvalid arguments provided: channel not found", "**🧩 Channel not found**\n", ""},
		{"Unable to run the command: can't use that", "**🙈 Whoops, can't do that!**\n", "\nCan't use that"},
		{"I am missing permissions to run this command, Discord responded with: Missing Access", "**🔌 Oops, I tripped over a cable!**\n", "Missing Access"},
	}
	for _, c := range cases {
		e := problemEmbed(c.text)
		if e == nil || !strings.HasPrefix(e.Description, c.start) || !strings.Contains(e.Description, c.contains) {
			t.Errorf("%q: got %+v", c.text, e)
		}
	}
	if e := problemEmbed("🔨 Banned `x`"); e != nil {
		t.Errorf("a normal reply is no problem: %+v", e)
	}
}
