package mail

import (
	"fmt"
	"net/mail"

	"app/models"
)

// RsvpReceived tells an organiser that a guest answered. It goes only to the event's owner,
// an address the app already holds, never to one typed into the form.
func RsvpReceived(organiser *models.User, event *models.Event, rsvp *models.Rsvp, appURL string) Message {
	answer := map[string]string{"yes": "is coming", "no": "can't come"}[rsvp.Response]
	return Message{
		Type:    "rsvp-received",
		To:      mail.Address{Name: organiser.Name, Address: organiser.Email},
		Subject: fmt.Sprintf("New RSVP (%s) for %s", rsvp.Response, shorten(event.Title, 60)),
		Text: fmt.Sprintf("Hello %s,\n\n%s (%s) %s to %s on %s.\n\nSee everyone who has answered:\n%s/events/%d\n",
			organiser.Name, rsvp.Name, rsvp.Email, answer, event.Title, event.DateString(), appURL, event.ID),
	}
}

// shorten cuts s to n characters, so an encoded Subject stays within the line limit (the
// standard library doesn't fold long headers).
func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
