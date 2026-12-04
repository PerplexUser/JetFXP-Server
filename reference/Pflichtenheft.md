# JetFXP-Server
## Pflichtenheft · Version 1.0

**Auftraggeber / Copyright:** Michael Lappenbusch · www.perplex.click  
**Stand:** 12. November 2026 · Entwurf zur Freigabe  
**Zielrelease:** 1.0.0 · Windows 11 x64 · MIT-Lizenz  
**Bezugsdokument:** 01-Anforderungsanalyse.md, Version 1.0

### 1. Verbindlicher Entwicklungsauftrag an Codex

Entwickle JetFXP-Server als eigenständige Open-Source-Windows-Anwendung. Die MUSS-Anforderungen F-01 bis F-18 und Q-01 bis Q-12 (ausgenommen als SOLL markierte IDs) sind anhand der nachfolgenden Spezifikation und Abnahmematrix umzusetzen. Keine Dummy-Implementierungen, keine vorgetäuschte Protokollunterstützung, keine stillen Sicherheitsabschwächungen. Bei Widersprüchen oder nicht realisierbaren Anforderungen dokumentiere den Konflikt und hole eine Entscheidung ein, bevor du die betroffene Funktion umdeutest. Arbeitsstände dürfen ausdrücklich als nicht releasefähig gekennzeichnet werden.

**Auslieferungsziel:** Ein separater, nicht proprietärer Server mit der Bedienlogik des klassischen Serv-U und der visuellen Identität von JetFXP 1.0.3. FTP, beide FTPS-Varianten, SFTP und aktivierbares klassisches Direct FXP gehören zu 1.0. Die Software benötigt kein Internetkonto, keine Datenbank und keine kostenpflichtigen Komponenten.

### 2. Lösungsarchitektur

Verwaltung und Übertragungsdienst werden strikt getrennt. Die GUI darf keine Transferdaten durchreichen und keine Netzwerkanfragen als Administrator bedienen. Der Hintergrundprozess ist alleinige Instanz für Konfiguration, Rechte, Sitzungen und Protokollierung.

| Komponente | Verantwortung |
|---|---|
| JetFXP-Server.exe | WinForms, .NET 10, nativer x64-Desktop, Assistenten, lokale IPC, Tray |
| JetFXP-Server.Engine.exe | Go, x64; FTP/FTPS/SFTP, Authentifizierung, Dateizugriff, Konfigurationsspeicher, Limits, Logs; SCM-Dienst oder Benutzerprozess |
| Lokale Named Pipe | Versionierte, ACL-geschützte Verwaltungs-IPC; nur lokale autorisierte Windows-SIDs |
| Data/ | Versionierte JSON-Konfiguration, Benutzerhashes, Schlüssel, Logs und Backups; NICHT im freigegebenen Dateibaum |
| Freigabeordner | Betreiberbestimmte lokale NTFS-Ordner; alle Zugriffe ausschließlich durch Engine-Policy |

Datenfluss: JetFXP-Client ↔ TCP-Listener ↔ Protokolladapter ↔ Auth/Policy ↔ isoliertes Dateisystem. Die GUI kommuniziert separat über IPC. Keine Web-API, keine GUI im Windows-Dienst. Der SCM verwaltet den installierten Dienst; die portable GUI startet/verwaltet dieselbe Engine im Benutzerkontext.

### 2.1 Repository und Schnittstellen

`src/JetFXP.Server.Desktop/`, `src/JetFXP.Server.Contracts/`, `engine/cmd/jetfxp-server/`, `engine/internal/{config,auth,policy,storage,ftp,sftp,fxp,limits,activity,ipc,service}/`, `tests/`, `installer/`, `scripts/`, `docs/`, `reference/`, `LICENSE`, `THIRD_PARTY_NOTICES.txt`, `README.md`, `SECURITY.md`, `AGENTS.md`. Gemeinsames JSON-Schema für IPC und Konfiguration mit Vertrags-/Golden-Tests; keine Quellcode-Abhängigkeit vom Client. SDK, Go-Toolchain und Paketversionen pinnen; Lockfiles/Checksums committen.

<!-- pagebreak -->
## Architekturprobe und technische Leitplanken

### 2.2 Bibliotheken und Machbarkeitsprüfung (Phase 0)

Die GUI folgt dem nachgewiesenen JetFXP-Stack. Die Engine ist eine begründete Architekturentscheidung, keine bereits verifizierte Implementierung. Empfohlene Kandidaten sind:

| Komponente | Kandidat / notwendiger Nachweis |
|---|---|
| FTP / FTPS | `github.com/fclairamb/ftpserverlib`: serverseitige API für AUTH/PROT, PASV/EPSV, PORT/EPRT, REST und FS-Adapter. Prüfe implizites TLS über TLS-Listener, TLS-Data-Channel, per-session FXP-Prüfung und Limits. |
| SSH / SFTP | `golang.org/x/crypto/ssh` (NewServerConn, ServerConfig) + `github.com/pkg/sftp` (RequestServer mit eigenen Handlers). Ausschließlich SFTP-Subsystem; keine Shell. |
| Windows | `golang.org/x/sys/windows/svc` für SCM; ACL-geschützte lokale Pipe mittels geprüfter Windows-IPC-Bibliothek oder Win32-API. Windows-Dienstkonto und DPAPI prüfen. |
| Installer | WiX Toolset oder gleichwertiger Open-Source-kompatibler Installer; MSI/Setup mit Dienstregistrierung und optionalen Firewallregeln. Version und Lizenz vor Auswahl prüfen. |
| Passwort-KDF | Argon2id aus `golang.org/x/crypto/argon2` oder PBKDF2-HMAC-SHA-256 aus geprüfter Standardbibliothek; kein eigener Kryptocode. |

Vor Umsetzung: minimales lauffähiges Spike-Projekt auf Windows x64 mit (1) FTP und beiden FTPS-Varianten einschließlich PROT P, (2) SFTP-Subsystem mit Passwort/Key, (3) IPv4/IPv6, (4) echten Direct-FXP-Transfers in beide Rollen, (5) Root-/Reparse-Isolation, (6) Dienst + Pipe mit restriktiver ACL, (7) Lizenzprüfung inklusive transitiver Abhängigkeiten. Resultate in `docs/ARCHITECTURE_DECISION.md` mit Versionen, Alternativen, Messwerten und Einschränkungen festhalten.

FTP-Library muss die Zieladresse **vor** aktiver Verbindung und die Quell-IP **vor** Annahme passiver Datenverbindungen pro Sitzung prüfen können. Globale Abschaltung von IP-Prüfungen genügt nicht. Wenn Hooks fehlen, einen kleinen nachvollziehbaren, MIT-kompatiblen Adapter/Fork mit Tests erstellen oder Kandidat wechseln; keinen ungeschützten FXP-Bypass implementieren. Gleiches gilt für Root-Isolation und Limits. Falls eine reine C#-Serverlösung alle Gates nachweislich erfüllt, darf sie erst nach dokumentierter Freigabe den vorgeschlagenen Go-Stack ersetzen.

**Wichtig:** FluentFTP und SSH.NET sind im vorhandenen JetFXP Clientadapter. Sie sind keine Ersatzimplementierung für einen FTP-/SSH-Server. Sie eignen sich als Testclients. Keine eigene SSH-, TLS- oder KDF-Implementierung. Native Windows-Tests sind verpflichtend; Linux-Crossbuild ist kein Windows-Laufzeitnachweis.

### 2.3 Engine-Zustandsautomat (F-01)

`Stopped → Starting → Running → Stopping → Stopped`; Fehlerzustand `Error` mit Listener, Bind-Adresse, Port, Fehlercode und Handlungsempfehlung. Start validiert alle benötigten Pfade, Schlüssel, Adressen und Listener vor Freigabe; schlägt einer fehl, alle neu geöffneten Listener schließen und Error melden. Stop nimmt keine neuen Sitzungen an, wartet max. 15 s auf laufende Transfers (konfigurierbar 0–60 s), bricht danach kontrolliert ab und schließt alle Sockets. Restart nutzt Stop/Start. Dienststatus (SCM) und Serverstatus separat anzeigen. Bei Konfigurationsänderungen mit Listenerneustart erst validieren und bestätigen; bei Fehler alten validen Stand wiederherstellen, sonst klar gestoppt bleiben. Nutzer-/Rechteänderungen gelten sofort für neue Sitzungen; Sperrung/Entzug beendet betroffene aktive Sitzungen.

<!-- pagebreak -->
## Netzwerk und Übertragungsprotokolle

### 3. Listener, Ports und Adressfamilien (F-02, F-03)

| Protokoll | Voreinstellung / Konfiguration |
|---|---|
| FTP / Explicit FTPS | TCP 21, gemeinsamer Listener; Modus FTP-only, FTP + AUTH TLS oder TLS required; für neue Setups TLS required, wenn FTPS gewählt. |
| Implicit FTPS | TCP 990, eigener optionaler Listener, TLS unmittelbar ab TCP-Verbindung. |
| SFTP | TCP 22, eigener SSH-Listener; kein FTP über Port 22. |
| FTP-Daten | TCP 50000–50100 inkl. (konfigurierbar), passive Listener dynamisch und begrenzt; aktiv ausgehend, Port 20 als optionale Quellportwahl, sonst ephemer. |

Alle Ports 1–65535 validieren, keine doppelten überlappenden Bindings und keine Überschneidung mit passivem Bereich. Wahl: Loopback (127.0.0.1, ::1), alle IPv4-/IPv6-Schnittstellen, oder konkrete Adressen. Für Dual Stack separate IPv4- und IPv6-only-Sockets verwenden, IPv4-mapped-Adressen für Regeln normalisieren. Link-local-IPv6 mit Scope nur bei gültigem Interface; Verfügbarkeit und Konflikte mit Windows OpenSSH/IIS und anderen Servern melden. Kein stilles Ausweichen auf andere Ports.

FTP IPv4: PASV/PORT und EPSV/EPRT. FTP IPv6: EPSV/EPRT; PASV/PORT mit unpassender Adressfamilie ablehnen. Passive Listener erst bei Anforderung, Single-use, Timeout 30 s, bei Abbruch schließen; Ports begrenzt recyceln. IPv4 PASV kann explizit konfigurierte öffentliche IPv4 melden; interne Clients nach konfigurierter LAN-Regel lokale IP erhalten. EPSV liefert nur Port. Keine externe IP-Abfrage ohne explizite Aktion. Kein UPnP/NAT-PMP. Routerhilfe: Steuerports und passive TCP-Range weiterleiten; IPv6 keine NAT-Annahme, Firewallregel nötig; CGNAT kann eingehende IPv4-Verbindungen verhindern.

### 3.1 FTP-Befehle und Interoperabilität

RFC 959 + RFC 2428, 3659, 4217, 2640; mindestens USER/PASS, QUIT, NOOP, SYST, FEAT, OPTS UTF8, PWD, CWD/CDUP, TYPE I/A, PASV/EPSV, PORT/EPRT, LIST/NLST/MLSD/MLST, SIZE, MDTM, REST (STREAM), RETR/STOR/APPE, RNFR/RNTO, DELE, MKD/RMD, ABOR, STAT; AUTH TLS/PBSZ 0/PROT P bei FTPS. TYPE A standardkonforme CRLF-Semantik oder explizit nicht unterstützt; keine stille Binärumwandlung. REST für binäre Transfers; ungültige Offsets ablehnen. FEAT bewirbt nur tatsächlich implementierte Fähigkeiten. Korrekte 1xx/2xx/4xx/5xx-Antworten; 125/150 vor Transfer, 226 erst nach erfolgreichem Abschluss. Rechtefehler 550, nicht unterstützte Befehle 502, falsche Sequenz 503, temporäre Datenfehler 425/426, Authfehler 530. Kommandozeilenlänge begrenzen (z.B. 8192 Bytes); FTP-Parser gegen CRLF-Injection und malformed Inputs testen.

### 3.2 FTPS (F-02, F-12)

TLS 1.2/1.3 erlauben, SSL und TLS <1.2 deaktivieren. Explizit AUTH TLS vor PASS erzwingen, falls TLS required; implizit sofort TLS. PBSZ 0 und PROT P verlangen; kein PROT C bei TLS-Sitzungen, kein CCC. Kontroll- und Datenkanal verschlüsseln; passiver Daten-Peer an Sitzung binden, TLS-Session-Reuse prüfen (Kompatibilitäts-/Sicherheitsentscheidung im Spike; keine ungeprüfte Absenkung). Keine unsichere automatische Fallback-Verbindung. JetFXP 1.0.3 nutzt laut SECURITY.md TLS 1.2; beide FTPS-Modi mit diesem Client und TLS 1.3 mit geeignetem Drittclient nachweisen. Zertifikatsimport PFX/PKCS#12 oder PEM, Schlüssel passend prüfen, SAN/Hostname, Ablaufdatum und SHA-256-Fingerprint anzeigen. Selbstsigniertes Zertifikat mit gewähltem Hostnamen/SAN erstellen; Nutzer muss Fingerprint unabhängig prüfen.

<!-- pagebreak -->
## SFTP und FXP

### 3.3 SFTP (F-02, F-06, F-12)

SSH-2 mit SFTP v3; Passwort- und Public-Key-Authentifizierung (OpenSSH authorized_keys-Format pro Benutzer, genau zugeordnete Fingerprints), keine anonyme Anmeldung und keine Nutzung von Windows-Konten für FTP-User. Moderne SSH-Algorithmen aus gepflegter Bibliothek; kein SSH-1, DSA, SHA-1-`ssh-rsa`-Signatur, CBC/3DES oder schwache DH-Gruppen. Ed25519-Hostkey persistent erzeugen; optional RSA ≥3072 mit RSA-SHA2 für Kompatibilität. Fingerprints SHA-256, bewusste Regeneration, Export nur öffentlicher Schlüssel ohne besondere Freigabe. Auth-Fehlversuche und Handshake-Limits vor Ressourcenallokation kontrollieren.

Nur session channel und exakt subsystem `sftp` zulassen, SSH exec/shell/PTY, SCP, Port-/Agent-/X11-Forwarding und andere Subsysteme verwerfen. SFTP-Operationen: realpath, stat/lstat, opendir/readdir, open/read/write/close, rename, remove, mkdir/rmdir, fstat, setstat/fsetstat nach Policy. Standard SFTP-Fehlercodes, z.B. permission denied, no such file, failure, operation unsupported. Große Dateien per 64-Bit-Offset, Upload-/Download-Resume. Symlink/Hardlink-Erstellung nicht unterstützen; readlink nur falls künftig sicher freigegeben, standardmäßig ablehnen. POSIX-rename-Extension nur werben, wenn atomarer Ersatz korrekt realisiert ist. Windows-ACL-Änderungen über CHMOD/SETSTAT standardmäßig nicht zulassen; Zeitstempel nur mit eigenem Recht. Keine fingierten POSIX-Rechte oder Erfolgsmeldungen.

### 3.4 Direct FXP (F-04, Q-05)

FXP ist kein separater Listener und kein eigenes Protokoll. JetFXP steuert Quelle und Ziel über zwei FTP-Sitzungen; Daten fließen direkt zwischen den Servern. Referenz: `FxpTransferService.cs` im Clientarchiv. Ziel antwortet mit PASV 227; Quelle akzeptiert PORT; STOR auf Ziel und RETR auf Quelle erhalten 125/150 und abschließend 226/250. JetFXP erwartet passive IPv4 gleich dem Ziel-Control-Peer und Port ≥1024; es unterstützt Direct FXP nur für unverschlüsseltes FTP. Server muss in beiden Rollen und mit einem zweiten Server interoperabel sein.

**Sicherheitsregeln (alle MUSS):** FXP global aus; separat je authentifiziertem Konto freigeben (Gruppenwert möglich); keine anonymous-FXP-Sitzung. Peer-Allowlist je Richtung mit konkreten IPs/CIDRs und Ziel-/Quellregeln: aktiv sind Ziel-IP und Ziel-Portbereich explizit freigegeben, ≥1024; passiv muss ankommende fremde Quell-IP freigegeben sein (Quellport kann 20 oder ephemer sein). Keine Wildcard-Allowlist, keine implizite Freigabe privater Netze; Loopback, Link-local, Multicast, Broadcast, eigene Verwaltungs-/Dienstendpunkte und sensitive Ziele verbieten, auch bei allgemeineren CIDRs. Normaler Control-Peer bleibt erlaubt nach Standard-FTP-Policy; FXP erweitert nur die ausdrücklich erlaubte Fremdadresse. Testnetz mit zwei getrennten privaten IPs statt Ausnahme für Loopback. Kein DNS-Rebinding: IP-Adressen direkt prüfen. Bei fehlender Freigabe 5xx für PORT bzw. 425/426 für Datenverbindung; niemals verbinden. Keine Firewallregel als Ersatz für die Policy. Alle Dateirechte/Quotas/Rate-Limits auch für FXP durchsetzen. FXP-Ereignisse inkl. Peer-IP/Rolle und Transferstatus protokollieren.

FTPS-FXP, SFTP-FXP und IPv6-Direct-FXP sind nicht Pflicht in 1.0. Kein TLS-Downgrade und kein serverseitiger Relay-Fallback. Die GUI zeigt verständlich: „Direct FXP (plain FTP, IPv4)“ und einen Sicherheitsdialog. JetFXP kann seinen eigenen explizit bestätigten Relay-Modus unabhängig davon verwenden. Normale verschlüsselte IPv6-Transfers bleiben Pflicht.

<!-- pagebreak -->
## Benutzer, Gruppen und Dateirechte

### 4. Authentifizierung und Rechte (F-05 bis F-08)

Betriebsmodus Private/Public/Mixed. Private: nur aktivierte lokale Benutzer; Public: nur freigegebener Guest-Account; Mixed: beide. FTP-Namen `anonymous` und `ftp` auf denselben Guest mappen (case-insensitive, beliebiges oder leeres PASS akzeptiert); keine weitere Identität. Gastkonto deaktiviert bis Wizard/Schalter; lesen/listen standardmäßig, Upload/Append explizit separat. Guest darf keine SSH-Anmeldung, kein FXP und keine Administration. Normale Benutzer: stabile UUID, eindeutiger Login (case-insensitive; reservierte Namen ablehnen), Anzeigename, Passwort-Hash, Key-Liste, aktiv/gesperrt, primäre Gruppe, Home-Root, Protokollwahl, Limits und Rechte. Eine primäre Gruppe pro Benutzer vereinfacht Vererbung; mehrere Gruppen später. Löschen mit Bestätigung entfernt Konto, nicht Nutzerdaten. Passwortänderung/Deaktivierung beendet Sitzungen.

Passwort-KDF: Argon2id, Startparameter 64 MiB, 3 Iterationen, Parallelität 1, zufälliger Salt ≥16 Byte; oder PBKDF2-SHA256 ≥600.000 Iterationen nach dokumentierter Auswahl. Parameter und Version pro Hash speichern, constant-time Vergleich, bei erfolgreichem Login ggf. rehash. Hash-Worker begrenzen (z.B. max. 2), Rate-Limit vor KDF; unbekannte Benutzer per Dummy-Hash gleichartig behandeln. Keine Klartext- oder reversiblen Benutzerpasswörter. Public-Key-Auth pro Konto; Passwort-only, key-only oder entweder, niemals implizites „keine Authentifizierung“. Mindestlänge 12 Zeichen für neue registrierte Passwörter, Unicode zulassen, max. 1024 UTF-8-Bytes; keine erzwungenen Sonderzeichenregeln. Maskierte Eingabe, Reset statt Passwortanzeige.

### 4.1 Rechte-Matrix im Serv-U-Stil

| Recht | Geltung |
|---|---|
| List / Traverse | Ordnerinhalt lesen bzw. Pfad durchlaufen; Traversal setzt Freigabewurzel voraus. |
| Read | Dateiinhalt/Hash lesen, Download. |
| Write / Overwrite / Append | Neue Datei erstellen / bestehende Datei ersetzen oder ändern / anfügen. Resume in eigene Teil-/Stagingdatei erfordert passendes Write/Overwrite. |
| Rename / Delete | Datei umbenennen/verschieben bzw. löschen; Zielpfad muss erlaubt sein, kein Überschreiben ohne Overwrite. |
| Create directory / Remove directory | Ordner anlegen bzw. leeren Ordner löschen; keine implizite rekursive Löschung. |
| Set timestamps | Datei-Zeitstempel ändern, keine NTFS-ACL-Änderung. |
| Inherit | Regel gilt auch für Nachkommen; kein Recht an sich. |

Auswertung pro Operation und Quell-/Zielpfad: Benutzerregel überschreibt Gruppenregel für das gleiche spezifische Recht; innerhalb einer Ebene gewinnt längster passender virtueller Pfad, explizites Deny bei Gleichstand; sonst nächste Ebene, dann deny. Nicht vererbte Regel gilt exakt für ihren Pfad; Verzeichnisregeln mit Vererbung gelten auch für Nachkommen. Traversal für alle Vorfahren prüfen; jede Operation erfordert alle Teilrechte (z.B. Move: Rename an Quelle und Create/Write am Ziel; bei Ersatz zusätzlich Overwrite; kein Cross-Mount-Move in 1.0). Root darf nie gelöscht/umbenannt werden. UI zeigt effektive Rechte samt Herkunft. Gruppen-/Benutzerregeln haben pro Recht Allow/Deny/Inherit; Default deny. Execute bewusst nicht vorhanden, da Home-Server keine Programme ausführen soll.

Virtuelle Pfade: `mount {virtualPath, physicalRoot}`; z.B. `/incoming` → `D:\FTP\Uploads`, `/shared` → `E:\Shared`. Mountpoints eindeutig (case-insensitive), keine überlappenden Mountpoints außer Root mit expliziten Unter-Mounts; Root-Listing synthetisch ergänzen; Mountpoint selbst nicht umbenennen/löschen. NTFS-Rechte des Prozesskontos gelten zusätzlich. Keine Laufwerksbuchstaben oder echten physischen Pfade an Clients zurückgeben.

<!-- pagebreak -->
## Dateisystem, Transfers und Schutzmaßnahmen

### 4.2 Root-Isolation (Q-05, F-07, F-08)

Gemeinsame Storage-API für FTP, SFTP, FXP und Hash/Metadaten. Virtuelle Pfade als `/`-basierte Strings; absolute virtuelle Pfade sind erlaubt, Windows-absolute Pfade, UNC/NT-Namespace, ADS (`:`), Backslash, NUL, CR/LF, reservierte DOS-Gerätenamen, trailing dots/spaces und unzulässige Windows-Namen ablehnen. `..` darf nicht über Root hinaus navigieren; Pfadsegmente prüfen, keine doppelte URL-Decodierung, case-insensitive Mount-/Alias-/Kollisionsprüfung. Keine beliebige Normalisierung in einen anderen Dateinamen. Unicode konsistent, unrepräsentierbare Namen ablehnen. Keine Freigabe von Datastore, Programmen, Logs, Schlüsselverzeichnissen oder deren Vorfahren; auch andere Mounts dürfen sie nicht erreichen.

Dateioperationen müssen Root-gebunden mit geöffneten Handles (z.B. Go os.Root, ergänzt durch geprüfte Windows-Handle-/Reparse-Policy) erfolgen. `GetFullPath` + String-Präfix allein ist unzureichend. Reparse Points/Junctions/Symlinks im Pfad oder am Ziel in 1.0 ablehnen; Root selbst prüfen; Race zwischen Prüfung und Open/Rename/Delete durch handle-relative Operationen oder gleichwertige belegte OS-Semantik verhindern. Hardlinks aus Freigaben ablehnen bzw. sichere Isolation nachweisen; standardmäßig Linkcount >1 für Dateioperationen verweigern. Upload/Listing/Hash dürfen keine Systemdateien erreichen. Reparse-Austausch und Hardlink-Angriffe auf NTFS in nativer Windows-VM testen; unbewiesene Isolation ist Releaseblocker. Lokale NTFS-Ordner in 1.0; UNC/NAS erst nach separater Identitäts- und Root-Isolationsprüfung.

### 4.3 Transfersemantik, Limits und Fehlerfälle (F-08, F-11, Q-07)

64-Bit-Größen/Offsets, bounded Streaming (z.B. 64–256 KiB Puffer je Datenstrom), kein vollständiges Laden von Dateien. Read-/Write-Timeout bei fehlendem Fortschritt 120 s, Idle 300 s, Handshake/Login 30 s, passive Datenöffnung 30 s. Max. 20 Sessions global, 5 je IP, 3 je Benutzer und 10 gleichzeitige Transfers; alles einstellbar mit sicheren Obergrenzen. SFTP-Sitzungen/Channels ebenfalls zählen. Globale sowie per-User Bandbreite in KiB/s, 0 = unlimited; Token-Bucket fair, kleinster wirksamer Grenzwert; UI Einheit anzeigen. IP-/User-Login-Schutz: 5 Fehlversuche in 60 s, 5 min Sperre (konfigurierbar); bounded state/TTL, IPv4-mapped normalisieren; Allow/Deny-CIDR, Deny gewinnt, leere Allowlist bedeutet keine zusätzliche Einschränkung. Kein IP-Limit-Ersatz für Passwortprüfung.

Quota in MiB pro Benutzer/Home-Mount (0 unlimited), tatsächliche Dateigrößen, inklusive Teilfiles. Anfangsscan, Reservierung pro Upload unter Lock und laufende Abrechnung; bei externen Änderungen Rescan, Fehlzustand verhindert neue Uploads. Überlappende Home-Verzeichnisse mit Quota in 1.0 nur bei eindeutig gemeinsamem Quota-Bucket, sonst ablehnen. Bei Platte voll/Quota: Transfer abbrechen, 452/552 bzw. SFTP failure, Reservierung freigeben; keine Erfolgsmeldung. Limits/Abbruch gelten auch für FXP. Downloads verändern Dateien nicht. Uploads in neue Pfade zunächst als normale unvollständige Datei sichtbar (dokumentiert) und bei Abbruch für Resume erhalten; optional Server-Staging später. Client-angelegte `.part`-Dateien normal erlauben, keine automatische Umbenennung oder Löschung. REST/offset nur innerhalb vorhandener Länge, keine Löcher über EOF; bei Overwrite vorher Recht und Konfliktschutz prüfen, keine parallelen Schreiber auf denselben kanonischen Dateipfad; Rename/Move und Delete während Schreiblock ablehnen. Flush/Close und finaler Protokollstatus erst nach erfolgreichem Transfer; OS-Durability nicht garantieren, wenn nicht belegt. Abbruch/Restart erzeugt keine fälschlichen Completed-Einträge. SHA-256 HASH und MFMT SOLL, nur nach Policy; Client-Staging/Commit-Verhalten nicht durch Server umdeuten.

<!-- pagebreak -->
## GUI, Bedienabläufe und visuelle Identität

### 5. Windows-Oberfläche (F-09, F-10, F-16, F-18, Q-09)

WinForms, PerMonitorV2, SystemFonts.MessageBoxFont, native Controls, min. 1024×720 logische Pixel, resizable SplitContainer, StatusStrip. UI Englisch wie JetFXP 1.0.3; Texte zentral in Ressourcen, später lokalisierbar. Keine WebView/Browserverwaltung. Menü: Server (Start, Stop, Restart, Exit), Configuration (Settings, Users, Groups, Backup/Restore), View (Dashboard, Activity, Logs), Help (Getting started, About). ToolStrip: Start/Stop/Restart, Users, Settings, Refresh mit 20-px-Petrol-Line-Icons. Statusleiste: Running/Stopped/Error, aktive Sessions, Up/Down KiB/s, Copyrightlink.

| Design-Token aus Artwork.cs | Wert |
|---|---|
| Ink / Subtle | #1F2B35 / #4D5B67 |
| Panel / Bar / Divider | #F3F6F8 / #E8EEF2 / #C2CDD5 |
| Accent / Success | #1E6570 / #1B6D3E |
| Danger / Warning | #9C261F / #7E5112 |

Referenz: `reference/JetFXP-1.0.3.png`, `src/JetFXP.Desktop/Artwork.cs`, `MainForm.cs`, `Dialogs.cs` im Clientarchiv. Eigene Server-Icon-Variante im selben Stil (Petrol-Kachel, Server-/Transfer-Symbol), nicht identisch mit Client; generierte .ico mit 16/24/32/48/256 px. Gleiche visuelle Sprache, aber kein kopierter Client-Dateimanager als Hauptansicht. Kein rein farbcodierter Status; beschriftete Icons und Tooltips, Tab-Reihenfolge und Screenreader-Namen. Test 100/125/150/200 % DPI.

### 5.1 Layout-Spezifikation

| Bereich | Inhalt / Aktionen |
|---|---|
| Links: TreeView | Server → Overview, Listeners, Users, Groups, Directory Access, Security, FXP, Limits, Startup, Activity, Logs; feste übersichtliche Struktur |
| Rechts oben: kontextabhängig | Overview: Status, Uptime, Bind-Adressen, Version, Session-/Byte-Zähler. Users/Groups: Liste + Add/Edit/Copy/Disable/Delete. Settings: Tabs und Save/Cancel. |
| Rechts/unten: Activity & Log | Live-Sessions, Transfers und Log (filterbar); Pause-Anzeige stoppt nicht den Server; Export, Disconnect, Abort Transfer mit Bestätigung. |
| Tray | Statussymbol + Open, Start, Stop, Exit; Doppelklick öffnet GUI. Dienst läuft nach GUI-Exit weiter; im Portable-Modus explizite Auswahl „Keep server running“ / „Stop server and exit“. |

User-Dialog: Account, Directory Access, Virtual Paths, Protocols & Keys, Limits, IP Access. Pfadauswahl native FolderBrowserDialog. Rights-Tabelle mit Allow/Deny/Inherit und Vorschau. FXP-Dialog mit globalem Schalter, per-User-Freigabe, Peer-CIDRs, Portbereiche und Klartextwarnung. Listeners-Dialog mit Port, Adressfamilie, Zertifikat/Hostkey, passivem Bereich und Bind-Test. Kein Editor lässt ungültige Daten unbemerkt übernehmen; Cancel verwirft Entwurf. F5 Refresh, F6 Settings, Escape Dialog abbrechen, Tastaturzugriff auf alle Aktionen.

### 5.2 Assistent und About

Erststart: (1) Private/Public/Mixed, (2) Home-Ordner und Benutzer/Passwort oder Guest, (3) Protokolle und Ports, Zertifikat/Hostkey, (4) Bindung Loopback/LAN/Custom und Firewallhinweise, (5) Zusammenfassung + explizit Start. Keine zufällige öffentliche Freigabe. About: Titel „JetFXP-Server“, „Version 1.0.0 · Windows x64“, darunter „Michael Lappenbusch“, klickbar „© by www.perplex.click“ → https://www.perplex.click, Buttons „Third-party notices“, „MIT License“, „Close“. Version aus Buildmetadaten, kein fest verdrahteter später veralteter Wert. Copyrightlink auch in Statusleiste und Paket-README.

<!-- pagebreak -->
## Hintergrundbetrieb, Installation und lokale Daten

### 6. Windows-Dienst und Portable-Modus (F-13, F-14, Q-01)

Installationsmodus: Setup nach `%ProgramFiles%\JetFXP-Server`, Daten nach `%ProgramData%\JetFXP-Server`; SCM-Dienstname `JetFXP-Server`, DisplayName `JetFXP-Server`. Niedrigprivilegierte virtuelle Dienstidentität (z.B. `NT SERVICE\JetFXP-Server`) bzw. dediziertes Konto nach Spike, niemals standardmäßig LocalSystem. ACLs für Service-SID und SYSTEM/Admin, GUI-Administratoren via lokale IPC; Freigabeordner nur mit ausdrücklich gewährten Rechten. Keine Vollzugriffs-ACL auf ganze Laufwerke. Benutzer ohne Verwaltungsberechtigung dürfen nicht über Pipe konfigurieren. Dienst installiert manuell/deaktiviert je Setup-Auswahl; Option „Start server automatically with Windows“ setzt Automatic (Delayed Start zulässig) und persistierte Listener-Konfiguration. Boot ohne Login, Stop bleibt bis manueller Start oder nächstem Boot, Einstellung aus setzt Manual und lässt laufenden Server bis Stop weiterlaufen. SCM Recovery: begrenzt, z.B. 2 Neustarts mit Wartezeit; keine Endlosschleife bei invaliden Einstellungen. GUI nicht aus Session 0 starten; optionaler separater GUI-Login-Autostart aus.

Portable: ZIP, `JetFXP-Server.portable`-Marker, beide EXEs, `Data/`, keine Dienst-/Registry-/Firewalländerung ohne Zustimmung. Standardbenutzer, Data muss beschreibbar sein, kein stiller AppData-Fallback; fehlende ACL-Fähigkeit (z.B. FAT) für private Schlüssel/Benutzerhashes: sichere Ablage anbieten oder Betrieb verweigern, nicht ungeschützt speichern. Optional „Start server on Windows sign-in“: benutzereigene Aufgabenplanung mit Logon-Trigger bzw. HKCU-Run, absoluter quotierter Pfad, `--background`; kein Autostart vor Anmeldung. Entfernen der Option löscht nur eigene Registrierung. Nach Verschieben portable Pfadreferenz neu registrieren; Hinweis bei fehlender EXE. Portabilität bedeutet kopierbare Anwendung und Konfiguration, nicht automatisch maschinenübertragbare geheime DPAPI-Daten. Export/Import mit dokumentiertem Schlüsseltransfer; keine heimliche Klartextkopie. GUI kann ohne Stop geschlossen werden, Engine endet bei Benutzerabmeldung (dokumentiert); echter Bootbetrieb nur installiert. Single-Instance-Lock pro Data-Verzeichnis und eindeutige IPC-Adresse; niemals zwei Engines mit gleichen Listenern/Daten gleichzeitig. Koexistenz Client/Server mit getrennten Datenordnern.

### 6.1 Installer, Upgrade und Deinstallation

Setup x64 mit EULA-/MIT-Anzeige, Zielpfad, optionale Dienstinstallation, Autostart und Windows-Firewallregeln (default aus). Installierte Engine/GUI self-contained, keine Internetpflicht. Firewall: nur gewählte TCP-Listener + passive Range, Profil Private standardmäßig, Public bewusst bestätigen; IPv4/IPv6, genaue Programm-/Dienstzuordnung und eigene Regel-IDs. Bei Regeländerungen alte eigene Regeln entfernen; kein globales Abschalten der Firewall. Kein automatischer Routerzugriff. Upgrade stoppt Dienst kontrolliert, sichert Konfiguration, migriert Schema, stellt Startmodus wieder her und startet nur bei zuvor laufendem/gewünschtem Betrieb; Rollback bei Fehler. Deinstallation stoppt/entfernt Dienst, Autostart und eigene Firewallregeln; behält Daten und Freigabeordner standardmäßig, optional bestätigte Löschung nur eigener Konfigurationsdaten. Client JetFXP nie verändern.

### 6.2 IPC (F-01, F-15, Q-04)

Lokale Named Pipe `JetFXP-Server.<instanceId>.v1` mit DACL für Service-SID, SYSTEM, Administratoren und explizit autorisierte lokale Betreiber-SID (portable nur aktueller Benutzer + SYSTEM/Admin). Remote-Pipe-Clients ablehnen; Identität serverseitig aus Windows-Token prüfen, keine vom Client behauptete SID akzeptieren. Pipe-Squatting verhindern (FirstPipeInstance, GUI prüft Engine-Identität/Session); keine offenen TCP-Adminports. Versionierte JSON-Nachrichten mit Längenpräfix ≤1 MiB, Request-ID, Protokollversion, Methode, Payload; strukturierte Fehler. Handshake/GetStatus, GetConfig (Secrets redacted), ValidateConfig, ApplyConfig(expectedRevision), Start/Stop/Restart, ListSessions, DisconnectSession, AbortTransfer, SubscribeEvents bzw. Poll, Backup/Restore, ResetPassword, Key/Cert-Management. Secrets nur lokal über geschützte Pipe, keine Ausgabe in Logs. Concurrency: Revisionskonflikt meldet Fehler, kein lost update. Keine unvalidierten Dateipfad-/Prozessbefehle. GUI ruft IPC asynchron auf, Timeout und Reconnect; Statusanzeige bei nicht erreichbarer Engine.

<!-- pagebreak -->
## Konfiguration, Identität, Monitoring

### 7. Datenhaltung (F-15, Q-04, Q-07, Q-10)

Engine ist einziger Writer. `settings.json` (SchemaVersion, Revision, InstanceId, Mode, Listeners, PassiveRange, Fxp, Security, Limits, Startup, Logging), `accounts.json` (Benutzer und Gruppen, Hashes, public keys, mount-/ACL-Regeln), `keys/` (SSH-Hostkeys, TLS-Private-Keys, Zertifikate), `logs/`, `backup/`, `state.lock`. Konfigurationsänderungen über gemeinsamen versionierten Snapshot/Manifest-Commit oder eine einzige atomare `config.json` für Settings+Accounts; keine inkonsistenten Mehrdatei-Updates. Empfohlen eine `config.json` plus verschlüsselte Keydateien mit ID-Referenz; alte Generation bei Schlüsselwechsel bis Commit erhalten. Schreibvorgang temp im selben Ordner, flush, atomarer Replace/Rename, vorherige gültige Generation als `.bak`, Revision erhöht. Schema validieren, unbekannte künftige Version nicht überschreiben. Bei beschädigtem Hauptstand Engine gestoppt, GUI bietet geprüfte Backup-Wiederherstellung; keine automatische Aktivierung unsicherer Defaults.

Beispielkonfiguration (illustrativ, keine fest eingebauten Kennwörter):

```json
{
  "schemaVersion": 1, "revision": 1, "mode": "Private",
  "listeners": [{"type":"Sftp","port":22,"bind":["127.0.0.1","::1"],"enabled":true}],
  "passiveRange": {"first":50000,"last":50100},
  "fxp": {"enabled":false,"peers":[]},
  "limits": {"maxSessions":20,"perIp":5,"perUser":3,"maxTransfers":10},
  "startup": {"autoStart":false}, "users": [], "groups": []
}
```

Keine Klartextpasswörter. Private TLS-/SSH-Schlüssel per Windows DPAPI (CurrentUser für portable; dienstkompatibler Scope mit ACL und validiertem Zugriff vor Login für installiert) schützen; Schlüsseldateien und Backups ACL-restriktiv. Bei Maschinen-/Kontowechsel geplanter Export/Import: private Schlüssel nur explizit in passwortverschlüsseltem Backup mit dokumentiertem Standardformat/KDF, alternativ neu erzeugen und Warnung über geänderten Fingerprint. Zertifikat/Hostkey bleiben bei normalen Neustarts identisch. Backup ohne private Schlüssel als Standard; optional Vollbackup mit verschlüsseltem Schlüsselmaterial, niemals Nutzer-Klartextpasswörter. Restore validiert Inhalt, Schema, Root-Pfade, Portkonflikte und Schlüssel; atomar und mit vorherigem Backup, nach Bestätigung und gestopptem Server. Backups nicht im freigegebenen Dateibaum. Keine externe Telemetrie, kein Update-Check ohne spätere explizite Funktion.

### 8. Activity und Logs (F-09, F-10)

Session-ID, User/Guest, IP, Protokoll, TLS-Status, Connect time, Idle, aktueller Transfer, virtuelle Pfade, Bytes, Up/Down KiB/s, Ergebnis; Transfer-ID und FXP-Rolle/Peer. Zähler pro Serverlauf (Lifetime optional). UI-Refresh 1 s oder batched Events; max. 5.000 sichtbare Logzeilen (Ringpuffer), kein UI-Thread-Blocking. Disconnect/Abort sofort serverseitig, keine Datenkanäle/Handles offen lassen. Strukturierte Logs (UTC ISO 8601, Level, EventId, SessionId, User, IP, Message), rotieren z.B. 10 MiB × 5 Dateien, konfigurierbar, Dateipfad im geschützten Data/Logs. Info: Start/Stop/Auth/Transfers; Debug nur explizit, PASS, PrivateKeys, Tokens, Credentials redigieren; Protokollpfade können privat sein, Exporthinweis. Filter nach Level, Session, User, Protokoll, Suche; Export UTF-8 Text/CSV/JSONL. Fehlender Logspeicher zeigt Warnung, Security-Log-Ausfall sichtbar; keine ungebremste Speicherwarteschlange.

<!-- pagebreak -->
## Teststrategie und verbindliche Abnahmematrix

### 9. Prüfregeln

Alle Tests mit synthetischen Zugangsdaten, temporären Freigaben und kontrollierten Hosts; niemals externe öffentliche FTP-Server ohne Berechtigung. Windows 11 x64 VM (4 vCPU, 8 GiB, SSD), Testclient JetFXP 1.0.3 und mindestens ein unabhängiger Client (FileZilla/WinSCP/OpenSSH sftp). Zwei private Test-VMs/IPs für FXP; Router/NAT mit kontrolliertem Testnetz oder dokumentierter Laborsimulation. Ein nativer Windows-Testlauf ist Gate, cross-built allein unzureichend. Automated Unit/Integration, Security-Negativtests, Windows UI/SCM/Installer, Interoperabilität, Leistung. Evidence je Test: ID, Datum, OS/Build, Commit, Versionen, Befehle, erwartetes/tatsächliches Ergebnis, Log/Hash/Screenshot (redigiert), Pass/Fail/Skipped mit Grund. MUSS = kein Skip im finalen Release.

| Test / Trace | Nachweis und erwartetes Ergebnis |
|---|---|
| T-01 F-01 | Start/Stop/Restart, ungültiger/konfliktierender Port → Error, keine halben Listener; GUI schließen, Engine läuft. |
| T-02 F-02 | FTP, explicit FTPS, implicit FTPS, SFTP einzeln und gleichzeitig; TLS 1.2 JetFXP + TLS 1.3 Drittclient; korrekte Ports, alternativ 2121/2222/9990. TLS required verweigert PASS ohne TLS, PROT C verweigert. |
| T-03 F-03 | FTP/FTPS/SFTP über 127.0.0.1, ::1 und separate LAN-Adressen; PASV/PORT, EPSV/EPRT (IPv6), NAT-PASV-Adresse, Portbereich, Timeouts und Konflikte. |
| T-04 F-04 | Zwei FTP-Server, JetFXP Direct FXP: JetFXP-Server als Quelle und Ziel, 1 GiB Datei, SHA-256 identisch, nur Steuersockets beim Client (Netzwerkcapture/Bytezähler), 226/250. Aus, nicht freigegebener User, falsche IP, niedriger Port, verbotene Ziele, passive Fremd-IP, Guest und TLS-FXP → verweigert; kein unerwarteter Datenconnect. |
| T-05 F-05/F-06 | Private/Public/Mixed, anonymous/ftp, falsches Passwort, deaktivierter Benutzer, Reset, Copy/Delete ohne Datenlöschung, Passwort-/Key-Auth, Guest-SFTP verweigert. |
| T-06 F-07/F-08 | Gruppen-/User-Override, Allow/Deny, längste Regel, Inherit, virtuelle Mounts, Root-Isolation; jede Rechteoperation positiv/negativ für FTP und SFTP. Listing, Unicode/Leerzeichen, Rename/Delete/Mkdir/Rmdir. |
| T-07 F-08/Q-07 | 5 GiB binäre Datei upload/download pro Protokoll mit SHA-256; Resume nach Abbruch, ungültiger Offset, Platte voll, doppelter Schreiber, Client-.part und Commit/Rename. Kein falsches 226/Completed. |
| T-08 F-09/F-10 | 10 Transfers sichtbar; Session trennen, Abbruch, Logs filtern/exportieren/rotieren, keine Secrets; UI bleibt responsiv. |
| T-09 F-11 | Globale/IP/User-Limits, Sperre, Timeouts, Quota und parallele Reservierung, Bandbreitenmessung über ≥30 s (±15 % bei ausreichender Last), IPv6-CIDR und FXP-Limits. |

<!-- pagebreak -->
## Abnahme – Plattform, Sicherheit und Release

| Test / Trace | Nachweis und erwartetes Ergebnis |
|---|---|
| T-10 F-12/Q-04 | Zertifikat erzeugen/importieren, abgelaufen/ungültig ablehnen, Fingerprints stabil nach Neustart; SSH-Keywechsel sichtbar, Client lehnt geänderte Identität ab; Schlüsseldatei durch unberechtigten Benutzer nicht lesbar. |
| T-11 F-13/F-14/Q-01 | Saubere Windows-VM ohne SDK/Runtime: Setup und ZIP starten; Standardbenutzer portable, Dienst bootet vor Login, Autostart aus verhindert nächsten Start; Tray/GUI-Exit/Logoff wie definiert; Upgrade und Uninstall entfernen nur eigene Einträge. |
| T-12 F-15/Q-07 | Atomare Writes/Crash während Commit, ungültiges Schema/Backup, Restore/Revision-Konflikt, unbeschreibbarer Data-Ordner, zwei Instanzen; keine Datenlöschung oder stiller Defaultstart. |
| T-13 F-16/Q-09 | Screenshotvergleich zu JetFXP, Palette, About, Autor/Link/MIT/Notices; Tastatur/Screenreader, DPI 100–200 %, 1024×720 und große Fenster. |
| T-14 F-18/Q-06 | Erststart loopback/gestoppt, kein anonymous/FXP/Firewall; Wizard-Start mit bewusstem Modus, LAN/NAT/IPv6-Hilfe und Bindfehler, Routerzugriff nie automatisch. |
| T-15 Q-05 | Traversal (../, ..\\, absolute Windows/UNC/NT-Pfade, ADS, DOS-Namen, case/Unicode, trailing dots/spaces), Symlink/Junction/Reparse/Hardlink und Austauschrennen während Read/Write/Rename/Delete/List/Hash in Windows-VM; kein Zugriff außerhalb erlaubter Roots. |
| T-16 Q-04/Q-06/Q-10 | Hash-Salts eindeutig, Login-Rate-Limit, keine Klartext-Secrets/Loglecks, SSH shell/exec/PTY/Forwarding verweigert, Pipe remote/unauthorized verweigert; keine Telemetrie/ungewollten ausgehenden Verbindungen. |
| T-17 Q-02/Q-03/Q-12 | 3 Kaltstarts ≤5 s ab Start-Kommando bis alle Listener bereit; Working Set-Summe per Prozess (Get-Process, WorkingSet64), nach 2 min Idle und unter 10 parallelen 1-GiB-Transfers, peak über 60 s messen; GUI-Interaktionslatenz p95 ≤250 ms, keine Abstürze. Paketgröße SOLL ≤100 MiB ZIP. |
| T-18 Q-08/Q-11/F-17 | Locked restore/Go verify, Release build, Tests, SHA256SUMS, SBOM und Lizenzliste, native Windows-Berichte; optionale HASH/MFMT/CHMOD-Fähigkeiten nachweisen oder als nicht unterstützt kennzeichnen. |

### 9.1 Testautomatisierung

C# xUnit für UI-ViewModels/Contracts/IPC, Go `go test ./...` und race tests auf unterstützter Plattform, Windows-Integration für Dateisystem, SCM, DPAPI und Pipe. Test-Fixtures: temporäre Root-Verzeichnisse, deterministische Dateien, Unicode-Namen, fremde Windows-SIDs, Junctions/Hardlinks, 5-GiB-Datei mit ausreichend Diskspace. Python ftplib/ssl oder FluentFTP-Testadapter, SSH.NET/OpenSSH-Testclient; JetFXP 1.0.3 GUI für tatsächliche Direct-FXP-/Dateioperationen. Script `scripts/test-windows.ps1` mit kontrolliertem Setup/Cleanup, `scripts/smoke-test.ps1` für Paketprüfung. CI Windows x64, separate Security- und VM-Abnahme. Fehlerhafte Tests nicht ausblenden; Tests mit fehlenden Voraussetzungen kennzeichnen und später nachholen. Keine releasefähige Kennzeichnung bei offenen MUSS-Tests.

### 9.2 Definition of Done

Alle MUSS-IDs implementiert, Matrix bestanden; keine offenen kritischen oder hohen Sicherheitsbefunde; keine Platzhalter. Erfolgreiche saubere Installation/portable Ausführung und Upgrade/Uninstall; README, Troubleshooting, Security-Policy, Backup/Restore, Lizenz/Notices, SBOM, Release-Testbericht, Buildskripte und Prüfsummen vorhanden. SOLL-Abweichungen transparent dokumentiert. Reproduzierbar bedeutet gepinnte Inputs und dokumentierter Build; Byte-Identität nur behaupten, wenn nachgewiesen. Keine Behauptung einer unabhängigen Sicherheitszertifizierung.

<!-- pagebreak -->
## Lieferumfang, Umsetzung und Quellen

### 10. Veröffentlichung (F-13, F-16, Q-08)

| Artefakt | Inhalt |
|---|---|
| JetFXP-Server-v1.0.0-win-x64-portable.zip | GUI + Engine self-contained, portable Marker, README, LICENSE, Notices, SHA-256-Manifest, Release-Testbericht, Website-Link |
| JetFXP-Server-v1.0.0-win-x64-setup.msi (oder Setup.exe) | Installierbarer x64-Build mit Dienstoption und sauberer Deinstallation; exakt getestetes Paket |
| JetFXP-Server-v1.0.0-source.zip | Vollständiger eigener Quellcode, Buildskripte, Lockfiles, Tests, Dokumentation, MIT, Notices; keine Secrets/Binaries aus privaten Ordnern |
| SHA256SUMS.txt / SBOM | Checksums der Releaseartefakte, SPDX oder CycloneDX, Abhängigkeiten inkl. transitiver Lizenznachweise |

Root-LICENSE: unveränderte MIT-Lizenz mit `Copyright (c) 2026 Michael Lappenbusch` für Erstveröffentlichung. Projekt-/Assembly-/Installer-Metadaten Product `JetFXP-Server`, Author `Michael Lappenbusch`, Company `www.perplex.click`, Copyright `© by www.perplex.click`; Website https://www.perplex.click. Drittcode behält eigene Copyrights/Lizenzen; MIT für eigenen Code ist keine Relizenzierung fremder Bestandteile. Keine ungeprüften GPL-/AGPL- oder proprietären Komponenten; permissive Lizenzen und Pflichten dokumentieren. Clientarchiv nur als Referenz und für lizenzkonform übernommene eigene UI-Bausteine; keine unnötige Auslieferung des gesamten Clientcodes. Unsigned Builds ausdrücklich kennzeichnen (SmartScreen-Hinweis); keine Signatur vorgeben. Versionsnummer SemVer 1.0.0, Git-Tag `v1.0.0`. `SECURITY.md` enthält Kontaktweg zur Webseite bzw. vom Rechteinhaber bestätigte Meldestelle, keine erfundene Mailadresse.

### 11. Umsetzungsreihenfolge für Codex

| Meilenstein | Abgeschlossen wenn |
|---|---|
| M0 Architektur-Spike | Serverbibliotheken, FXP/FTPS/SSH/Windows-Isolation und Dienst/IPC nachgewiesen; ADR, Lizenzprüfung; bei Blocker Entscheidung erforderlich. |
| M1 Core | Konfig, Auth, gemeinsame Policy/Storage, Limits, Sicherheits-Unit-Tests; portable Engine CLI zum Test. |
| M2 FTP/FTPS | Listener, NAT, IPv6, Rechte, Transfers, Zertifikate, Integrationstests. |
| M3 SFTP und FXP | SFTP-Subsystem, SSH-Keys, FXP beide Rollen mit strikter Policy, Interoperabilität. |
| M4 WinForms | Navigation, Wizard, Einstellungen, Activity/Logs, Tray, About; Vergleich mit Screenshot. |
| M5 Distribution | Dienst/Autostart, MSI/ZIP, ACL/Backup, Upgrade/Uninstall und Firewall. |
| M6 Härtung / 1.0 | T-01 bis T-18, Windows VM, Release-Gate, vollständige Artefakte, Prüfsummen. |

Codex arbeitet in kleinen nachvollziehbaren Commits, aktualisiert `docs/TRACEABILITY.md` nach jeder Phase, liefert ausführbare Tests und markiert offene Punkte. Kein Refactoring des vorhandenen JetFXP-Clientprojekts. Prüfe mit `dotnet restore --locked-mode`, `dotnet build -c Release --no-restore`, `dotnet test`, `go mod verify`, `go test ./...`, Windows-Paket-Smoke-Tests; Buildskript dokumentiert exakte Toolchain/Versionen.

### 12. Quellen und Referenzen

Auftraggebermaterial: JetFXP-v1.0.3-source(1).zip (insb. `docs/ARCHITECTURE.md`, `docs/SECURITY.md`, `docs/RELEASE_TEST_REPORT.txt`, `Artwork.cs`, `Dialogs.cs`, `FxpTransferService.cs`); Windows-ZIP; MIT-Lizenz; Screenshot (siehe Anforderungsanalyse). Externe technische Referenzen: https://www.rfc-editor.org/rfc/rfc959 ; https://www.rfc-editor.org/rfc/rfc2428 ; https://www.rfc-editor.org/rfc/rfc2577 ; https://www.rfc-editor.org/rfc/rfc3659 ; https://www.rfc-editor.org/rfc/rfc4217 ; https://github.com/fclairamb/ftpserverlib ; https://pkg.go.dev/golang.org/x/crypto/ssh ; https://pkg.go.dev/github.com/pkg/sftp ; https://learn.microsoft.com/en-us/windows/win32/services/interactive-services . Bibliotheksauswahl als Kandidaten, nicht als verifizierte Integration; Stand 12.11.2026.

**Freigabe:** Auftraggeber: ____________________  Datum: ____________________
