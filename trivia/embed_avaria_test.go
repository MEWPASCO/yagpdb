package trivia

import (
	"strings"
	"testing"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func TestTriviaEmbedLayout(t *testing.T) {
	q := &TriviaQuestion{Question: "What is up?", Answer: "The sky", Category: "Nature", Difficulty: "easy", Options: []string{"The floor", "The sky"}}
	s := &triviaSession{Question: q, optionEmojis: []string{"🇦", "🇧"}}
	s.SelectedOptions = append(s.SelectedOptions, &pickedOption{User: &discordgo.User{ID: 5}, Option: 1})
	for _, ended := range []bool{false, true} {
		s.ended = ended
		e := s.buildEmbed()
		t.Log(e.Title + "\n" + e.Description)
		if len(e.Fields) != 0 || !strings.HasPrefix(e.Description, "## What is up?\n🇦") || !strings.Contains(e.Description, "<@5>") {
			t.Errorf("ended %v: %+v", ended, e)
		}
		if ended != strings.Contains(e.Description, "~~The floor~~") || !strings.Contains(e.Description, "**The sky**") {
			t.Errorf("ended %v, wrong answers: %s", ended, e.Description)
		}
	}
}
