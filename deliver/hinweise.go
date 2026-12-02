package deliver

import (
	"fmt"

	"github.com/tokenlore/tokenlore/state"
)

// MsgHeldForServer nennen sync, status und der Sessionstart, wenn die Lieferung vor Zeilen anhält, die der Server
// noch nicht annimmt (Merkmal request_details fehlt).
const MsgHeldForServer = "Your tokenlore server doesn't know the newer data from Claude Code yet (such as API errors). Your numbers from that point on are waiting here. Have the server updated; then the rest is sent at the next sync."

// Notices sind die Hinweise zum letzten Abgleich, für status und den Sessionstart. Die des Servers nennen nur
// Anzahlen: wem die Anfragen gehören oder welches Gerät die Tage hat, sagt der Server nie.
func Notices(stat *state.Status) []string {
	var out []string
	if stat.HeldForServer {
		out = append(out, MsgHeldForServer)
	}
	if n := stat.LastKnown; n > 0 {
		out = append(out, fmt.Sprintf("%s already on the server and not counted twice.",
			plural(n, "1 request was", fmt.Sprintf("%d requests were", n))))
	}
	if n := stat.LastElsewhere; n > 0 {
		out = append(out, fmt.Sprintf("%s already with another user and %s there, not for you. New work on this computer counts normally.",
			plural(n, "1 request was", fmt.Sprintf("%d requests were", n)), plural(n, "counts", "count")))
	}
	if n := stat.LastLegacyRejected; n > 0 {
		out = append(out, fmt.Sprintf("The server did not accept %s from before pairing because another device there has exactly the same numbers. %s not be sent again until you pair again.",
			plural(n, "1 day", fmt.Sprintf("%d days", n)), plural(n, "It will", "They will")))
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
