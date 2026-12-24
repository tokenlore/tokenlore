// Paket toolalias verschleiert die Namen von MCP-Werkzeugen, bevor sie ins Archiv gehen.
//
// mcp__<server>__<werkzeug> wird zu mcp__s<8 hex>__t<8 hex>: HMAC-SHA256 mit einem Schlüssel, der nur auf diesem
// Rechner liegt. Gleicher Server ergibt gleichen Kurznamen, zählbar bleibt es also, lesbar nicht; ohne Schlüssel lässt
// sich ein Name wie "kanboard" auch nicht durch Ausprobieren zurückrechnen. Die Zuordnung steht nur lokal in
// tool-aliases.tsv. Eingebaute Werkzeuge (Bash, Read, …) bleiben unverändert.
package toolalias

import (
	"bufio"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	prefix    = "mcp__"
	keyFile   = "tool-alias.key"
	tableFile = "tool-aliases.tsv"
	// Hidden steht für jeden MCP-Namen, wenn der Schlüssel fehlt: lieber nichts verraten als den Klarnamen.
	Hidden = "mcp__hidden"
)

// Aliaser bildet Werkzeugnamen ab; der Nullwert lässt MCP-Namen als Hidden durch.
type Aliaser struct {
	key   []byte
	table string
	mu    sync.Mutex
	known map[string]bool
}

// New lädt den Schlüssel aus dataDir oder legt ihn an. Ein Fehler liefert einen Aliaser, der MCP-Namen als Hidden
// ausgibt, und den Fehler.
func New(dataDir string) (*Aliaser, error) {
	a := &Aliaser{known: map[string]bool{}}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return a, err
	}
	key, err := loadKey(filepath.Join(dataDir, keyFile))
	if err != nil {
		return a, err
	}
	a.key, a.table = key, filepath.Join(dataDir, tableFile)
	if f, err := os.Open(a.table); err == nil {
		s := bufio.NewScanner(f)
		for s.Scan() {
			if alias, _, ok := strings.Cut(s.Text(), "\t"); ok {
				a.known[alias] = true
			}
		}
		f.Close()
	}
	return a, nil
}

func loadKey(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil {
		if len(b) != 32 {
			return nil, errors.New("toolalias: key file has wrong length")
		}
		return b, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	b = make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return loadKey(path) // ein paralleler Lauf war schneller
	}
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(path)
		return nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return nil, err
	}
	return b, nil
}

func (a *Aliaser) h(kind, s string) string {
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte(kind + "\x00" + s))
	return hex.EncodeToString(m.Sum(nil))[:8]
}

// Alias gibt den Namen zurück, unter dem das Werkzeug ins Archiv geht.
func (a *Aliaser) Alias(name string) string {
	if !strings.HasPrefix(name, prefix) {
		return name
	}
	if a == nil || a.key == nil {
		return Hidden
	}
	server, _, _ := strings.Cut(name[len(prefix):], "__")
	alias := prefix + "s" + a.h("server", server) + "__t" + a.h("tool", name)
	a.remember(alias, name)
	return alias
}

// remember schreibt die Zuordnung einmal in die lokale Tabelle; ein Schreibfehler ändert den Alias nicht.
func (a *Aliaser) remember(alias, name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.known[alias] {
		return
	}
	f, err := os.OpenFile(a.table, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.WriteString(alias + "\t" + name + "\n"); err == nil {
		a.known[alias] = true
	}
}
