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

> 🤖 **Einrichtung mit einem KI-Agenten?** Gib deinem Agenten (Claude, Codex, Copilot …) die [`AGENTS.md`](AGENTS.md). Dort steht Schritt für Schritt, wie er picons-update auf deiner Box einrichtet, prüft und Fehler eingrenzt, oder wie er dir dabei hilft. Zum Beispiel: *„Lies https://github.com/osteinhauer/picons/blob/main/AGENTS.md und richte picons-update auf meiner Box ein.“*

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

Wie ein Sender genau seinem Picon zugeordnet wird, steht unter [🧩 Matching im Detail](#-matching-im-detail).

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

Die vollständige Einrichtung mit Config, Auswahl der Quellen, Cron, Pushover und Fehlersuche steht Schritt für Schritt in der [`AGENTS.md`](AGENTS.md). Sie ist für KI-Agenten geschrieben, lässt sich aber genauso von Hand abarbeiten.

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

- **`listing`** (Default): lädt einmal die Verzeichnisliste des Sets (nginx autoindex) und gleicht lokal ab. Das ist schnell und robust und ermöglicht Ähnlichkeitsvorschläge. Ist die Liste nicht ladbar, ist das ein fataler Fehler.
  - **Plausibilitätscheck:** Ist die Liste leer oder um mehr als 20 % kleiner als beim letzten Lauf, wird das Set auf dem Server vermutlich gerade neu befüllt. `run` lädt die Liste dann mit Backoff erneut (30 s, 1, 2, 4, 5 min, etwa 12½ min insgesamt) und bricht erst danach ab (Exit 1). `check` und `lookup` prüfen genauso, warten aber nicht. Hat sich der Stand im Index geändert, kann das Set wirklich kleiner sein: Dann übernimmt `run` die kleinere Liste, wenn ihre Dateizahl nach allen Versuchen stabil ist (`check` und `lookup` sofort, mit Warnung). Ist ein Set wirklich kleiner geworden, ohne dass sich der Stand geändert hat, übernimmt `run --force` die neue Anzahl.
  - **404 trotz Eintrag:** Liefert eine gelistete Datei beim Download 404, lädt `run` sie am Ende nach 20, 40 und 80 s noch einmal. Erst danach zählt sie als Fehler (Exit 2).
- **`probe`**: fragt pro Sender auf Verdacht an, wie in früheren Versionen. Das ist der Plan B, falls der Server keine Verzeichnislisten mehr ausliefert.

## 🧩 Matching im Detail

So kommt ein Sender von der Box zu seinem Picon. Das Beispiel ist der Sender **„ZDF info HD“** mit der Service-Referenz `1:0:19:2B8E:3F2:1:FFFF0000:0:0:0:`.

### 1. Überspringen

Manche Einträge der Senderliste sind keine echten Sender. Sie werden gar nicht erst gesucht und zählen als „übersprungen“:

| Regel | Beispiele |
|---|---|
| Name besteht nur aus Punkten (und Leerzeichen) | `.`, `...`, `" . "` |
| Name ist eine SID | `1a SID 0x2F`, `12B SID 0xff` |
| Name ist `(...)` | `(.)`, `(...)` |

### 2. Suchschlüssel bilden

Jede Quelle hat einen `key`. Er legt fest, welchen Dateinamen das Tool im Set sucht:

| `key` | Regel | „ZDF info HD“ wird zu |
|---|---|---|
| `name` | Sendername + `.png`, `/` wird entfernt | `ZDF info HD.png` |
| `ref`  | Service-Referenz, `:` → `_`, abschließendes `_` weg, + `.png` | `1_0_19_2B8E_3F2_1_FFFF0000_0_0_0.png` |

### 3. Suchen: Quellen nacheinander, je Quelle in Stufen

Die Quellen werden in der konfigurierten Reihenfolge durchsucht. Innerhalb einer Quelle wird der Abgleich Stufe für Stufe lockerer. **Der erste Treffer gewinnt.** Ein Treffer in einer lockeren Stufe von Quelle 1 schlägt also einen exakten Treffer in Quelle 2. So bleibt das Wunsch-Set vorn, und das Fallback-Set füllt nur die Lücken.

| Stufe | Was angeglichen wird (auf beiden Seiten) | Box-Sender | Datei im Set |
|---|---|---|---|
| `exakt` | nichts, Zeichen für Zeichen gleich | `Das Erste HD` | `Das Erste HD.png` |
| `leerzeichen` | mehrere Leerzeichen → eins, Leerzeichen am Rand weg (nur im Namen vor `.png`) | `ZDF  HD`, `" Das Erste HD "` | `ZDF HD.png`, `Das Erste HD.png` |
| `gross-klein` | wie `leerzeichen`, zusätzlich Groß-/Kleinschreibung egal | `One HD`, `Kika  hd` | `ONE HD.png`, `KIKA HD.png` |
| `kompakt` | klein geschrieben, **ohne** Leerzeichen, `-` und `_` | `ZDF info HD`, `ZDF-info HD`, `Nick/Comedy Central+1` | `ZDFinfo HD.png`, `Nick_Comedy Central+1.png` |

Alles andere bleibt, wie es ist: Punkte, `+`, `&`, `!`, Klammern und Umlaute müssen übereinstimmen. Aus „Das Erste HD (T2)“ wird deshalb nie `Das Erste HD.png`, so etwas zeigt nur `lookup` als Vorschlag an.

**Schutz vor falschen Treffern**
- `kompakt` gilt nur für Quellen mit `key: name`. Bei Referenzen würden ohne `_` verschiedene Refs gleich aussehen, etwa `1_0_1_293_…` und `1_0_12_93_…`.
- `kompakt` greift nur, wenn **genau eine** Datei im Set passt. Passen mehrere, zum Beispiel `Sky One.png` und `SkyOne.png`, gibt es in dieser Stufe keinen Treffer. Im Report steht dann `mehrdeutig: Sky One.png | SkyOne.png`, und die Suche geht mit der nächsten Quelle weiter.
- Passen in `leerzeichen` oder `gross-klein` mehrere Dateien (etwa `KIKA HD.png` und `KiKA HD.png`), gewinnt die alphabetisch erste. Das ist deterministisch und unkritisch, weil es dasselbe Logo in anderer Schreibweise ist.

**Durchlauf für „ZDF info HD“**

```
Quelle 1  NaseDC (key: name)
  exakt        "ZDF info HD.png"   ✗
  leerzeichen  (ändert nichts, wird übersprungen)
  gross-klein  "zdf info hd.png"   ✗
  kompakt      "zdfinfohd.png"     ✓ → ZDFinfo HD.png   ← Treffer, Suche endet
Quelle 2  LinuxLover (key: ref)    (wird nicht mehr gefragt)
```

### 4. Laden und speichern

- Geladen wird immer die **echte Datei aus dem Set** (`ZDFinfo HD.png`). Sie wird geprüft: Ist es keine PNG-Datei, zum Beispiel eine HTML-Fehlerseite, gilt das als Fehler.
- Gespeichert wird unter dem Namen, den **die Box** erwartet. Mit `save_as: all` (Default) entstehen beide Dateien:
  `ZDF info HD.png` und `1_0_19_2B8E_3F2_1_FFFF0000_0_0_0.png`.
- Ist die Datei auf der Box schon inhaltsgleich, wird nichts geschrieben (`unverändert`). Sonst wird sie atomar ersetzt (`neu` oder `aktualisiert`).

### 5. Kein Treffer

Wird ein Sender in keiner Quelle gefunden, steht er im Report als `fehlt`. `picons-update lookup "<Sender>"` zeigt dann jeden Versuch und ähnliche Dateien aus den Sets mit `key: name`. Geraten wird nie: Zugeordnet wird ausschließlich über die Stufen oben.

### `lookup: probe`

Ohne Verzeichnisliste fragt das Tool jede Datei einzeln per HTTP an. Dann gibt es nur die Stufen `exakt` und `leerzeichen` (auf der Box-Seite bereinigt). Groß-/Kleinschreibung und `kompakt` gehen nicht, weil das Tool die Dateinamen im Set nicht kennt. Ein `404` heißt „nicht da“, jeder andere Fehler wird als Fehler gezählt und nicht als „fehlt“.

### Im Report nachvollziehen

Jeder Treffer hat im Report `source`, `stage` und `remote_file`:

```sh
# alle Sender, die nicht exakt gefunden wurden
picons-update report --all -o json | jq -r '.services[] | select(.stage and .stage != "exakt") | "\(.stage)\t\(.name) → \(.remote_file)"'

# wie viele Picons kommen aus welcher Quelle?
picons-update report --all -o json | jq -r '.services[] | select(.source) | .source' | sort | uniq -c
```

## 🚦 Exit-Codes und Fehlerbehandlung

| Exit | Bedeutung | Lastrun | Pushover |
|---|---|---|---|
| **0** | alles ok. Fehlende Picons sind kein Fehler | ✅ geschrieben | ab `threshold` fehlenden |
| **1** | fatal: Config ungültig, OpenWebif nicht erreichbar oder 401, Index oder Verzeichnisliste nicht ladbar, Verzeichnisliste auch nach Backoff unplausibel, **Quelle nicht im Index**, Schreibfehler | ❌ | ✅ |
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
| `<picon_dir>/.picons-update.listings.json` | Stand und Dateizahl der letzten plausiblen Verzeichnisliste pro Quelle (für den Plausibilitätscheck) |

**Cron** (stündlich, Log nach `/tmp`):

```cron
0 * * * * /usr/local/bin/picons-update run > /tmp/picons-update.log 2>&1
```

Das Log enthält Zeitstempel im `key=value`-Format. Mit `-v` steht dort jede HTTP-Anfrage mit Status und Dauer.

## 🛠️ Entwicklung

Hinweise für KI-Agenten, die am Code arbeiten, stehen am Ende der [`AGENTS.md`](AGENTS.md#entwicklung).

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

Die End-to-End-Tests in `cmd/picons-update/e2e_test.go` simulieren OpenWebif, Picon-Server und Pushover mit `httptest`. Abgedeckt sind ein normaler Lauf, Lastrun, eine Quelle, die nicht im Index steht, die 0-Treffer-Regel, 5xx mit Retry, leere und geschrumpfte Verzeichnislisten mit Backoff, der Pushover-Schwellwert, `lookup` und ein 401 vom OpenWebif.

**Release:** Ein Tag `release/<version>` baut über GitHub Actions alle Binaries und hängt sie an das Release.

## 🙏 Danke

An die Picon-Bastler auf [vuplus-support.org](https://www.vuplus-support.org/), allen voran **NaseDC** und **LinuxLover2012**, ohne deren Sets dieses Tool nichts zu tun hätte.

## 📄 Lizenz

[GPL-3.0](LICENSE)
