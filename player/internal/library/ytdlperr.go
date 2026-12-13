package library

import "strings"

// friendly turns yt-dlp's error output into one plain sentence for the UI.
// verb is what failed ("play" or "download"). The raw text belongs in the log.
func friendly(raw, verb string) string {
	s := strings.ToLower(raw)
	has := func(subs ...string) bool {
		for _, sub := range subs {
			if strings.Contains(s, sub) {
				return true
			}
		}
		return false
	}
	switch {
	case has("not a bot", "sign in to confirm", "http error 403", "http error 429", "too many requests",
		"po token", "rate-limited", "rate limited", "requested format is not available"):
		return "YouTube didn't let this song " + verb + " right now. Try again in a minute, or pick another song."
	case has("video unavailable", "private video", "has been removed", "not available", "members-only",
		"join this channel", "age-restricted", "inappropriate for some users", "copyright", "premieres in"):
		return "This song isn't available on YouTube. Pick another song."
	case has("getaddrinfo", "failed to resolve", "name or service not known", "nodename nor servname",
		"timed out", "unable to connect", "connection refused", "connection reset", "network is unreachable",
		"no connection could be made", "errno 11001", "unable to download webpage", "ssl"):
		return "Couldn't reach YouTube. Check your internet connection, then try again."
	case has("no space left", "errno 28", "not enough space"):
		return "Your computer is out of space, so this song couldn't be saved."
	}
	return "This song couldn't " + verb + " right now. Try again later, or pick another song."
}
