# ADR-0011: Erinnerungen, die nicht nerven

Status: accepted
Datum: 2026-12-26

## Kontext

Eine Erinnerung nützt nur, solange man sie liest. Wer jeden Monat für Miete, Krankenkasse und Internet eine Meldung bekommt, schaltet sie bald ab und verpasst dann die Jahresrechnung.

## Entscheidung

- Gemeldet wird über Pushover: ein HTTPS-Aufruf mit der Standardbibliothek, kein eigener Dienst.
- Seltene Zahlungen (seltener als etwa monatlich) werden einmal gemeldet, 7 Tage vorher und mit Ton.
- Häufige Zahlungen stehen nur in einer lautlosen Übersicht am Sonntag.
- Höchstens eine Meldung pro Tag, ab 09:00, keine ohne Inhalt.
- Die Werte sind fest und keine Einstellungen.
- Die Datenbank merkt sich in `reminders`, bis zu welchem Tag die Erinnerungen erledigt sind. Das ist kein abgeleiteter Wert, sondern die einzige Spur einer gesendeten Meldung.

## Konsequenzen

- Ein Neustart schickt nichts doppelt. Bricht das Programm genau zwischen Senden und Speichern ab, kommt eine Meldung zweimal.
- Namen und Beträge gehen an einen fremden Dienst, aber nur, wenn die Schlüssel gesetzt sind.
- Ein anderer Dienst wie ntfy braucht nur einen weiteren Sender im Paket `internal/notify`.
