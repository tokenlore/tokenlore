import type { Register } from 'claude-code'
import { firstLine, handled, runDirect, shMissing } from './direct.ts'

// Auswahlfenster für /tokenlore:email ohne Argument. Das Fenster öffnet Claude Code selbst, ohne dass Claude es
// liest; deshalb darf es die Adresse zeigen. Die Textausgabe des Befehls liest Claude mit: Sie nennt nur die Stufe.
// Mit Argument (off|short|full) ruft das Modul `email <stufe>` selbst und zeigt die Ausgabe (direct.ts).

type Choice = {
  mode: string
  account?: { from: string; short: string; full: string }
}

const LEVELS = [
  { mode: 'off', name: 'Off' },
  { mode: 'short', name: 'Short' },
  { mode: 'full', name: 'Full' },
] as const

// options baut die Optionen des Fensters. Ohne bekannte Adresse nennen sie nur die Stufen.
export function options(c: Choice): string[] {
  const a = c.account
  return [
    'Off – send nothing',
    a ? `Short – ${a.short}` : 'Short – shortened address',
    a ? `Full – ${a.full}` : 'Full – whole address',
  ]
}

// levelOf ist die Stufe zu einer Antwort des Fensters, undefined für Überspringen oder eigenen Text.
export function levelOf(c: Choice, answer: string): (typeof LEVELS)[number] | undefined {
  const i = options(c).indexOf(answer.trim())
  return i < 0 ? undefined : LEVELS[i]
}

// chooseLevel zeigt das Auswahlfenster und setzt die gewählte Stufe. Die Meldung beginnt mit ✓ (gesetzt), · (nichts
// geändert) oder ✗ (Fehler). undefined heißt: Stufe und Adresse nicht lesbar,
// der Aufrufer nimmt seinen Rückfall. /tokenlore:menu ruft es auch.
export async function chooseLevel($: any): Promise<{ text: string } | undefined> {
  const bin = `${$.plugin.root}/bin/tokenlore`
  let c: Choice
  try {
    const r = await $.process.run(['sh', bin, 'email', '--json'])
    if (r.exitCode !== 0) {
      return undefined
    }
    c = JSON.parse(r.stdout) as Choice
  } catch {
    return undefined
  }

  const current = LEVELS.find(l => l.mode === c.mode)?.name ?? 'Off'
  let answer: string
  try {
    answer = await $.ui.ask(
      `How much of your email address should tokenlore send? The level applies to all accounts; it is set to ${current}.`,
      { header: 'Email', options: options(c) },
    )
  } catch {
    return { text: `· Canceled, the level stays ${current}.` }
  }

  const level = levelOf(c, answer)
  if (!level) {
    return { text: `· Nothing chosen, the level stays ${current}.` }
  }
  // Die Meldungen von `email <stufe>` nennen keine Adresse; sie dürfen in den Chat.
  const failure = await $.process
    .run(['sh', bin, 'email', level.mode])
    .then((r: any) => (r.exitCode === 0 ? '' : firstLine(r)))
    .catch(async () => ((await shMissing($)) ? 'sh could not be started.' : "tokenlore didn't finish."))
  if (failure !== '') {
    return { text: `✗ Not saved, the level stays ${current}. ${failure}`.trim() }
  }

  return { text: `✓ Email level: ${current} → ${level.name}` }
}

export const register: Register = on => {
  on('command.run', { command: 'tokenlore:email' }, async ($, e, next) => {
    if (e.args.trim() !== '') {
      return (handled(e.args) && (await runDirect($, 'email', e.args))) || next(e)
    }
    return (await chooseLevel($)) ?? next(e)
  }).catch(($, e, next) => next(e)) // Fehler im Modul: der Befehl läuft wie ohne Auswahlfenster
}
