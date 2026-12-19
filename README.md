<div align="center">

# 📺 picons-update

**Die richtigen Senderlogos auf deiner Enigma2-Box, automatisch und nachvollziehbar.**

[![Build](https://github.com/osteinhauer/picons/actions/workflows/go.yml/badge.svg)](https://github.com/osteinhauer/picons/actions/workflows/go.yml)
[![Release](https://img.shields.io/github/v/release/osteinhauer/picons?label=release)](https://github.com/osteinhauer/picons/releases/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/osteinhauer/picons)](go.mod)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)

</div>

`picons-update` liest die Senderliste deiner Box (VU+ oder eine andere Enigma2-Box mit [OpenWebif](https://github.com/E2OpenPlugins/e2openplugin-OpenWebif)) und sucht für jeden Sender das passende Picon in den Sets auf [picons.vuplus-support.org](http://picons.vuplus-support.org/). Die Picons landen direkt im Picon-Verzeichnis der Box. Das Tool ist ein einzelnes statisches Binary ohne Abhängigkeiten und läuft per Cron direkt auf der Box.

```console
root@vuuno4kse:~# picons-update run
run am 19.12.2026 10:20, Dauer 12s, Exit 0
1064 Sender: 982 gefunden · 16 fehlen · 66 übersprungen · 0 Fehler
Dateien: 1877 neu · 3 aktualisiert · 84 unverändert
Quelle 1: picons/NaseDC/by_Name_…_NaseDC [name/listing, Stand 17.12.2026, 8951 Dateien] 978/998 Treffer
Quelle 2: picons/LinuxLover2012/…_KOMPLETT [ref/listing, Stand 16.06.2026, 965 Dateien] 4/20 Treffer
```

---

## ✨ Features

- **🎯 Mehrere Quellen mit Fallback:** eine geordnete Liste von Picon-Sets. Das erste Set mit Treffer gewinnt, egal ob es nach Sendername oder nach Service-Referenz sortiert ist.
- **⚡ Schnell und schonend:** Pro Set wird einmal die Verzeichnisliste geladen und lokal abgeglichen. Danach kommen nur echte Treffer, 4 parallel. 1000+ Sender brauchen etwa 1 s für die Prüfung und etwa 12 s für den Erstlauf.
- **🔍 Diagnose auf Knopfdruck:** `lookup` zeigt für einen Sender jeden Versuch und schlägt ähnliche Dateinamen vor. Aus „warum fehlt mein Logo?“ wird „ah, im Set heißt es `Das Erste HD.png`“.
- **🚨 Fehler werden nicht verschluckt:** Ein geänderter Pfad auf dem Server, kaputte Downloads und ein OpenWebif ohne Login führen zu einer klaren Meldung, einem eindeutigen Exit-Code und einer Pushover-Nachricht.
- **💾 Flash-freundlich:** Geschrieben wird nur, was sich geändert hat, und zwar atomar, sodass Enigma2 nie halbe Dateien sieht. Gelöscht wird nichts.
- **😴 Idempotent:** Hat sich weder bei den Quellen noch bei der Senderliste oder der Config etwas geändert, macht `run` einfach nichts.
- **📋 Report pro Lauf:** Jeder Lauf hinterlässt einen JSON-Report, den `report` als Tabelle, CSV oder JSON aufbereitet.

## 🔄 So funktioniert's

```mermaid
flowchart LR
    A[picon_info.txt] -->|Quellen im Index?| B{ok?}
    B -- nein --> X[❌ Exit 1<br/>+ ähnliche Pfade]
    B -- ja --> C[OpenWebif:<br/>Senderliste]
    C --> D[Verzeichnislisten<br/>der Quellen]
    D --> E[Abgleich je Sender<br/>exakt → Leerzeichen → Groß/Klein → kompakt<br/>Quelle 1 → Quelle 2 …]
    E --> F[Download<br/>4 parallel, 2 Retries]
    F --> G[nur Geändertes<br/>atomar schreiben]
    G --> H[Report + Lastrun<br/>+ Pushover]
```

Die **Dateinamen** sind:

| Schlüssel | Beispiel |
|---|---|
| `name` | `Das Erste HD.png` (Sendername, `/` entfernt) |
| `ref`  | `1_0_19_283D_3FB_1_C00000_0_0_0.png` (Service-Referenz, `:` → `_`) |

Pro Quelle wird in **Stufen** gesucht. Die erste Stufe mit Treffer gewinnt, danach kommt die nächste Quelle:

| Stufe | Box-Sender | passt auf Datei im Set |
|---|---|---|
| `exakt` | `Das Erste HD` | `Das Erste HD.png` |
| `leerzeichen` | `ZDF  HD`, `" Das Erste HD "` | `ZDF HD.png`, `Das Erste HD.png` |
| `gross-klein` | `One HD`, `Kika hd` | `ONE HD.png`, `KIKA HD.png` |
| `kompakt` | `ZDF info HD`, `ZDF-info HD` | `ZDFinfo HD.png` (ohne Leerzeichen, `-` und `_`) |

`kompakt` greift nur bei Quellen mit `key: name` und nur, wenn **genau eine** Datei passt. Bei mehreren Kandidaten gilt der Sender als fehlend, und `lookup` zeigt sie als `mehrdeutig`. Mit `lookup: probe` gibt es nur `exakt` und `leerzeichen`, weil dort keine Dateiliste vorliegt. Geladen wird immer die echte Datei aus dem Set, gespeichert wird sie unter dem Namen der Box.

Mit `save_as: all` (Default) wird jedes Picon unter **beiden** Namen gespeichert, damit jeder Skin es findet. Sender, deren Name nur aus Punkten besteht, sowie `… SID 0x…` und `(...)` werden übersprungen.

## 🚀 Schnellstart

**Auf der Box** (ARMv7, z.B. VU+ Uno/Duo/Ultimo 4K):

```sh
wget -O /usr/local/bin/picons-update \
  https://github.com/osteinhauer/picons/releases/latest/download/picons-update-arm
chmod +x /usr/local/bin/picons-update

picons-update info --sources   # passen die Quellen?
picons-update check            # was würde gefunden?
picons-update run              # los geht's
```

**Vom Rechner aus** (testen, ohne die Box anzufassen):

```sh
picons-update check  --host vuuno4kse --user root --password '…'
picons-update run    --host vuuno4kse --picon-dir ./picons   # lädt in ein lokales Verzeichnis
```

> Binaries für Linux, macOS (Intel und Apple Silicon) und Windows gibt es unter [Releases](https://github.com/osteinhauer/picons/releases/latest).

## 🧰 Befehle

| Befehl | Wofür |
|---|---|
| `run [--force]` | Picons laden und schreiben. Für Cron gedacht. Tut nichts, wenn sich nichts geändert hat. |
| `check` | Abgleich ohne Download und ohne Schreiben. Listet fehlende Sender und Fehler. |
| `lookup <name\|ref>` | Einen Sender durchleuchten: Versuche, Treffer, ähnliche Dateien. |
| `info [--filter X]` | Alle Picon-Sets auf dem Server mit Stand, Auflösung und Pfad. |
| `info --sources` | Konfigurierte Quellen prüfen: im Index? Verzeichnisliste ladbar? |
| `report` | Den letzten `run` anzeigen. |
| `version` | Version anzeigen. |
| `completion` | Shell-Completion für bash, zsh, fish und PowerShell. |

**Globale Flags:** `-c/--config`, `-H/--host`, `--user`, `--password`, `-d/--picon-dir`, `-j/--concurrency`, `-v/--verbose` (jede HTTP-Anfrage), `-q/--quiet`.

**Ausgabe** von `check`, `report` und `lookup`: `-o table|csv|json`. Filter für `check` und `report`: `--missing`, `--errors`, `--skipped`, `--all` (Default: fehlende und Fehler).

### 🔍 `lookup`: warum fehlt mein Logo?

```console
$ picons-update lookup "Das Erste HD (T2)"
Das Erste HD (T2)  [TV]
  ref:     1:0:19:283E:3FB:1:FFFF0000:0:0:0:
  status:  fehlt
  versuche:
    by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XP…  exakt        "Das Erste HD (T2).png"                 nicht in Liste
    by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XP…  gross-klein  "das erste hd (t2).png"                 nicht in Liste
    by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XP…  kompakt      "daserstehd(t2).png"                    nicht in Liste
    ASTRA19_LINUXLOVER2012_HD_PICONS_FLUI…  exakt        "1_0_19_283E_3FB_1_FFFF0000_0_0_0.png"  nicht in Liste
    ASTRA19_LINUXLOVER2012_HD_PICONS_FLUI…  gross-klein  "1_0_19_283e_3fb_1_ffff0000_0_0_0.png"  nicht in Liste
  ähnliche Dateien in picons/NaseDC/by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XPicons_transparent_220x132_32bit_NaseDC:
    Das Erste HD.png
    DAS ERSTE.png
    Das Erste.png
    DE - DAS ERSTE HD.png
    E! HD.png
```

Und so sieht ein Treffer über die Stufe `kompakt` aus. Auf der Box heißt der Sender „ZDF info HD“, im Set `ZDFinfo HD.png`:

```console
$ picons-update lookup "ZDF info HD"
ZDF info HD  [TV]
  ref:     1:0:19:2B8E:3F2:1:FFFF0000:0:0:0:
  status:  gefunden
  treffer: ZDFinfo HD.png  →  http://picons.vuplus-support.org/picons/NaseDC/by_Name_…/ZDFinfo%20HD.png
  versuche:
    by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XP…  exakt        "ZDF info HD.png"  nicht in Liste
    by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XP…  gross-klein  "zdf info hd.png"  nicht in Liste
    by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XP…  kompakt      "zdfinfohd.png"    Treffer: ZDFinfo HD.png
```

Gesucht werden kann nach exaktem Namen, Service-Referenz oder einem Teilstring: `lookup zdf` zeigt ZDF HD, ZDFinfo HD, zdf_neo HD usw. Bei Tippfehlern kommt ein `meintest du: …`, etwa `lookup "Das Erstee"` → `meintest du: Das Erste HD`.

### 📊 `check` und `report` weiterverarbeiten

```sh
picons-update check -o csv > fehlend.csv
picons-update report --errors
picons-update report --all -o json | jq '.services[] | select(.stage == "kompakt")'
```

## ⚙️ Konfiguration

`/etc/picons-update/config.yaml`. Die Datei ist **optional**, jeder Wert hat einen Default, und Flags überschreiben die Datei. Tippfehler in Schlüsseln werden als Fehler gemeldet und nicht ignoriert. Ein vollständiges Beispiel steht in [`examples/config.yaml`](examples/config.yaml).

```yaml
host: localhost            # OpenWebif; auf der Box: localhost
username: root
password: geheim

picon_dir: /usr/share/enigma2/picon/
save_as: all               # name | ref | all

sources:                   # die erste Quelle mit Treffer gewinnt
  - path: picons/NaseDC/by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XPicons_transparent_220x132_32bit_NaseDC
    key: name              # Picons nach Sendername
  - path: picons/LinuxLover2012/ASTRA19_LINUXLOVER2012_HD_PICONS_FLUID_300x130_32BIT_KOMPLETT
    key: ref               # Picons nach Service-Referenz
    lookup: listing        # listing (Default) | probe

pushover:
  token: …
  user: …
  priority: 0              # -2 … 2
  threshold: 50            # ab so vielen fehlenden Picons melden (0 = nie)
```

| Schlüssel | Default | Bedeutung |
|---|---|---|
| `host` | `localhost` | Box mit OpenWebif, mit oder ohne `http://` |
| `username` / `password` | leer | Login für OpenWebif (Basic Auth) |
| `server` | `http://picons.vuplus-support.org/` | Picon-Server |
| `picon_dir` | `/usr/share/enigma2/picon/` | Zielverzeichnis |
| `save_as` | `all` | `name`, `ref` oder beides |
| `concurrency` | `4` | parallele Downloads (1–32) |
| `timeout` | `30s` | pro HTTP-Anfrage |
| `sources` | NaseDC (name), LinuxLover (ref) | geordnete Quellenliste |
| `pushover.*` | aus | Benachrichtigungen |

**Passende Sets finden:** `picons-update info --filter 220x132` zeigt alle Sets mit Pfad. Den Pfad kopierst du dann einfach nach `sources`.

### `lookup: listing` oder `probe`?

- **`listing`** (Default): lädt einmal die Verzeichnisliste des Sets (nginx autoindex) und gleicht lokal ab. Das ist schnell und robust und ermöglicht Ähnlichkeitsvorschläge. Ist die Liste leer oder nicht ladbar, ist das ein fataler Fehler.
- **`probe`**: fragt pro Sender auf Verdacht an, wie in früheren Versionen. Das ist der Plan B, falls der Server keine Verzeichnislisten mehr ausliefert.

## 🚦 Exit-Codes und Fehlerbehandlung

| Exit | Bedeutung | Lastrun | Pushover |
|---|---|---|---|
| **0** | alles ok. Fehlende Picons sind kein Fehler | ✅ geschrieben | ab `threshold` fehlenden |
| **1** | fatal: Config ungültig, OpenWebif nicht erreichbar oder 401, Index oder Verzeichnisliste nicht ladbar, **Quelle nicht im Index**, Schreibfehler | ❌ | ✅ |
| **2** | Lauf mit Fehlern: Downloads nach 2 Retries gescheitert (Timeout, 5xx), Datei ist kein PNG, oder **eine Quelle liefert 0 Treffer** bei ≥ 20 Anfragen | ❌ | ✅ |

Weil bei Exit 1 und 2 **kein Lastrun** geschrieben wird, versucht es der nächste Cron-Lauf automatisch noch einmal.

### 🕵️ „Der Pfad auf dem Server hat sich geändert“

Das ist der Klassiker: Die Uploader benennen ihre Sets gelegentlich um. Früher führte das zu tausenden 404ern, die still als „fehlt“ gezählt wurden. Heute sieht es so aus:

```console
$ picons-update run
Fehler: Quelle "picons/NaseDC/by Name_13.0&19.2E_DVB-C_T2_NaseDC_XPicons_transparent_220x132_32 Bit_NaseDC" steht nicht im Picon-Index – Pfad geändert?
  ähnliche Sets im Index:
    picons/NaseDC/by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XPicons_transparent_220x132_32bit_NaseDC  (Stand 17.12.2026)
```

Exit 1, Pushover geht raus, und der neue Pfad steht gleich dabei. Steht ein Set zwar im Index, liefert aber keinen einzigen Treffer, greift die 0-Treffer-Regel (Exit 2).

## 📁 Dateien auf der Box

| Datei | Inhalt |
|---|---|
| `/usr/local/bin/picons-update` | Binary |
| `/etc/picons-update/config.yaml` | Config |
| `<picon_dir>/.picons-update.report.json` | Report des letzten `run`: pro Sender Status, Quelle, Abgleichsstufe, alle Versuche, geschriebene Dateien |
| `<picon_dir>/.picons-update.lastrun` | Fingerabdruck aus dem Stand aller Quellen, der Senderliste und der Config |

**Cron** (stündlich, Log nach `/tmp`):

```cron
0 * * * * /usr/local/bin/picons-update run > /tmp/picons-update.log 2>&1
```

Das Log enthält Zeitstempel im `key=value`-Format. Mit `-v` steht dort jede HTTP-Anfrage mit Status und Dauer.

## 🛠️ Entwicklung

```sh
go test -race ./...                               # Unit- und End-to-End-Tests
go run ./cmd/picons-update check -H vuuno4kse -v  # gegen echte Box, ausführlich
./build.sh                                        # alle Plattformen nach dist/
```

```
cmd/picons-update   CLI (cobra): run, check, lookup, info, report, version
internal/config     YAML laden, Defaults, Validierung
internal/webif      Senderliste aus dem OpenWebif
internal/source     picon_info.txt, Verzeichnislisten, Probe, HTTP mit Retry
internal/match      Dateinamen, Skip-Regeln, Ähnlichkeitssuche
internal/engine     Ablauf: prüfen, abgleichen, laden, atomar schreiben, Lastrun
internal/report     JSON-Report, Ausgabe als Tabelle/CSV/JSON
internal/notify     Pushover
```

Die End-to-End-Tests in `cmd/picons-update/e2e_test.go` simulieren OpenWebif, Picon-Server und Pushover mit `httptest`. Abgedeckt sind ein normaler Lauf, Lastrun, eine Quelle, die nicht im Index steht, die 0-Treffer-Regel, 5xx mit Retry, der Pushover-Schwellwert, `lookup` und ein 401 vom OpenWebif.

**Release:** Ein Tag `release/<version>` baut über GitHub Actions alle Binaries und hängt sie an das Release.

## 🙏 Danke

An die Picon-Bastler auf [vuplus-support.org](https://www.vuplus-support.org/), allen voran **NaseDC** und **LinuxLover2012**, ohne deren Sets dieses Tool nichts zu tun hätte.

## 📄 Lizenz

[GPL-3.0](LICENSE)
