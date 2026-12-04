package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tokenlore/tokenlore/archive"
	"github.com/tokenlore/tokenlore/client"
	"github.com/tokenlore/tokenlore/deliver"
	"github.com/tokenlore/tokenlore/device"
	"github.com/tokenlore/tokenlore/protocol"
	"github.com/tokenlore/tokenlore/secret"
	"github.com/tokenlore/tokenlore/source/claudecode"
	"github.com/tokenlore/tokenlore/state"
)

const (
	// clientTimeout ist die Grenze je HTTP-Anfrage; syncTimeout die für einen ganzen Abgleich.
	clientTimeout = 60 * time.Second
	syncTimeout   = 10 * time.Minute
	// infoTimeout begrenzt die Rückfrage beim Abgleich, ob der Server älter als das Plugin ist.
	infoTimeout = 15 * time.Second
)

var (
	codePattern = regexp.MustCompile(`^[0-9]{6}$`)
	// fpPiece ist ein Stück eines Fingerabdrucks, wie es ein Zeilenumbruch beim Kopieren abtrennt.
	fpPiece = regexp.MustCompile(`^[0-9A-Fa-f:]+$`)
)

const connectUsage = "Usage: /tokenlore:connect <url> <code> [--ca <fingerprint>] [--name <name>] [--vorgaenger gleich|neu|spaeter]"

// flagMessage übersetzt Fehler des flag-Pakets; Nutzereingaben darin werden bereinigt.
func flagMessage(err error) string {
	msg := err.Error()
	if name, ok := strings.CutPrefix(msg, "flag provided but not defined: "); ok {
		return "Unknown option -" + client.Clean(name)
	}
	if name, ok := strings.CutPrefix(msg, "flag needs an argument: "); ok {
		if strings.TrimLeft(name, "-") == "vorgaenger" {
			return "Option --vorgaenger needs a value: gleich, neu or spaeter"
		}
		return "Option -" + client.Clean(name) + " needs a value"
	}
	return "Invalid input: " + client.Clean(msg)
}

// joinFingerprint setzt einen Fingerabdruck wieder zusammen, den ein Zeilenumbruch beim Kopieren (z. B. aus PuTTY)
// in mehrere Argumente zerlegt hat. Das schwächt das Pinning nicht: Ob er stimmt, entscheidet allein der Vergleich
// mit der geholten CA. ok ist false, wenn ein übriges Argument kein Fingerabdruck-Stück ist.
func joinFingerprint(ca string, rest []string) (string, bool) {
	for _, p := range rest {
		if !fpPiece.MatchString(p) {
			return "", false
		}
		ca += p
	}
	return ca, true
}

// fingerprintProblem sagt, warum ein Fingerabdruck nicht passt (Leerzeichen sind schon entfernt).
func fingerprintProblem(fp string) string {
	h := strings.ReplaceAll(fp, ":", "")
	if !fpPiece.MatchString(fp) {
		return "Invalid CA fingerprint: only 0–9, A–F and \":\" are allowed."
	}
	return fmt.Sprintf("Invalid CA fingerprint: %d instead of 64 hex characters – please copy the whole line from the website (Add a device, \"Ready-made line for Claude Code\").", len(h))
}

// parseInterspersed erlaubt Optionen auch nach den Argumenten ("connect <url> <code> --ca <fp>"),
// was flag allein nicht kann: es hört beim ersten Nicht-Flag auf.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		if args[0] == "--" {
			return append(pos, args[1:]...), nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

// runConnect koppelt dieses Gerät. Mit --ca wird erst gespeichert, wenn die geholte CA zum Fingerabdruck des Nutzers
// passt und die Kopplung denselben Fingerabdruck bestätigt; ohne --ca gelten die System-Zertifikate und es wird
// keine CA gespeichert. Scheitert danach etwas, wird zurückgerollt.
func runConnect(ctx context.Context, args []string, out io.Writer, dataDir, configDir string) int {
	fs := flag.NewFlagSet("connect", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // eigene, deutsche Meldungen statt der englischen des flag-Pakets
	caFlag := fs.String("ca", "", "CA fingerprint from the ready-made line on the website page \"Add a device\"")
	nameFlag := fs.String("name", "", "device name (default: computer name)")
	predFlag := fs.String("vorgaenger", "", "answer to the predecessor question: gleich, neu or spaeter")
	// --frage-json: Die Frage nach dem Vorgänger kommt als JSON für das Auswahlfenster (plugin/hooks/connect.ts).
	questionJSON := fs.Bool("frage-json", false, "predecessor question as JSON")
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		fmt.Fprintf(out, "%s.\n%s\n", flagMessage(err), connectUsage)
		return 2
	}
	caGiven, predGiven := false, false
	fs.Visit(func(f *flag.Flag) {
		caGiven = caGiven || f.Name == "ca"
		predGiven = predGiven || f.Name == "vorgaenger"
	})
	// Mit --frage-json ist die Ausgabe bei einer Frage nur das JSON; was connect davor meldet (etwa zur Kennungsdatei),
	// kommt darin als "before" mit. Ohne Frage geht alles unverändert hinaus.
	var jsonOut io.Writer
	var before bytes.Buffer
	if *questionJSON {
		jsonOut, out = out, &before
		defer func() {
			if jsonOut != nil {
				jsonOut.Write(before.Bytes())
			}
		}()
	}
	var predAnswer string
	if predGiven {
		if predAnswer, err = parsePredecessorAnswer(*predFlag); err != nil {
			fmt.Fprintf(out, "%s\n%s\n", err, connectUsage)
			return 2
		}
	}
	ca := strings.Join(strings.Fields(*caFlag), "")
	switch {
	case len(pos) == 0:
		fmt.Fprintf(out, "Server address and pairing code are missing.\n%s\n", connectUsage)
		return 2
	case len(pos) == 1:
		fmt.Fprintf(out, "The pairing code (6 digits) is missing.\n%s\n", connectUsage)
		return 2
	case len(pos) > 2:
		joined, ok := joinFingerprint(ca, pos[2:])
		if !caGiven || !ok {
			extra := client.Clean(strings.Join(pos[2:], " "))
			if r := []rune(extra); len(r) > 40 {
				extra = string(r[:40]) + "…"
			}
			fmt.Fprintf(out, "Unexpected input after the pairing code: \"%s\".\n%s\n", extra, connectUsage)
			return 2
		}
		ca = joined
	}
	base, err := client.ParseServerURL(pos[0])
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	if !codePattern.MatchString(pos[1]) {
		fmt.Fprintln(out, "The pairing code has 6 digits.")
		return 1
	}
	name := *nameFlag
	if name == "" {
		h, _ := os.Hostname()
		name = truncateRunes(h, protocol.MaxDeviceName)
	}
	if !protocol.ValidDeviceName(name) {
		// Den Namen nicht ausgeben: Er kann Steuer- oder Richtungszeichen enthalten.
		fmt.Fprintln(out, "Invalid device name (1–64 characters, no control characters) – please choose another one with --name.")
		return 1
	}
	// Die gemerkte Kopie der bisherigen Kennung, bevor connect sie ersetzt: Ihre Systemkennung sagt, ob die bisherige
	// Verbindung auf diesem Rechner lag.
	var prevIdent *state.Identity
	if st, err := state.Load(dataDir); err == nil {
		prevIdent = st.Identity
	}

	// Den Signaturschlüssel vor der Kennungsdatei und vor jedem Schritt übers Netz laden oder erzeugen und lokal
	// ablegen. Entsteht die Kennung gleich neu und kennt der Merkzettel keinen Schlüssel, wird ein vorhandener nicht
	// übernommen (ensureSignKey). Stünde die Kennungsdatei zuerst und scheiterte danach etwas, fände ein neuer Versuch
	// die Kennung als vorhanden und übernähme einen mitgeklonten Schlüssel. Ein öffentlicher Schlüssel, den der Server
	// kennt, gehört so immer zu einem hier abgelegten privaten; er bleibt stehen.
	// Ist die Kennungsdatei da, aber nicht lesbar, bricht connect vorher ab (wie EnsureIdentity): Sonst merkte sich der
	// Merkzettel womöglich einen mitgeklonten Schlüssel, bevor klar ist, ob die Kennung neu entsteht.
	if _, _, err := claudecode.ReadIdentity(configDir); err != nil {
		fmt.Fprintln(out, client.Clean(fmt.Errorf("Could not read the ID file: %w", err).Error()))
		return 1
	}
	sk, err := ensureSignKey(dataDir, claudecode.IdentityWillBeNew(configDir, prevIdent))
	if err != nil {
		fmt.Fprintf(out, "%s – pairing canceled.\n", client.Clean(err.Error()))
		return 1
	}
	ident, origin, code, ok := resolveIdentity(out, dataDir, configDir)
	if !ok {
		return code
	}
	newForBroken := origin == claudecode.IdentityNewForBroken

	// Mit --ca wird die CA des Servers geholt und gegen den Fingerabdruck geprüft; ohne --ca (Server mit öffentlich
	// beglaubigtem Zertifikat) gibt es weder Abruf noch Pinning, der Client vertraut den System-Zertifikaten.
	var pinned string
	var caPEM []byte
	if caGiven {
		var err error
		if pinned, err = client.NormalizeFingerprint(ca); err != nil {
			fmt.Fprintln(out, fingerprintProblem(ca))
			return 1
		}
		var caCert *x509.Certificate
		if caPEM, caCert, err = client.FetchCA(ctx, base); err != nil {
			fmt.Fprintln(out, client.Clean(err.Error()))
			return 1
		}
		if client.Fingerprint(caCert.Raw) != pinned {
			fmt.Fprintln(out, "Fingerprint doesn't match – connection canceled.")
			return 1
		}
	}

	c, err := newClient(base, caPEM, clientTimeout)
	if err != nil {
		fmt.Fprintln(out, client.Clean(err.Error()))
		return 1
	}
	// Die Server-Kennung zuerst: Aus ihr entsteht device_source, und ein Umzug des Servers ändert sie nicht.
	info, err := c.Info(ctx)
	if err != nil {
		fmt.Fprintf(out, "%s – pairing canceled.\n", infoProblem(err))
		return 1
	}

	// Vorgänger und Antwort gehen nur an einen Server, der sie kennt; ein älterer lehnte sie mit 400 ab.
	var pred client.PairPredecessor
	if info.Has(client.FeaturePredecessor) {
		pred = client.PairPredecessor{Source: claudecode.PredecessorSource(ident, info.ServerID), Answer: predAnswer}
	}
	// Nur ein mit --name gewählter Name ersetzt beim Neukoppeln den auf dem Server (etwa auf der Webseite vergebenen).
	res, err := c.Pair(ctx, pos[1], name, runtime.GOOS, runtime.GOARCH, claudecode.DeviceSource(ident.ID, info.ServerID), info.ServerID, *nameFlag != "", sk.Keys, pred)
	var question *client.PredecessorQuestionError
	if errors.As(err, &question) {
		// Nichts gekoppelt, nichts gespeichert: Der Nutzer antwortet mit demselben Code und --vorgaenger.
		cmd := connectCommand{URL: base.String(), Code: pos[1], CA: pinned, Name: *nameFlag}
		p := predecessorPrompt(question, cmd, runtime.GOOS, runtime.GOARCH, time.Now())
		if jsonOut != nil {
			p.Before = before.String()
			fmt.Fprint(jsonOut, p.json())
			jsonOut = nil
		} else {
			fmt.Fprint(out, p.text())
		}
		return exitPredecessorQuestion
	}
	var outdated *client.OutdatedError
	if errors.As(err, &outdated) {
		fmt.Fprintf(out, "Pairing refused: this tokenlore version is too old for the server. %s The pairing code stays valid.\n", deliver.OutdatedMessage(outdated.Min))
		return 1
	}
	if errors.Is(err, client.ErrBadCode) {
		fmt.Fprintln(out, "Pairing code invalid, expired or already used.")
		return 1
	}
	if errors.Is(err, client.ErrSourceTaken) {
		fmt.Fprintln(out, "Pairing refused: this computer is already a different device on the server. The code is for one specific device; use a code for a new device or for this computer's device.")
		return 1
	}
	if err != nil {
		fmt.Fprintf(out, "Pairing failed: %s\n", client.Clean(err.Error()))
		return 1
	}
	if caGiven && res.CAFingerprint != pinned {
		fmt.Fprintln(out, "The server confirms a different CA fingerprint – connection canceled.")
		return 1
	}

	old, hadOld, _ := state.LoadConnection(dataDir)
	conn := &state.Connection{
		ServerURL: base.String(), CAPEM: string(caPEM), CAFingerprint: pinned,
		DeviceID: res.DeviceID, DeviceName: name, ConnectedAt: time.Now().UTC(), Identity: ident.ID, ServerID: info.ServerID,
	}
	touched, err := storeConnection(dataDir, conn, res, ident)
	if err != nil {
		fmt.Fprintf(out, "Connection not saved: %s\n", client.Clean(err.Error()))
		if touched && hadOld {
			fmt.Fprintln(out, "The previous connection was removed too. Please pair again with a new code.")
		}
		// Der Server kennt das eben gekoppelte Gerät schon; sein Schlüssel ist hier aber verworfen.
		fmt.Fprintf(out, "Please revoke the device you just paired, \"%s\" (ID %d), on the server.\n", name, res.DeviceID)
		return 1
	}
	// Hat der Server dasselbe Gerät neu gekoppelt, gibt es kein altes Gerät, das stehen bliebe.
	sameDevice := hadOld && res.Repaired && sameServerAs(old, conn) && old.DeviceID == res.DeviceID
	otherIdentity := hadOld && old.Identity != "" && old.Identity != ident.ID
	switch {
	case sameDevice:
		// Auch bei anderer Kennung: dasselbe Gerät, nichts bleibt stehen.
	case otherIdentity && (newForBroken || identityWasHere(prevIdent, old.Identity, machineHash())):
		// Die bisherige Kennung lag auf diesem Rechner (kaputte Kennungsdatei ersetzt, anderer Claude-Ordner mit
		// demselben Datenordner): Ihr Gerät liefert von hier nicht mehr.
		fmt.Fprintln(out, "The previous connection belonged to an earlier ID of this computer and has been replaced. Its device no longer sends data from here; you can revoke it on the server.")
	case otherIdentity:
		// Die bisherige Verbindung gehört zu einer anderen Kennung, meist zum Rechner, von dem der Ordner kopiert
		// wurde. Dessen Gerät liefert dort womöglich weiter; also nicht zum Sperren auffordern. Das gilt auch, wenn
		// ein früherer Versuch die Kennung schon abgezweigt hat.
		fmt.Fprintln(out, "The previous connection belonged to a different ID, for example the computer this folder was copied from, and has been replaced here. Its device stays on the server; revoke it only if it no longer sends data.")
	case hadOld:
		fmt.Fprintln(out, "The previous connection has been replaced. The old device stays on the server until you revoke it there.")
	}

	// Erst die Verbindung melden, dann abgleichen: Der erste Abgleich kann dauern.
	fmt.Fprintf(out, "Connected to %s as \"%s\" (device ID %d).\n", conn.ServerURL, name, res.DeviceID)
	if res.Repaired {
		fmt.Fprintln(out, "Existing device paired again: its data stays, older keys of this device are revoked.")
	}
	// Ein früherer Schlüssel, den der Server einem anderen Gerät zuordnet: Was mit den älteren Zeilen geschieht, sagt
	// genau eine Zeile, der Hinweis mit ihrer Zahl nach dem ersten Abgleich (oder, scheitert er, ohne Zahl).
	refusedPrevious := false
	for _, k := range res.SignKeysRefused {
		if k != sk.Keys.Public {
			refusedPrevious = true
		}
	}
	if sk.Replaced {
		if refusedPrevious {
			fmt.Fprintln(out, "The previous signing key was missing; a new signing key has been created.")
		} else {
			fmt.Fprintln(out, "The previous signing key was missing; a new signing key has been created. The server keeps checking older lines with the previous key.")
		}
	}
	// Die Schlüssel selbst nicht nennen: Für den Nutzer zählt nur, welcher es ist.
	if slices.Contains(res.SignKeysRefused, sk.Keys.Public) {
		fmt.Fprintln(out, "Warning: the server did not accept this computer's signing key: it belongs to another device there. The server won't accept lines signed with it from this device.")
	}
	if !caGiven && res.CAFingerprint != "" {
		// Ohne --ca prüft nichts, ob der Server der richtige ist, außer den System-Zertifikaten. Den Fingerabdruck
		// nicht nennen: Er käme vom noch ungeprüften Server.
		fmt.Fprintln(out, "Note: this server has a certificate on file; with --ca <fingerprint> you can also bind the connection to it.")
	}
	runCtx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	rep, err := deliver.Run(runCtx, deliver.Deps{DataDir: dataDir, ConfigDir: configDir, Version: version, Key: res.DeviceKey, Sender: c, Identity: ident.ID, Machine: machineHash(), SignKey: sk.Priv})
	if err != nil {
		// Die Verbindung bleibt: Der nächste Sessionstart versucht es erneut.
		fmt.Fprintf(out, "First sync failed: %s\n", err)
		if refusedPrevious {
			fmt.Fprintln(out, "Note: "+msgRefusedPrevious)
		}
		return 0
	}
	printSyncResult(out, rep, "First sync: ", "First sync: ")
	return 0
}

// msgRefusedPrevious zeigt connect, wenn der Server einen früheren Signaturschlüssel einem anderen Gerät zuordnet und
// der erste Abgleich die betroffenen Zeilen nicht zählen konnte.
const msgRefusedPrevious = "An earlier signing key of this computer belongs to another device on the server. Older lines signed with it are not sent to the server; this device keeps sending new ones. If the other device is this same computer, merge both on the website under Settings → \"Devices & accounts\" and then pair this device again; then they are sent too."

// identityWasHere meldet, ob die Kennung prev (die gemerkte Kopie) die Kennung id ist und auf diesem Rechner lag.
// Ohne Kopie oder ohne lesbare Systemkennung ist das unbekannt, also false.
func identityWasHere(prev *state.Identity, id, machine string) bool {
	return prev != nil && prev.ID == id && machine != "" && prev.Machine == machine
}

// resolveIdentity liefert die Kennung dieses Konfigurationsordners (Datei tokenlore-id, notfalls aus der Kopie im
// Merkzettel oder neu). Stammt die Datei von einem anderen Rechner, wird dieser Rechner ein eigenes Gerät: Er
// bekommt eine neue Kennung, die bisherige wird Vorgänger. origin sagt, woher die Kennung kam (claudecode.EnsureIdentity).
// Ist ok false, ist code der Exit-Code.
func resolveIdentity(out io.Writer, dataDir, configDir string) (id state.Identity, origin claudecode.IdentityOrigin, code int, ok bool) {
	st, err := state.Load(dataDir)
	if err != nil {
		fmt.Fprintf(out, "Could not read the state file: %s\n", client.Clean(err.Error()))
		return state.Identity{}, 0, 1, false
	}
	machine := machineHash()
	id, origin, err = claudecode.EnsureIdentity(configDir, st.Identity, machine)
	if err != nil {
		fmt.Fprintln(out, client.Clean(err.Error()))
		return state.Identity{}, 0, 1, false
	}
	switch origin {
	case claudecode.IdentityFromCopy:
		fmt.Fprintf(out, "ID file %s was missing or damaged and has been restored from the state file.\n", claudecode.IdentityFile)
	case claudecode.IdentityNewForBroken:
		fmt.Fprintf(out, "ID file %s was damaged and has been kept next to it as %s.kaputt; this folder gets a new ID.\n",
			claudecode.IdentityFile, claudecode.IdentityFile)
	}
	switch {
	case claudecode.MachineConflict(id, machine):
		fmt.Fprintf(out, "The ID file %s comes from another computer; this computer gets its own ID.\n", claudecode.IdentityFile)
		id, err = claudecode.ForkIdentity(configDir, id, machine)
	case machine != "" && id.Machine == "":
		// Die Systemkennung war beim Anlegen unbekannt: ab jetzt ist die Datei an diesen Rechner gebunden.
		id, err = claudecode.BindIdentity(configDir, id, machine)
	}
	if err == nil {
		// Felder früherer Fassungen (last_day, branch_day) fallen weg; Kennung und Systemkennung bleiben.
		err = claudecode.TidyIdentity(configDir)
	}
	if err != nil {
		fmt.Fprintf(out, "Could not write the ID file: %s\n", client.Clean(err.Error()))
		return state.Identity{}, 0, 1, false
	}
	return id, origin, 0, true
}

// machineHash liefert den Hash der Systemkennung; Tests ersetzen es, um einen anderen Rechner nachzustellen.
var machineHash = device.MachineHash

// newClient baut den Client für connect und sync; Tests ersetzen es, weil die System-Zertifikate ihre Test-CA nicht kennen.
var newClient = client.New

// Für Tests austauschbar, um Fehler beim Speichern und einen dauerhaft fehlenden Schlüsselspeicher nachzustellen.
var (
	saveConnection = func(c *state.Connection, dir string) error { return c.Save(dir) }
	removeSecret   = secret.Remove
)

// storeConnection legt Merkzettel, Schlüssel und Verbindung ab. Die Reihenfolge schützt vor Abstürzen
// mittendrin: Zuerst wird die bisherige Verbindung entfernt, erst ganz zum Schluss die neue geschrieben. Bricht
// dazwischen etwas ab, verweigert der Abgleich ("Nicht gekoppelt"), statt mit altem Merker „geliefert“ oder einem
// ersetzten Schlüssel zu liefern. Scheitert ein Schritt, werden Schlüssel und Verbindung entfernt.
// touched meldet, ob schon etwas verändert war (dann ist auch eine bisherige Verbindung unbrauchbar).
func storeConnection(dataDir string, conn *state.Connection, res client.PairResult, ident state.Identity) (touched bool, err error) {
	st, err := state.Load(dataDir)
	if err != nil {
		return false, fmt.Errorf("Could not read the state file: %w", err)
	}
	rollback := func(err error) (bool, error) {
		_ = removeSecret(dataDir, secret.KindFile) // räumt beide Ablagen
		_ = state.RemoveConnection(dataDir)
		return true, err
	}
	if err := state.RemoveConnection(dataDir); err != nil {
		return false, err // nichts verändert: die bisherige Verbindung ist noch da
	}
	// Neue Kopplung: Der Merker „geliefert“ dieses Rechners fällt weg, damit der Server das ganze Archiv einmal
	// bekommt; er zählt jede Anfrage nur einmal. Die Lesestände bleiben: Was gelesen ist, steht schon im Archiv.
	if err := archive.ResetDelivered(state.ArchiveDir(dataDir, ident.ID)); err != nil {
		return rollback(fmt.Errorf("Could not reset %s: %w", archive.DeliveredFile, err))
	}
	st.Identity = &ident
	// Frühere Schlüssel, die der Server einem anderen Gerät zuordnet: Ihre Archivzeilen gehen nicht mehr mit. Der
	// aktuelle zählt nie dazu; lehnt der Server ihn ab, meldet der Abgleich das Neukoppeln (deliver.MsgSignKeyTaken).
	st.SignKeysRefused = nil
	for _, k := range res.SignKeysRefused {
		if k != st.SignPublicKey && slices.Contains(st.SignPublicKeysPrevious, k) && !slices.Contains(st.SignKeysRefused, k) {
			st.SignKeysRefused = append(st.SignKeysRefused, k)
		}
	}
	if err := st.Save(dataDir); err != nil {
		return rollback(err) // atomar: der alte Merkzettel ist unverändert, die alte Verbindung aber weg
	}
	// secret.Save schreibt in dieselbe Ablage wie zuvor und ersetzt damit den alten Schlüssel; landet der neue in
	// der Datei, versucht es zusätzlich, einen alten Eintrag im Schlüsselspeicher zu löschen.
	kind, sum, err := secret.Save(dataDir, res.DeviceKey)
	if err != nil {
		return rollback(err)
	}
	conn.KeyStore, conn.KeySum = kind, sum
	if err := saveConnection(conn, dataDir); err != nil {
		return rollback(err)
	}
	return true, nil
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// requestsInParts formuliert "1 Anfrage in 1 Paket" bzw. "2 Anfragen in 3 Paketen".
func requestsInParts(requests, parts int) string {
	return fmt.Sprintf("%d %s in %d %s", requests, plural(requests, "request", "requests"), parts, plural(parts, "batch", "batches"))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// runDisconnect entfernt Schlüssel und Verbindung; der Merkzettel bleibt für eine spätere Kopplung.
func runDisconnect(out io.Writer, dataDir string) int {
	conn, ok, err := state.LoadConnection(dataDir)
	if err != nil {
		fmt.Fprintf(out, "Could not read the connection: %v\n", err)
		return 1
	}
	if !ok {
		// Ein Absturz während connect kann einen Schlüssel ohne Verbindung hinterlassen haben.
		_ = removeSecret(dataDir, secret.KindFile) // räumt beide Ablagen
		fmt.Fprintln(out, "Not connected.")
		return 0
	}
	kind := conn.KeyStore
	if kind != secret.KindKeyring && kind != secret.KindFile {
		kind = secret.KindFile // Remove räumt ohnehin beide Ablagen
	}
	keyErr := removeSecret(dataDir, kind)
	// Auch wenn der Schlüssel nicht zu löschen ist (Schlüsselspeicher dauerhaft weg): Die Verbindung wird
	// trotzdem getrennt, sonst käme der Nutzer nie mehr davon los.
	if err := state.RemoveConnection(dataDir); err != nil {
		fmt.Fprintf(out, "Could not delete the connection: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "Disconnected from %s. Also revoke the device \"%s\" (ID %d) on the server, otherwise its key stays valid there.\n",
		client.Clean(conn.ServerURL), client.Clean(conn.DeviceName), conn.DeviceID)
	if keyErr != nil {
		fmt.Fprintf(out, "Important: the device key was not deleted (%s). It is still in the keychain – be sure to revoke the device on the server.\n",
			client.Clean(keyErr.Error()))
		return 1
	}
	return 0
}

// sameServerAs meldet, ob zwei Verbindungen zum selben Server gehören: über server_id, die bei einem Umzug gleich
// bleibt; fehlt sie bei einer (Verbindung aus einer älteren Version), über die Adresse.
func sameServerAs(a, b *state.Connection) bool {
	if a.ServerID != "" && b.ServerID != "" {
		return a.ServerID == b.ServerID
	}
	return sameServer(a.ServerURL, b.ServerURL)
}

// infoProblem beschreibt, warum GET /api/plugin/info nicht klappte. Zertifikatsfehler bekommen den festen Text.
func infoProblem(err error) string {
	var (
		rej   *client.RejectedError
		retry *client.RetryError
		old   *client.OldDatabaseError
	)
	switch {
	case client.IsCertError(err):
		return client.CertMessage(err)
	case errors.As(err, &old):
		return old.Error() // Meldung des Servers, schon bereinigt
	case errors.As(err, &retry):
		return "Server is busy, please try again in a moment"
	case errors.As(err, &rej) && rej.Status == 404:
		return "The server doesn't report a server ID (status 404). Usually it is older than this plugin; then its operator needs to update it. Otherwise, check the address"
	}
	return "Could not get the server ID: " + client.Clean(err.Error())
}

// sameServer vergleicht zwei gespeicherte Server-Adressen in fester Schreibweise (Host klein, ohne :443, ohne "/"
// am Ende).
func sameServer(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return claudecode.NormalizeServerAddress(ua) == claudecode.NormalizeServerAddress(ub)
}
