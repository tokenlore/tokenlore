package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tokenlore/tokenlore/client"
)

// Exit-Code von connect, wenn der Server nach dem Vorgänger fragt: Es ist nichts gekoppelt, die Frage steht in der
// Ausgabe (als Text oder mit --frage-json als JSON für das Auswahlfenster in plugin/hooks/connect.ts).
const exitPredecessorQuestion = 3

// Werte von --vorgaenger und ihre Antwort im Protokoll, in der Reihenfolge der Optionen.
var predecessorAnswers = []struct{ Value, Answer string }{
	{"gleich", client.AnswerSame},
	{"neu", client.AnswerNew},
	{"spaeter", client.AnswerLater},
}

// parsePredecessorAnswer übersetzt den Wert von --vorgaenger (gleich, neu, spaeter oder später, Groß- und
// Kleinschreibung egal) in die Antwort im Protokoll.
func parsePredecessorAnswer(v string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "später" {
		s = "spaeter"
	}
	for _, a := range predecessorAnswers {
		if s == a.Value {
			return a.Answer, nil
		}
	}
	if s == "" {
		return "", errors.New("Option --vorgaenger needs a value: gleich, neu or spaeter.")
	}
	r := []rune(client.Clean(v))
	if len(r) > 20 {
		r = append(r[:20], '…')
	}
	return "", fmt.Errorf("Invalid value for --vorgaenger: \"%s\". Allowed: gleich, neu or spaeter.", string(r))
}

// connectCommand sind die Angaben, mit denen der Nutzer connect aufgerufen hat; aus ihnen entstehen die fertigen
// Befehle mit --vorgaenger. CA und Name sind leer, wenn sie nicht angegeben wurden.
type connectCommand struct {
	URL, Code, CA, Name string
}

func (c connectCommand) with(value string) string {
	parts := []string{"/tokenlore:connect", c.URL, c.Code}
	if c.CA != "" {
		parts = append(parts, "--ca", c.CA)
	}
	if c.Name != "" {
		parts = append(parts, `--name "`+c.Name+`"`)
	}
	return strings.Join(append(parts, "--vorgaenger", value), " ")
}

// promptOption ist eine Antwort im Auswahlfenster: Label wie angezeigt, Value der Wert für --vorgaenger.
type promptOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// predecessorQuestionPrompt ist die Frage nach dem Vorgänger, fertig formuliert. Das Auswahlfenster zeigt Question
// mit Header und Options; NotPaired ist die Meldung, wenn dort keine Option gewählt wird. Before ist, was connect vor
// der Frage gemeldet hat (nur im JSON); das Fenster stellt es seiner Meldung voran.
type predecessorQuestionPrompt struct {
	Before    string         `json:"before"`
	Question  string         `json:"question"`
	Header    string         `json:"header"`
	Options   []promptOption `json:"options"`
	NotPaired string         `json:"not_paired"`
	commands  []string
}

// text ist die Frage als Text für die Ausgabe von connect ohne Auswahlfenster: Frage, je Antwort Label und Befehl.
func (p predecessorQuestionPrompt) text() string {
	var b strings.Builder
	b.WriteString(p.Question + "\n\nAnswer with one of these commands:\n")
	for i, o := range p.Options {
		fmt.Fprintf(&b, "- %s\n  %s\n", o.Label, p.commands[i])
	}
	b.WriteString("\nUntil then, nothing is paired; " + codeStillValid + "\n")
	return b.String()
}

const codeStillValid = "the code stays valid until it expires (10 minutes after it was created on the website)."

// predecessorPrompt formuliert die Frage nach dem Vorgänger kurz: woher der Ordner stammt und wann A zuletzt
// geliefert hat, bei kürzlicher Lieferung die Warnung, ein anderes Betriebssystem und ein passender
// Signaturschlüssel nur, wenn sie zutreffen. Jede Antwort sagt im Label, was danach passiert; die empfohlene steht
// zuerst. thisOS und thisArch sind die dieses Rechners, now die Uhrzeit für „vor … Stunden“.
func predecessorPrompt(q *client.PredecessorQuestionError, cmd connectCommand, thisOS, thisArch string, now time.Time) predecessorQuestionPrompt {
	a := q.Predecessor
	name := "\"" + a.Name + "\""
	var b strings.Builder
	fmt.Fprintf(&b, "This folder comes from %s (device ID %d)", name, a.DeviceID)
	switch {
	case a.LastSeenAt == nil:
		b.WriteString(", which has never sent data.\n")
	case a.Recent:
		fmt.Fprintf(&b, ". %s sent data %s and seems to be still in use.\n", name, ago(now.Sub(*a.LastSeenAt)))
	default:
		fmt.Fprintf(&b, ", last sent data %s.\n", ago(now.Sub(*a.LastSeenAt)))
	}
	if osLabel(a.OS, a.Arch) != osLabel(thisOS, thisArch) {
		fmt.Fprintf(&b, "%s ran on %s, this computer runs on %s.\n", name, osLabel(a.OS, a.Arch), osLabel(thisOS, thisArch))
	}
	if a.SignKeyMatch {
		fmt.Fprintf(&b, "This computer has the signing key of %s.\n", name)
	}
	if a.Recent {
		fmt.Fprintf(&b, "Is this computer the old device %s anyway?", name)
	} else {
		fmt.Fprintf(&b, "Is this computer the old device %s?", name)
	}

	labels := map[string]string{
		client.AnswerSame:  "Yes: this computer becomes " + name + ", all numbers stay",
		client.AnswerNew:   "No: separate device, " + name + " stays",
		client.AnswerLater: "Later: separate device, decide on the website",
	}
	if a.Recent {
		labels[client.AnswerSame] = "Yes: this computer becomes " + name + ", the other computer then stops sending data"
		labels[client.AnswerNew] = "No: separate device, " + name + " keeps sending data"
	}
	order := []string{client.AnswerSame, client.AnswerNew, client.AnswerLater}
	switch q.Recommended {
	case client.AnswerSame:
		labels[client.AnswerSame] += " (recommended)"
	case client.AnswerNew:
		labels[client.AnswerNew] += " (recommended)"
		order = []string{client.AnswerNew, client.AnswerSame, client.AnswerLater}
	}
	p := predecessorQuestionPrompt{Header: "Predecessor", Question: b.String()}
	for _, ans := range order {
		for _, v := range predecessorAnswers {
			if v.Answer == ans {
				p.Options = append(p.Options, promptOption{Label: labels[ans], Value: v.Value})
				p.commands = append(p.commands, cmd.with(v.Value))
			}
		}
	}
	p.NotPaired = "Not paired, " + codeStillValid + " To pair, enter one of these commands:\n" + strings.Join(p.commands, "\n")
	return p
}

// json ist die Frage für das Auswahlfenster.
func (p predecessorQuestionPrompt) json() string {
	b, _ := json.Marshal(p) // nur Texte, Marshal scheitert nicht
	return string(b) + "\n"
}

// ago formuliert eine Dauer als „vor … Stunden“ oder „vor … Tagen“.
func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return "less than an hour ago"
	case d < 48*time.Hour:
		h := int(d / time.Hour)
		return fmt.Sprintf("%d %s ago", h, plural(h, "hour", "hours"))
	}
	return fmt.Sprintf("%d days ago", int(d/(24*time.Hour)))
}

// osLabel nennt Betriebssystem und Architektur lesbar; unbekannte Werte bleiben, wie sie sind (bereinigt).
func osLabel(goos, arch string) string {
	name := map[string]string{"linux": "Linux", "darwin": "macOS", "windows": "Windows"}[goos]
	if name == "" {
		name = client.Clean(goos)
	}
	if name == "" {
		name = "unknown"
	}
	if arch = client.Clean(arch); arch != "" {
		name += ", " + arch
	}
	return name
}
