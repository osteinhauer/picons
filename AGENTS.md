# AGENTS.md – picons-update für KI-Agenten

Diese Datei richtet sich an KI-Agenten (Claude, Codex, Copilot …), die **picons-update auf einer Enigma2-Box einrichten** oder **einem Menschen dabei helfen** sollen. Sie beschreibt den Ablauf Schritt für Schritt, mit Prüfpunkten, erwarteten Ausgaben und Lösungen für typische Fehler. Für Änderungen am Code siehe [Entwicklung](#entwicklung) am Ende.

Ausführliche Doku für Menschen: [README.md](README.md). Das Matching ist im Abschnitt „Matching im Detail“ der README beschrieben.

---

## Kurzfakten

| | |
|---|---|
| Zweck | Senderliste der Box (OpenWebif-API) mit Picon-Sets von `http://picons.vuplus-support.org/` abgleichen, Picons ins Picon-Verzeichnis schreiben |
| Binary | ein statisches Binary, keine Abhängigkeiten, keine Laufzeit nötig |
| Download | `https://github.com/osteinhauer/picons/releases/latest/download/<asset>` |
| Assets | `picons-update-arm` (Box, ARMv7), `picons-update-amd64-linux`, `picons-update-amd64-darwin`, `picons-update-arm64-darwin`, `picons-update.exe` |
| Installationsort auf der Box | `/usr/local/bin/picons-update` |
| Config | `/etc/picons-update/config.yaml` (optional, YAML, unbekannte Schlüssel sind ein Fehler) |
| Zielverzeichnis | `/usr/share/enigma2/picon/` (Default) |
| Dateien im Zielverzeichnis | `.picons-update.report.json` (letzter Lauf), `.picons-update.lastrun`, `.picons-update.listings.json` (Dateizahlen der Listen) |
| Exit-Codes | `0` ok · `1` fatal · `2` Lauf mit Fehlern |
| Getestet auf | VU+ Uno 4K / Uno 4K SE, VTi 15 und VTi 16 (armv7l) |

**Befehle:** `run [--force]` · `check` · `lookup <name|ref>` · `info [--sources] [--filter X]` · `report` · `version`. Jeder Befehl hat `--help`.

---

## Regeln für Agenten

1. **Erst lesen, dann schreiben.** Prüfe mit `version`, `info --sources` und `check` (diese Befehle schreiben nichts), bevor du `run` startest. `run` schreibt ins Picon-Verzeichnis der Box.
2. **Frag vor Änderungen am System nach:** Installation nach `/usr/local/bin`, Anlegen von `/etc/picons-update/config.yaml`, Eintrag in die Crontab und der erste `run` brauchen das Okay des Menschen, außer er hat die Einrichtung ausdrücklich beauftragt.
3. **Lösche nichts im Picon-Verzeichnis.** Das Tool löscht selbst nie etwas. Vorhandene Picons, auch fremde, bleiben liegen.
4. **Zugangsdaten schützen:** Das OpenWebif-Passwort und die Pushover-Tokens gehören nur in die Config-Datei, mit Rechten `600`. Nicht in Chat-Antworten wiederholen, nicht in die Crontab-Zeile schreiben, nicht in Logs oder Tickets kopieren.
5. **Ausgaben ernst nehmen:** Jede Fehlermeldung nennt Ursache und Ort, oft auch die Lösung (z. B. den neuen Pfad einer Quelle). Arbeite mit dem Exit-Code und dem Report statt zu raten.
6. **Kein Neustart nötig:** Weder die Box noch Enigma2 muss für picons-update neu gestartet werden.

---

## Was du vom Menschen brauchst

Frag nur, was du nicht selbst herausfinden kannst:

| Info | Wofür | Selbst ermitteln? |
|---|---|---|
| Hostname/IP der Box | SSH, OpenWebif | nein |
| SSH-Zugang als `root` | Installation | prüfen: `ssh root@<box> true` |
| OpenWebif-Login (meist `root` + Box-Passwort), falls Authentifizierung aktiv ist | Senderliste lesen | prüfen: siehe Schritt 3 |
| Empfang: Satellit (Astra 19.2E, Hotbird 13.0E …), Kabel, DVB-T2 | passendes Picon-Set wählen | teilweise: Service-Refs zeigen den Namespace |
| Wunsch-Stil (transparent, dunkel, weiß …) und Auflösung | Picon-Set wählen | nein; ohne Wunsch: Default lassen |
| Pushover gewünscht? Token + User-Key | Benachrichtigung | nein, optional |

---

## Einrichtung auf der Box

Alle Befehle laufen per SSH auf der Box als `root`.

> ⚠️ Bei `ssh root@<box> '<befehl>'` (ohne Login-Shell) ist `/usr/local/bin` meist **nicht** im `PATH`. Rufe das Tool deshalb immer mit vollem Pfad auf: `/usr/local/bin/picons-update`.

### Schritt 1: Architektur prüfen

```sh
uname -m
```

| Ausgabe | Asset |
|---|---|
| `armv7l` | `picons-update-arm` ✅ (getestet) |
| `x86_64` | `picons-update-amd64-linux` |
| `aarch64`, `mips*` | kein fertiges Asset. Selbst bauen: siehe [Andere Architekturen](#andere-architekturen) |

### Schritt 2: Installieren

Direkt auf der Box (wget und curl können auf VTi-Images HTTPS):

```sh
mkdir -p /usr/local/bin
wget -O /usr/local/bin/picons-update \
  https://github.com/osteinhauer/picons/releases/latest/download/picons-update-arm
chmod 755 /usr/local/bin/picons-update
/usr/local/bin/picons-update version          # erwartet: picons-update 2.x.y
```

Kann die Box kein HTTPS: auf dem Rechner herunterladen und kopieren:
`scp -O picons-update-arm root@<box>:/usr/local/bin/picons-update` (`-O` erzwingt das klassische SCP-Protokoll, das Dropbear braucht).

### Schritt 3: OpenWebif-Zugriff klären

```sh
/usr/local/bin/picons-update check -c /dev/null -q | head -3
```

- Kommt eine Zusammenfassung (`… Sender: … gefunden …`): Es geht ohne Login, `username`/`password` bleiben leer.
- `Anmeldung fehlgeschlagen (401)`: Login nötig, Werte in Schritt 4 eintragen. Zum Testen: `--user root --password '<pw>'`.
- `nicht erreichbar`: Läuft OpenWebif? `wget -qO- http://localhost/api/statusinfo | head -c 200`

`-c /dev/null` heißt: Defaults ohne Config-Datei.

### Schritt 4: Config anlegen

Minimal (alles andere hat sinnvolle Defaults):

```sh
mkdir -p /etc/picons-update
cat > /etc/picons-update/config.yaml <<'EOF'
host: localhost
username: root
password: "HIER_PASSWORT"
EOF
chmod 600 /etc/picons-update/config.yaml
```

Vollständige Vorlage mit allen Schlüsseln: [`examples/config.yaml`](examples/config.yaml). Strings mit Sonderzeichen in Anführungszeichen setzen. Tippfehler bei Schlüsseln meldet das Tool als Fehler.

### Schritt 5: Quellen prüfen und ggf. anpassen

```sh
/usr/local/bin/picons-update info --sources
```

Erwartet: für jede Quelle `✓ im Index` und `✓ Verzeichnisliste: N PNG-Dateien`.

Die Default-Quellen passen zu **Astra 19.2E / Hotbird 13.0E und DVB-C/T2 in Deutschland**: NaseDC nach Name, dann LinuxLover2012 nach Referenz. Für anderen Empfang oder einen anderen Stil ein Set suchen:

```sh
/usr/local/bin/picons-update info --filter 220x132          # Tabelle: Stand, Auflösung, Farbe, Beschreibung, Pfad
/usr/local/bin/picons-update info --filter NaseDC -o json   # enthält auch "example"
```

Den `key` einer Quelle erkennst du am Feld `example` im JSON:
- `example` sieht aus wie `1_0_19_283D_3FB_1_C00000_0_0_0.png` → `key: ref`
- `example` ist ein Sendername wie `Das Erste HD.png` → `key: name`

Sets „by Name“ (`key: name`) treffen über Sendernamen unabhängig vom Empfangsweg. Sets nach Referenz passen nur zum jeweiligen Satelliten bzw. Netz. Bewährt: zuerst ein Namens-Set, danach ein Referenz-Set als Fallback.

```yaml
sources:
  - path: picons/NaseDC/by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XPicons_transparent_220x132_32bit_NaseDC
    key: name
  - path: picons/LinuxLover2012/ASTRA19_LINUXLOVER2012_HD_PICONS_FLUID_300x130_32BIT_KOMPLETT
    key: ref
```

Pfade genau so übernehmen, wie `info` sie anzeigt. Danach erneut `info --sources`.

### Schritt 6: Trockenlauf

```sh
/usr/local/bin/picons-update check
```

Erwartet: Exit 0 und eine Zusammenfassung wie
`1064 Sender: 982 gefunden · 16 fehlen · 66 übersprungen · 0 Fehler`.
Die Liste darunter zeigt fehlende Sender und Fehler. Einige fehlende sind normal (Testkanäle, exotische Sender).

Faustregel: Werden weniger als etwa 70 % der nicht übersprungenen Sender gefunden, passt das Set nicht zum Empfang. Dann zurück zu Schritt 5.

### Schritt 7: Erster echter Lauf

```sh
/usr/local/bin/picons-update run
```

Erwartet: Exit 0, Zusammenfassung mit `Dateien: N neu · M aktualisiert · K unverändert`. Dauer etwa 10–20 s für rund 1000 Sender. Ein zweiter Aufruf meldet `nichts zu tun`. Das ist korrekt und zeigt, dass der Lastrun-Mechanismus greift.

### Schritt 8: Cron einrichten

```sh
crontab -l 2>/dev/null | grep -v picons-update > /tmp/crontab.new
echo '0 * * * * /usr/local/bin/picons-update run > /tmp/picons-update.log 2>&1' >> /tmp/crontab.new
crontab /tmp/crontab.new && rm /tmp/crontab.new
crontab -l | grep picons-update
```

- Stündlich ist unkritisch: Ohne Änderungen beendet sich `run` nach etwa 1 s.
- Gibt es kein `crontab` (manche Images, z. B. VTi 16 ohne Zusatzpaket): `opkg update && opkg install cronie`.
- Immer den vollen Pfad in der Crontab verwenden.

### Schritt 9 (optional): Pushover

```yaml
pushover:
  token: "APP_TOKEN"
  user: "USER_KEY"
  priority: 0
  threshold: 50     # ab so vielen fehlenden Picons melden; 0 = nie wegen fehlender
```

Fehler (Exit 1 und 2) werden immer gemeldet, sobald `token` und `user` gesetzt sind.

### Abschluss-Check

```sh
/usr/local/bin/picons-update version
/usr/local/bin/picons-update report | head -5
ls -l /etc/picons-update/config.yaml      # -rw------- root
crontab -l | grep picons-update
```

---

## Vom Rechner aus (ohne Installation auf der Box)

Zum Ausprobieren oder für Boxen ohne passende Architektur:

```sh
picons-update check --host <box> --user root --password '<pw>'
picons-update lookup "Das Erste HD" --host <box> --user root --password '<pw>'
picons-update run --host <box> --user root --password '<pw>' --picon-dir ./picons   # lädt lokal
```

Das Tool kopiert nichts auf die Box. Lokal geladene Picons müsste man selbst übertragen (z. B. `scp -O ./picons/* root@<box>:/usr/share/enigma2/picon/`).

---

## Fehlersuche

Zuerst immer: Exit-Code, die Meldung auf stderr und `report` ansehen.

| Symptom / Meldung | Ursache | Lösung |
|---|---|---|
| `picons-update: not found` / `command not found` | `/usr/local/bin` nicht im `PATH` | vollen Pfad verwenden |
| `Exec format error` / `not found` trotz vorhandener Datei | falsche Architektur | `uname -m` prüfen, richtiges Asset |
| `Anmeldung fehlgeschlagen (401)` | OpenWebif verlangt Login | `username`/`password` in die Config |
| `OpenWebif … nicht erreichbar` | falscher `host` oder OpenWebif läuft nicht | auf der Box `host: localhost`; `wget -qO- http://localhost/api/statusinfo` |
| `liefert keine Sender – Kanalliste leer?` | Box hat keine Kanalliste | Kanalsuche oder Kanalliste einspielen |
| `Quelle "…" steht nicht im Picon-Index – Pfad geändert?` | Set auf dem Server umbenannt | einen der vorgeschlagenen Pfade (`ähnliche Sets im Index`) in `sources` übernehmen; `info --sources` |
| `Verzeichnisliste … nicht ladbar` / `enthält keine PNG-Dateien` | Server liefert keine Ordnerliste (mehr) | für diese Quelle `lookup: probe` setzen |
| `Verzeichnisliste nach N Versuchen unplausibel` | Liste leer oder > 20 % kleiner als zuletzt (bei neuem Stand nur, wenn sie sich noch ändert), auch nach ~12 min Backoff; meist wird das Set auf dem Server neu befüllt | abwarten, der nächste Cron-Lauf versucht es erneut. Hält es an: `info -s` prüfen; ist das Set wirklich kleiner, `run --force` |
| `Quelle … liefert keine Treffer (N Anfragen)` (Exit 2) | Set passt nicht zum Empfang oder Struktur geändert | anderes Set wählen (Schritt 5) |
| `N Sender mit Fehlern` (Exit 2) | Downloads trotz 2 Retries gescheitert (404 bei gelisteten Dateien: trotz 3 Nachläufen) | `report --errors`; meist vorübergehend, der nächste Cron-Lauf versucht es erneut |
| `Config … ungültig: … field X not found` | Tippfehler in der YAML | Schlüssel mit `examples/config.yaml` vergleichen |
| `nichts zu tun` | nichts geändert seit dem letzten erfolgreichen Lauf | korrekt. Erzwingen: `run --force` |
| Ein bestimmtes Logo fehlt | Name im Set anders geschrieben | `lookup "<Sender>"` zeigt Versuche und ähnliche Dateien (siehe unten) |
| Logos erscheinen nicht im Bild | Skin nutzt anderes Verzeichnis oder Namensschema | `picon_dir` prüfen (manche Skins: `/media/hdd/picon`, `/media/usb/picon`); `save_as: all` lassen |

### Einzelnen Sender analysieren

```sh
/usr/local/bin/picons-update lookup "ZDF HD"        # exakter Name
/usr/local/bin/picons-update lookup zdf             # Teilstring: alle passenden Sender
/usr/local/bin/picons-update lookup 1:0:19:2B66:3F2:1:C00000:0:0:0:   # Service-Referenz
```

So liest du die Ausgabe:
- `status: gefunden` plus `treffer`: welche Datei aus welchem Set, über welche Stufe (`exakt`, `leerzeichen`, `gross-klein`, `kompakt`).
- `status: fehlt`: Alle Versuche sind aufgelistet. `ähnliche Dateien` zeigt Kandidaten aus Namens-Sets. Steht dort das richtige Logo unter anderem Namen, gibt es zwei Wege: ein anderes Set wählen, das den Box-Namen trifft, oder das Picon von Hand unter `<Box-Sendername>.png` ablegen. Das Tool überschreibt es nur, wenn es selbst einen Treffer hat.
- `mehrdeutig: A | B`: Die Stufe `kompakt` hat mehrere Kandidaten gefunden und deshalb bewusst keinen gewählt.

### Report auswerten

```sh
/usr/local/bin/picons-update report                 # Zusammenfassung + fehlende + Fehler
/usr/local/bin/picons-update report --errors
/usr/local/bin/picons-update report --all -o csv    # alles, z. B. für eine Tabelle
/usr/local/bin/picons-update report --all -o json   # Felder: name, ref, status, source, stage, remote_file, attempts, written
cat /tmp/picons-update.log                          # Ausgabe des letzten Cron-Laufs
/usr/local/bin/picons-update run --force -v         # jede HTTP-Anfrage mit Status und Dauer
```

---

## Andere Architekturen

Für `aarch64`- oder MIPS-Boxen gibt es kein fertiges Asset. So baust du selbst (Go ≥ 1.24, ungetestet auf diesen Plattformen):

```sh
git clone https://github.com/osteinhauer/picons && cd picons
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o picons-update ./cmd/picons-update              # aarch64
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -o picons-update ./cmd/picons-update   # mipsel
```

---

## Entwicklung

Für Agenten, die den Code ändern:

- Aufbau: `cmd/picons-update` (CLI, cobra) und `internal/{config,webif,source,match,engine,report,notify}`. Kurzbeschreibung siehe README → Entwicklung.
- Prüfen: `go vet ./...` und `go test -race ./...`. Die End-to-End-Tests (`cmd/picons-update/e2e_test.go`) simulieren OpenWebif, Picon-Server und Pushover mit `httptest`. Neue Verhaltensweisen dort abdecken.
- Gegen eine echte Box ohne zu schreiben: `go run ./cmd/picons-update check -H <box> --user root --password '<pw>' -v`
- Bauen: `./build.sh` → `dist/`. Release: Tag `release/<version>` pushen, GitHub Actions baut und hängt die Binaries an.
- Prinzipien, die erhalten bleiben sollen: Fehler nie als „fehlt“ verschlucken; bei Exit ≠ 0 kein Lastrun; nie löschen; nur Geändertes atomar schreiben; Matching nur über klar definierte Stufen, nie raten.
