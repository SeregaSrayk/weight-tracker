package notify

import (
	"git.sr.ht/~jackmordaunt/go-toast/v2"
)

const toastAppID = "Weight Tracker"

// Send shows a Windows toast notification.
func Send(title, body string) error {
	n := toast.Notification{
		AppID: toastAppID,
		Title: title,
		Body:  body,
	}
	return n.Push()
}
