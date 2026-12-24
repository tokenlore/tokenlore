// Befehl tokenlore: liest Claude-Code-Nutzungszahlen und liefert sie an den tokenlore-Server.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/tokenlore/tokenlore/client"
	"github.com/tokenlore/tokenlore/lock"
	"github.com/tokenlore/tokenlore/source/claudecode"
	"github.com/tokenlore/tokenlore/state"
	"github.com/tokenlore/tokenlore/toolalias"
)

// version wird beim Bauen per -ldflags "-X main.version=…" gesetzt.
var version = "dev"

const usage = `Usage: tokenlore <command>

Commands:
  connect <url> <code> [--ca <fingerprint>] [--name <name>] [--vorgaenger gleich|neu|spaeter] [--frage-json]
                  pairs this device with the server; exit 3: the server asks about the predecessor
  disconnect      removes the connection (then revoke the device on the server)
  sync            syncs with the server now
  status [--next] [--warnings]
                  shows the connection, the last sync and pending data
  session-start   call at session start (hook): remembers the session's account, reports notes and syncs in the background
  session-end     call at session end (hook): syncs in the background, at most every 5 minutes
  scan            reads new usage numbers
  email           shows or sets whether your email address is sent along
  version         shows the version
`

func main() {
	client.Version = version
	// MCP-Namen nie im Klartext ins Archiv; ohne Schlüssel gehen sie als mcp__hidden.
	var aliaser *toolalias.Aliaser
	if dir, err := state.DataDir(); err == nil {
		aliaser, _ = toolalias.New(dir)
	}
	claudecode.ToolAlias = aliaser.Alias
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	// fromChat: Die Argumente kommen aus einem Slash-Befehl; was der Befehl ausgibt, liest Claude mit.
	fromChat := len(args) > 1 && args[1] == argsFlag
	switch args[0] {
	case "connect", "disconnect", "sync", "status", "email":
		rest, err := pluginArgs(args[1:])
		if err != nil {
			fmt.Fprintln(os.Stdout, err)
			return 2
		}
		args = append([]string{args[0]}, rest...)
	}
	switch args[0] {
	case "version":
		fmt.Printf("tokenlore %s\n", version)
		return 0
	case "session-start":
		// Notbremse: was immer hängt (Festplatte, Virenscanner), nach 2 s ist Schluss.
		time.AfterFunc(2*time.Second, func() { os.Exit(0) })
		dataDir, cfg, err := dirs()
		if err != nil {
			return 0 // der Sessionstart darf nie gestört werden
		}
		_ = runSessionStart(os.Stdin, dataDir, cfg, time.Now(), os.Getenv)
		// Meldungen aus dem letzten Abgleich und zur Kennung; der neue Abgleich unten meldet sich erst beim nächsten Start.
		writeSessionNotice(os.Stdout, dataDir, cfg)
		// Der Abgleich läuft abgekoppelt: Claude Code wartet nie auf das Netz.
		startBackgroundSync(dataDir)
		return 0
	case "session-end":
		time.AfterFunc(sessionEndBrake, func() { os.Exit(0) })
		dataDir, _, err := dirs()
		if err != nil {
			return 0 // das Sitzungsende darf nie gestört werden
		}
		runSessionEnd(os.Stdin, dataDir, time.Now())
		return 0
	case "connect", "disconnect":
		dataDir, cfg, err := dirs()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return withLock(os.Stderr, func() int {
			if args[0] == "disconnect" {
				return runDisconnect(os.Stdout, dataDir)
			}
			return runConnect(context.Background(), args[1:], os.Stdout, dataDir, cfg)
		})
	case "sync":
		dataDir, cfg, err := dirs()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return runSync(args[1:], os.Stdout, os.Stderr, dataDir, cfg)
	case "status":
		dataDir, cfg, err := dirs()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return runStatus(args[1:], os.Stdout, dataDir, cfg)
	case "email":
		dataDir, cfg, err := dirs()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		// `--json` nennt die volle Adresse und ist nur für das Auswahlfenster, nie für die Ausgabe im Chat.
		if fromChat && slices.Contains(args[1:], "--json") {
			fmt.Fprintln(os.Stdout, "Unknown level \"--json\". Allowed: off, short, full.")
			return 2
		}
		// Nur Setzen schreibt den Merkzettel und braucht die Sperre; Anzeigen läuft auch während eines Abgleichs.
		if len(args) > 1 && args[1] != "--json" {
			release, ok, err := deviceLock()
			if err != nil || !ok {
				fmt.Fprintln(os.Stderr, "A sync is running right now. Please try again in a moment.")
				return 1
			}
			defer release()
		}
		return runEmail(args[1:], os.Stdout, dataDir, claudecode.ClaudeJSONPath(cfg), os.Getenv)
	case "scan":
		dataDir, cfg, err := dirs()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		release, ok, err := deviceLock()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if !ok {
			fmt.Println("Another sync is running right now.")
			return 0
		}
		defer release()
		return runScan(args[1:], os.Stdout, dataDir, cfg)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q.\n\n%s", args[0], usage)
		return 2
	}
}

// dirs liefert das Datenverzeichnis von tokenlore und den Claude-Konfigurationsordner.
func dirs() (dataDir, configDir string, err error) {
	if dataDir, err = state.DataDir(); err != nil {
		return "", "", err
	}
	if configDir, err = claudecode.ConfigDir(); err != nil {
		return "", "", err
	}
	return dataDir, configDir, nil
}

// deviceLock nimmt die gerätweite Sperre, damit Abgleich und Einstellungen sich nicht überschreiben.
func deviceLock() (func(), bool, error) {
	dir, err := state.DeviceDir()
	if err != nil {
		return nil, false, err
	}
	return lock.Acquire(dir)
}

// withLock führt fn unter der gerätweiten Sperre aus. Ein echter Fehler beim Sperren wird genannt,
// nicht als „läuft gerade“ ausgegeben: Sonst sucht der Nutzer nach einem Abgleich, den es nicht gibt.
func withLock(errOut io.Writer, fn func() int) int {
	release, ok, err := lockDevice()
	if err != nil {
		fmt.Fprintf(errOut, "Could not take the device-wide lock: %v\n", err)
		return 1
	}
	if !ok {
		fmt.Fprintln(errOut, "A sync is running right now. Please try again in a moment.")
		return 1
	}
	defer release()
	return fn()
}
