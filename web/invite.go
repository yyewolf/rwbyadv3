package web

import "net/http"

// inviteURL is the bot's OAuth authorize link for the running application.
func inviteURL(applicationID string) string {
	return "https://discord.com/oauth2/authorize?client_id=" + applicationID + "&scope=bot+applications.commands"
}

// inviteHandler redirects to the bot's invite for the running client's
// application id: preprod runs its own Discord application, so the id must
// come from the client at request time. Without a client there is nothing to
// invite, so the landing takes over.
func (w *WebApp) inviteHandler() http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		if w.deps == nil || w.deps.Client == nil {
			http.Redirect(rw, r, "/", http.StatusTemporaryRedirect)
			return
		}
		http.Redirect(rw, r, inviteURL(w.deps.Client.ApplicationID.String()), http.StatusFound)
	}
}
