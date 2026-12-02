package deliver

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tokenlore/tokenlore/source/claudecode"
	"github.com/tokenlore/tokenlore/state"
)

// MsgOtherDevice meldet Abgleich, status und Sessionstart, wenn dieser Ordner auf diesem Rechner nicht zur
// Kopplung passt. Dann geht gar nichts an den Server.
const MsgOtherDevice = "This folder comes from another computer or another pairing and sends nothing until you pair it again."

// MsgNoMachine meldet status, wenn die Systemkennung des Rechners nicht lesbar ist: Geliefert wird trotzdem,
// nur prüfen lässt sich der Rechner nicht.
const MsgNoMachine = "This computer's system ID can't be read, so there is no way to check whether the folder comes from another computer."

// MsgSignKeyMissing melden Abgleich, status und Sessionstart, wenn der private Signaturschlüssel fehlt, unbrauchbar ist
// oder nicht zum gemerkten öffentlichen Teil passt. Dann geht nichts an den Server; erst das Koppeln erzeugt einen neuen.
const MsgSignKeyMissing = "Signing key is missing, please pair again."

// MsgServerTooOld melden Abgleich, status und Sessionstart statt MsgSignKeyMissing, wenn der Server
// GET /api/plugin/info nicht kennt (404): Er ist älter als dieses Plugin, Neukoppeln scheitert dort. So trifft es ein
// Gerät, das ein Plugin ohne Signaturschlüssel gekoppelt hat, bis der Betreiber den Server aktualisiert.
const MsgServerTooOld = "Your tokenlore server is older than this plugin. Its operator needs to update it; after that, pair once more. Your numbers wait here until then."

// MsgSignKeyTaken melden Abgleich, status und Sessionstart, wenn der Server eine Signatur keinem Schlüssel des Geräts
// zuordnen kann (400 mit reason sign_key_unknown): Meist hat ein anderes Gerät den Schlüssel beim Koppeln übernommen,
// weil der neueste Besitznachweis gewinnt. Erst erneutes Koppeln holt ihn zurück.
const MsgSignKeyTaken = "The server no longer knows this device's signing key, usually because another device took it over when pairing; this device sends nothing until you pair it again."

// ForeignMessage nennen Abgleich, connect und status, wenn n ältere Archivzeilen nicht mitgehen, weil der Server ihren
// früheren Signaturschlüssel einem anderen Gerät zuordnet. Neue Zeilen liefert das Gerät weiter. Der Ausweg: beide
// Geräte auf der Webseite zusammenlegen, dann gehört der Schlüssel diesem; erst das nächste Koppeln setzt
// sign_keys_refused und geliefert.json zurück, und die Zeilen gehen mit.
func ForeignMessage(n int) string {
	return ForeignLead(n) + " Any of them not yet sent are missing there. New numbers are still sent. If the other device is this same computer, merge both on the website under Settings → \"Devices & accounts\" and then pair this device again; then they are sent too."
}

// ForeignLead ist der erste Satz von ForeignMessage; kurz genug für die Liste der Warnungen, die Texte kürzt.
func ForeignLead(n int) string {
	what := fmt.Sprintf("%d older archive lines are", n)
	if n == 1 {
		what = "1 older archive line is"
	}
	return what + " not sent to the server; their earlier signing key belongs to another device there."
}

var errOtherDevice = errors.New(MsgOtherDevice)

// DeviceCheck ist das Ergebnis von CheckDevice.
type DeviceCheck struct {
	Mismatch  bool // Kennung oder Rechner passt nicht zur Kopplung: nichts liefern
	NoMachine bool // Systemkennung nicht lesbar: liefern, aber warnen
}

// CheckDevice prüft vor jedem Liefern, ob dieser Ordner auf diesem Rechner zur Kopplung passt. paired ist die
// Kennung, mit der gekoppelt wurde (leer: nichts zu vergleichen), machine der Hash der Systemkennung (leer:
// nicht lesbar). Eine kaputte Kennungsdatei ohne Kopie im Merkzettel zählt als fremde Kennung und sperrt. Scheitert
// schon das Lesen der Datei (etwa fehlende Rechte), entscheidet die Kopie im Merkzettel über den Rechner; der
// Abgleich meldet den Lesefehler als Warnung.
func CheckDevice(configDir string, st *state.State, paired, machine string) DeviceCheck {
	c := DeviceCheck{NoMachine: machine == ""}
	ic, err := claudecode.CheckIdentity(configDir, st.Identity, paired)
	if err != nil {
		c.Mismatch = st.Identity != nil && claudecode.MachineConflict(*st.Identity, machine)
		return c
	}
	c.Mismatch = ic.Changed || (ic.Known && claudecode.MachineConflict(ic.Current, machine))
	return c
}

// RepairSteps nennt die Schritte zum Neukoppeln. server ist die Adresse aus der gespeicherten Verbindung.
func RepairSteps(server string) string {
	page := "your tokenlore server's website under \"Add device\""
	if s := strings.TrimRight(strings.TrimSpace(server), "/"); s != "" {
		page = s + "/settings/add-device"
	}
	return fmt.Sprintf("To pair again: 1. Get a code at %s. 2. Paste the command the website shows here in Claude Code.", page)
}
