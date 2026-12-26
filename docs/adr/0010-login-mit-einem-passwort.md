# ADR-0010: Login mit einem Passwort

Status: accepted
Datum: 2026-12-26

## Kontext

Bis Version 1 hatte EasyPlan keine eigene Authentifizierung, den Zugriff sollte ein Reverse Proxy regeln. Seit das Image öffentlich ist, genügt das nicht mehr: Wer den Proxy vergisst oder den Port falsch bindet, legt alle Daten und den Download der ganzen Datenbank offen, auch im eigenen Netz.

Die Leitplanken bleiben: ein Binary, eine SQLite-Datei, Konfiguration über die Umgebung, keine Einstellungsseite.

Es gab drei Wege:

- **Benutzerkonten in der Datenbank.** Sie brauchen Seiten für das Anlegen, das Ändern und das Zurücksetzen. Für eine App mit einer Person ist das zu viel.
- **HTTP Basic.** Ohne Sitzung und ohne Seite, aber ohne Abmelden, unbequem auf dem Handy und schlecht mit Passwort-Managern.
- **Ein Passwort aus der Umgebung mit einer Sitzung im Cookie.**

## Entscheidung

- Das Passwort kommt aus `EASYPLAN_PASSWORD` oder aus der Datei in `EASYPLAN_PASSWORD_FILE` und hat mindestens 12 Zeichen.
- Ohne Passwort startet das Programm nicht. Nur `EASYPLAN_AUTH=off` schaltet den Login ab.
- Geschützt ist alles, ausser `/health`, `/login` und `/static/`. Eine neue Route ist damit von selbst geschützt.
- Eine Sitzung hat ein zufälliges Token von 32 Byte. Das Cookie ist `HttpOnly` und `SameSite=Lax`, hinter HTTPS auch `Secure`. In der Datenbank steht nur `HMAC-SHA256(Passwort, Token)`.
- Eine Sitzung endet 30 Tage nach dem letzten Besuch, durch Abmelden oder durch ein neues Passwort.
- Nach zehn falschen Passwörtern ist alle 30 Sekunden ein weiterer Versuch möglich. Die Grenze gilt für alle Besucher zusammen, weil hinter einem Proxy alle dieselbe Adresse haben und `X-Forwarded-For` gefälscht sein kann.
- Skripte holen das Backup mit HTTP Basic. Das gilt nur für `POST /backup`.

## Konsequenzen

- Bestehende Installationen brauchen die neue Variable, darum ist es die Version 2.0.0.
- Das Passwort steht im Klartext in der Umgebung oder in der Datei. Wer dort lesen kann, hat meist auch Zugriff auf die Datenbank. Eine Kopie der Datenbank enthält weder das Passwort noch gültige Token.
- Wer dauernd falsche Passwörter sendet, kann neue Anmeldungen verzögern. Angemeldete Geräte merken davon nichts.
- Der Login ersetzt kein TLS. Ohne HTTPS gehen Passwort und Cookie im Klartext durch das Netz.
- Die Prüfung der Herkunft aus [ADR-0005](0005-origin-pruefung-statt-csrf-token.md) bleibt und schützt jetzt die Sitzung.
