# Erinnerungen

EasyPlan kann über [Pushover](https://pushover.net) ans Handy melden, was bald fällig ist. Ohne die beiden Schlüssel ist die Funktion aus.

## Was gemeldet wird

| Meldung | Wann | Ton |
|---|---|---|
| Seltene Zahlung: einmalig, jährlich, alle zwei Monate oder seltener, alle fünf Wochen oder seltener | einmal, 7 Tage vorher | ja |
| Übersicht aller Zahlungen der nächsten 7 Tage mit Summe | sonntags | nein |

- Höchstens eine Meldung pro Tag, ab 09:00. Ist nichts fällig, kommt keine.
- Miete, Krankenkasse und andere häufige Zahlungen stehen nur in der Übersicht am Sonntag.
- Fällt eine seltene Zahlung auf den Sonntag der Übersicht, kommt eine gemeinsame Meldung mit Ton.
- Deaktivierte Konten und beendete Einträge zählen nicht.

So sieht eine Meldung aus:

```text
Bald fällig: CHF 335
Serafe: CHF 335, in 7 Tagen (Sa 20.03.)
```

## Einrichten

1. Die App Pushover auf dem Handy installieren und ein Konto anlegen. Der **User Key** steht auf der Startseite von pushover.net. Pushover ist nach der Testphase kostenpflichtig (einmalig pro Plattform).
2. Unter [pushover.net/apps/build](https://pushover.net/apps/build) eine Anwendung „EasyPlan“ anlegen. Sie bekommt einen **API Token**.
3. Beide Schlüssel ins `.env` schreiben und den Container neu erstellen:

```bash
EASYPLAN_PUSHOVER_TOKEN='der-api-token'
EASYPLAN_PUSHOVER_USER='der-user-key'
```

```bash
docker compose up -d
docker compose exec easyplan /easyplan notify-test
```

Der letzte Befehl schickt eine Testmeldung. Ein falscher Schlüssel steht als Fehler in der Ausgabe.

## Wenn etwas nicht klappt

- War der Server am Morgen aus, holt er die Meldung am selben Tag nach. Seltene Zahlungen holt er auch an späteren Tagen nach, die Übersicht vom Sonntag nicht.
- Ist Pushover nicht erreichbar, versucht er es nach 15 Minuten wieder. Lehnt Pushover die Meldung ab, etwa wegen eines falschen Schlüssels, versucht er es am nächsten Tag oder nach einem Neustart.
- Fehler stehen im Log als `cannot send the reminder`, ohne die Schlüssel.
- Ein neuer seltener Eintrag, der in weniger als 7 Tagen fällig ist, bekommt in der Regel keine eigene Meldung. Er wurde gerade erst erfasst und steht auf dem Dashboard.

## Datenschutz

Name, Betrag und Tag der Zahlungen gehen an die Server von Pushover und erscheinen auf dem Sperrbildschirm. Kontonamen und Notizen bleiben auf dem Server. Der Container braucht für die Meldungen Zugriff auf `api.pushover.net` über HTTPS.
