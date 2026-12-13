package library

import (
	"strings"
	"testing"
)

func TestFriendly(t *testing.T) {
	for raw, want := range map[string]string{
		"[youtube] jGMnMhXRntU: Sign in to confirm you're not a bot. This helps protect our community. Use --cookies-from-browser": "didn't let this song play",
		"ERROR: unable to download video data: HTTP Error 403: Forbidden":                                                          "didn't let this song play",
		"[youtube] abc: Video unavailable. This video has been removed by the uploader":                                            "isn't available",
		"[youtube] abc: Private video. Sign in if you've been granted access":                                                      "isn't available",
		"Unable to download webpage: <urlopen error [Errno 11001] getaddrinfo failed>":                                             "internet connection",
		"[Errno 28] No space left on device":                                                                                       "out of space",
		"something new and strange":                                                                                                "couldn't play right now",
	} {
		got := friendly(raw, "play")
		if !strings.Contains(got, want) {
			t.Errorf("friendly(%q) = %q, want it to contain %q", raw, got, want)
		}
		if strings.ContainsAny(got, "[]:") || strings.Contains(got, "yt-dlp") {
			t.Errorf("friendly(%q) = %q leaks tool output", raw, got)
		}
	}
}
