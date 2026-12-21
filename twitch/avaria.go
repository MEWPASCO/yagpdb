package twitch

import "github.com/nicklaw5/helix/v2"

// profileImageURL gets the streamer's profile picture, for {{.Avatar}} in the custom
// announcement. Empty if Twitch doesn't answer; the announcement goes out either way.
func (p *Plugin) profileImageURL(twitchUserID string) string {
	if p.HelixClient == nil || twitchUserID == "" {
		return ""
	}
	if err := p.RefreshAccessToken(); err != nil {
		return ""
	}
	resp, err := p.HelixClient.GetUsers(&helix.UsersParams{IDs: []string{twitchUserID}})
	if err != nil {
		logger.WithError(err).WithField("twitch_user", twitchUserID).Warn("failed getting the profile picture")
		return ""
	}
	if len(resp.Data.Users) == 0 {
		return ""
	}
	return resp.Data.Users[0].ProfileImageURL
}
