package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/tokenlore/tokenlore/client"
	"github.com/tokenlore/tokenlore/deliver"
	"github.com/tokenlore/tokenlore/secret"
	"github.com/tokenlore/tokenlore/source/claudecode"
	"github.com/tokenlore/tokenlore/state"
)

// runStatus zeigt Verbindung, letzten Abgleich und was als Nächstes geliefert würde.
// Es nimmt keine Sperre, speichert nichts und liest den Geräteschlüssel nie.
// Alles aus den Dateien wird bereinigt ausgegeben: sie könnten von Hand verändert sein.
func runStatus(args []string, out io.Writer, dataDir, configDir string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(out)
	next := fs.Bool("next", false, "show the next batch as JSON")
	warnings := fs.Bool("warnings", false, "show the warning texts (they contain paths)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	conn, connected, err := state.LoadConnection(dataDir)
	connected = connected && err == nil
	switch {
	case err != nil:
		fmt.Fprintf(out, "Could not read the connection: %v\n", err)
	case !connected:
		fmt.Fprintln(out, "Not connected. Run /tokenlore:connect first.")
	default:
		fmt.Fprintf(out, "Connected to: %s\n", client.Clean(conn.ServerURL))
		fmt.Fprintf(out, "Device: \"%s\" (ID %d)\n", client.Clean(conn.DeviceName), conn.DeviceID)
		fmt.Fprintf(out, "Key storage: %s\n", storeName(conn.KeyStore))
		fmt.Fprintf(out, "CA fingerprint: %s\n", client.Clean(conn.CAFingerprint))
		fmt.Fprintf(out, "Connected since: %s\n", when(conn.ConnectedAt))
	}

	stat, err := state.LoadStatus(dataDir)
	if err != nil {
		fmt.Fprintf(out, "Could not read the status: %v\n", err)
		stat = &state.Status{}
	}
	fmt.Fprintf(out, "Last success: %s\n", when(stat.LastSuccess))
	fmt.Fprintf(out, "Last attempt: %s\n", when(stat.LastAttempt))
	// Gespeicherte deutsche Meldungen älterer Versionen zeigt und prüft status in der heutigen Fassung.
	last := deliver.CurrentMessage(stat.LastError)
	if last != "" {
		fmt.Fprintf(out, "Last error: %s\n", client.Clean(last))
	} else {
		fmt.Fprintln(out, "Last error: none")
	}
	if stat.KeyRejected != "" && stat.KeyRejected != stat.LastError {
		fmt.Fprintf(out, "Key rejected: %s\n", client.Clean(stat.KeyRejected))
	}
	for _, n := range deliver.Notices(stat) {
		fmt.Fprintf(out, "Note: %s\n", n)
	}
	if !stat.ArchiveRecreated.IsZero() {
		fmt.Fprintf(out, "Note: %s (%s)\n", deliver.MsgArchiveRecreated, when(stat.ArchiveRecreated))
	}
	// Warnungen nennen Pfade und Projektordner. /tokenlore:status landet in Claudes Kontext, daher
	// standardmäßig nur die Anzahl; die Texte nur auf Wunsch (für das Terminal).
	fmt.Fprintf(out, "Warnings: %d\n", len(stat.Warnings))
	if *warnings {
		for _, w := range stat.Warnings {
			fmt.Fprintf(out, "  - %s\n", client.Clean(w))
		}
	} else if len(stat.Warnings) > 0 {
		fmt.Fprintln(out, "  (show them with: /tokenlore:status --warnings – they contain paths, which Claude then reads too)")
	}

	st, err := state.Load(dataDir)
	if err != nil {
		fmt.Fprintf(out, "Could not read the state file: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "Email level: %s\n", client.Clean(st.EmailMode))
	fmt.Fprintf(out, "Signing key: %s\n", signKeyInfo(st))
	paired := ""
	if connected {
		paired = conn.Identity
		dc := deliver.CheckDevice(configDir, st, paired, machineHash())
		// Steht die Meldung schon als letzter Fehler da, nicht noch einmal; die Schritte zum Neukoppeln nur einmal.
		if dc.Mismatch && last != deliver.MsgOtherDevice {
			fmt.Fprintf(out, "Important: %s\n", deliver.MsgOtherDevice)
		}
		if dc.Mismatch || stat.KeyRejected != "" || last == deliver.MsgSignKeyMissing || last == deliver.MsgSignKeyTaken {
			fmt.Fprintln(out, deliver.RepairSteps(client.Clean(conn.ServerURL)))
		}
		if dc.NoMachine {
			fmt.Fprintf(out, "Warning: %s\n", deliver.MsgNoMachine)
		}
	}
	res, err := deliver.Prepare(context.Background(), configDir, paired, st, time.Now)
	// Neue Felder aus den bisherigen Abgleichen und aus dem, was jetzt offen ist; nur Namen, nie Werte.
	stat.AddNewFields(res.NewFields, claudecode.KnownField)
	if len(stat.NewFields) > 0 {
		fmt.Fprintf(out, "New fields in the session files (not included): %s\n", client.Clean(strings.Join(stat.NewFields, ", ")))
	}
	if err != nil {
		fmt.Fprintf(out, "Pending: could not be determined: %s\n", client.Clean(err.Error()))
		return 1
	}
	// Was offen ist, steht im Archiv; status liest es nur. Ohne Kennung gibt es noch kein Archiv.
	var dl *deliver.Delivery
	if dir, err := deliver.ArchiveDir(dataDir, configDir, st, paired); err == nil {
		if dl, _, err = deliver.PrepareDelivery(dir, st, version, time.Now(), nil); err != nil {
			fmt.Fprintf(out, "Pending: could not be determined: %s\n", client.Clean(err.Error()))
			return 1
		}
		if n := dl.DamagedTotal(); n > 0 {
			fmt.Fprintf(out, "Discarded archive lines (signature or content doesn't match, never sent): %d\n", n)
		}
		if n := dl.ForeignTotal(); n > 0 {
			fmt.Fprintf(out, "Note: %s\n", deliver.ForeignMessage(n))
		}
	}
	if deliver.NothingNew(res, dl) {
		fmt.Fprintln(out, "Nothing pending.")
		return 0
	}
	if dl != nil && !dl.NothingNew {
		fmt.Fprintf(out, "Pending: %s\n", requestsInParts(dl.Requests, len(dl.Parts)))
		if dl.Days > 0 {
			fmt.Fprintf(out, "Pending from earlier history: %d %s\n", dl.Days, plural(dl.Days, "day", "days"))
		}
	}
	if n := len(res.Lines); n > 0 {
		fmt.Fprintf(out, "Not in the archive yet: %d %s (added at the next sync)\n", n, plural(n, "request", "requests"))
	}
	if n := len(res.Errors); n > 0 {
		fmt.Fprintf(out, "Not in the archive yet: %d %s (added at the next sync)\n", n, plural(n, "API error", "API errors"))
	}
	if *next {
		if dl == nil || len(dl.Parts) == 0 {
			fmt.Fprintln(out, "No batch pending in the archive.")
			return 0
		}
		fmt.Fprintln(out, "Next batch:")
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(dl.Parts[0]); err != nil {
			return 1
		}
	}
	return 0
}

// pairedIdentity ist die Kennung der gespeicherten Kopplung, leer ohne Verbindung.
func pairedIdentity(dataDir string) string {
	conn, ok, err := state.LoadConnection(dataDir)
	if err != nil || !ok {
		return ""
	}
	return conn.Identity
}

// signKeyInfo beschreibt den Signaturschlüssel aus dem Merkzettel: Ablage und Zahl der früheren. Den privaten Schlüssel
// liest status nie; ob er fehlt, meldet der letzte Abgleich.
func signKeyInfo(st *state.State) string {
	if st.SignPublicKey == "" {
		return "none (created when pairing)"
	}
	s := storeName(st.SignKeyStore)
	if n := len(st.SignPublicKeysPrevious); n > 0 {
		s += fmt.Sprintf(" (%d previous)", n)
	}
	return s
}

func storeName(kind string) string {
	switch kind {
	case secret.KindKeyring:
		return "system keychain"
	case secret.KindFile:
		return "file only you can read"
	default:
		return "unknown"
	}
}

func when(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}
