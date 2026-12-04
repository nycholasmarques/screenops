package services

// EventShowPage is emitted with a ShowPage when the main window is brought
// up from outside the UI (notification-area menu, second launch),
// so the frontend can switch page and show why.
const EventShowPage = "app:show-page"

// ShowPage asks the main window to show a page and, optionally, a message.
type ShowPage struct {
	Page   string     `json:"page,omitempty"` // dashboard | displays | profiles | settings; "" keeps the current page
	Error  string     `json:"error,omitempty"`
	Detail *ErrorInfo `json:"detail,omitempty"`
}

// ShowPageForError builds the ShowPage for a failed action started outside
// the UI: profiles that need a choice go to the Profiles screen.
func ShowPageForError(page string, err error) ShowPage {
	d := Describe(err)
	return ShowPage{Page: page, Error: err.Error(), Detail: &d}
}
