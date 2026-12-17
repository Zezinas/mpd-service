# LAN multi-client MPD Player

Kursinio darbo I dalis: projektavimo dokumentas

## 1. Problema ir idėja

**Sistema vienu sakiniu:** Vietiniame tinkle (LAN) veikianti sistema, kuri grupei suteikia vieną bendrą muzikos biblioteką ir kiekvienam klientui — privatų MPD egzempliorių (worker).

**Problema ir dabartinis procesas:** Klientų grupė, esanti tame pačiame vietiniame tinkle (pvz., šeima), muziką dažniausiai klausosi iš skirtingų savo įrenginių. Lokaliai kiekvienas įrenginys paprastai turi atskirą muzikos rinkinio kopiją, todėl failai dubliuojasi, užima vietą ir juos sunku sinchronizuoti. Bendras failų katalogas serveryje šią problemą išsprendžia tik iš dalies: atkūrimas ir eilė vis tiek valdomi kiekviename įrenginyje atskirai, be bendros sistemos. Kitas sprendimas - mokama transliavimo paslauga - kainuoja kas mėnesį visai grupei ir priklauso nuo interneto ryšio.

**Nauda:** Bendra muzikos biblioteka saugoma vieną kartą, viename serveryje, kurią skaito visi klientai. Kiekvienas klientas prisijungęs gauna savo privatų MPD egzempliorių su savais grojaraščiais ir atkūrimo eile, kurie netrukdo kitiems. Sistema veikia tik vietiniame tinkle, todėl nereikia prenumeratos ir interneto ryšio.

**Naudotojai:**
- Klientas — prisijungia prie sistemos, gauna savo MPD serverio paslaugos adresą ir juo naudojasi per MPD klientą: ieško kūrinių bendroje bibliotekoje, sudaro grojaraščius ir eiles, valdo atkūrimą.
- Administratorius — klientas, prižiūrintis serverį: tvarko bendrą muzikos biblioteką ir gali paleisti bei sustabdyti naudotojų MPD serverius.

**Prielaidos:** 
- Klientai yra tame pačiame vietiniame tinkle; serveris — vienas visada įjungtas grupės įrenginys (pvz., NAS ar kompiuteris). Sistema iš interneto nepasiekiama.
- Muzikos biblioteka yra vienas bendras katalogas serveryje, visiems grupės nariams pasiekiamas tik skaitymui — jo turinys nėra atskiro kliento duomenys.
- Sistemos požiūriu klientas yra atskiras/izoliuotas: jo MPD serverio paslauga, grojaraščiai ir būsena izoliuojami nuo kitų klientų.
- Vienu metu veikia ne daugiau kaip 5 MPD egzemplioriai (pradinė numatyta riba, pagal poreikį koreguojama).
- Klientų įrenginiuose įdiegta MPD kliento programa; atkūrimą klientas valdo per TCP (MPD protokolas), o garsas į įrenginį perduodamas HTTP srautu.

## 2. Apimtis

| Funkcija | Ką klientas galės atlikti | Pagrindinis modulis ar pagalbinė funkcija |
|---|---|---|
| Prisijungimas ir asmeninio MPD egzemplioriaus (worker) gavimas | Klientas prisijungia ir gauna savo worker adresą: jei worker jau veikia — gauna tą patį adresą, jei ne — sistema jį sukuria, jei yra laisva vieta (maks. 5 vienu metu) | Pagrindinis modulis |
| Atsijungimas ir worker atlaisvinimas | Klientas atsijungia — jo worker sustabdomas, o vieta ir prievadas atlaisvinami kitam klientui | Pagrindinis modulis |
| Muzikos klausymasis per MPD klientą | Klientas bet kokia esama MPD kliento programa jungiasi prie savo worker, bendroje bibliotekoje ieško kūrinių, sudaro grojaraščius ir eiles, valdo atkūrimą (realizuoja pats MPD) | Pagalbinė funkcija |
| Klientų paskyrų ir bibliotekos administravimas | Administratorius paruošia klientų paskyras bei roles ir serveryje prideda/šalina failus bendrajame bibliotekos kataloge, kurį worker skaito tik skaitymui | Pagalbinė funkcija |

**Į kursinio darbo apimtį neįeina:** naujo MPD kliento (grotuvo) kūrimas — naudojamos esamos programos; prieiga iš interneto už LAN ribų; muzikos failų perkodavimas (transcoding) ir bibliotekos redagavimas iš worker — biblioteka tik skaitoma; savarankiška klientų registracija — prototipe klientai paruošti iš anksto; sinchronizuotas atkūrimas keliuose worker vienu metu; AI rekomendacijos.

## 3. Pagrindinis modulis

**Pavadinimas ir atsakomybė:** MPD egzempliorių (worker) valdytojas. Modulis autentifikuoja prisijungusį klientą ir orkestruoja jo asmeninio MPD worker gyvavimo ciklą: pagal poreikį sukuria ir paleidžia worker, pakartotinai prisijungusiam klientui išduoda tą patį jau veikiantį worker, o klientui atsijungus worker sustabdo ir atlaisvina jo vietą. Worker viduje atkūrimą, grojaraščius ir bibliotekos naršymą realizuoja pats MPD; valdytojo atsakomybė — kad kiekvienas klientas turėtų vieną veikiantį, nuo kitų izoliuotą worker su bendra tik skaitymui skirta biblioteka ir kad vienu metu veiktų ne daugiau kaip 5 worker.

**Logika, kurią reikės projektuoti ir testuoti:** Sprendimai, priklausantys tik nuo serverio saugomos būsenos (klientas → worker atvaizdis): ar prisijungimo duomenys teisingi; ar klientas jau turi veikiantį worker; ar yra laisva vieta (veikiančių worker skaičius < 5); kurį laisvą TCP valdymo ir HTTP srauto prievadų rinkinį skirti; ar worker paleidimas pavyko — jei ne, rezervaciją atšaukti. Visi sprendimai deterministiniai ir tikrinami atskirai, Docker ir MPD testuose keičiant FakeRuntime realizacija, kuri įrašo valdytojo priimtus sprendimus.

**Įvestis:** Prisijungimo užklausa — kliento id ir slaptažodis; atsijungimo užklausa — kliento id. Pavyzdys: `POST /login {"clientId": "jonas", "password": "..."}`.

**Išvestis:** Sėkmės atveju — worker adresas: valdymo adresas `host:TCP prievadas`, HTTP srauto adresas ir būsena „veikia“. Nesėkmės atveju — konkreti klaida (neteisingi prisijungimo duomenys / nėra laisvos vietos / worker nepavyko paleisti) ir nesukurtas worker. Pavyzdys: `{"status": "running", "tcpPort": 6602, "streamUrl": "http://192.168.1.10:8002/"}`.

**Veikimo eiga:**
1. Patikrinami prisijungimo duomenys; neteisingi → klaida, worker nekuriama.
2. Jei klientas jau turi veikiantį worker → grąžinamas tas pats adresas, naujas worker nesukuriamas.
3. Jei laisvos vietos yra → rezervuojamas laisvas prievadų rinkinys ir sukuriamas konteineris su atskiru kliento būsenos (data) katalogu ir tik skaitymui prijungtu bendros bibliotekos katalogu; laukiama, kol MPD pradeda veikti.
4. Jei paleidimas nepavyksta → rezervacija atšaukiama (šalinamas konteineris, atlaisvinami prievadai ir vieta) ir grąžinama klaida.
5. Jei veikia 5 worker → grąžinamas konflikto atsakymas, naujas konteineris nesukuriamas.
6. Klientui atsijungus → worker sustabdomas, vieta ir prievadai atlaisvinami.

### Taisyklės arba sprendimo žingsniai

1. **Vienas klientas — vienas worker:** klientas vienu metu turi ne daugiau kaip vieną veikiantį worker; pakartotinis prisijungimas grąžina tą patį adresą.
2. **Maks. 5 vienu metu:** šeštam skirtingam klientui, kai veikia 5 worker, atsisakoma — naujas worker nesukuriamas, esami nepaveikti.
3. **Savininko izoliacija:** worker adresas išduodamas tik pagal serverio atvaizdį klientui, kuris pateikė teisingus savo prisijungimo duomenis; kito kliento worker adresas neišduodamas, net jei jo identifikatorius žinomas.
4. **Unikalūs prievadai:** kiekvienam veikiančiam worker skiriami skirtingi valdymo TCP ir HTTP srauto prievadai (pvz., 6601–6605 ir 8001–8005); prievadas vėl naudojamas tik po worker sustabdymo.
5. **Nepavykusio paleidimo atšaukimas:** jei konteineris nesukurtas arba MPD nepasiekiamas per nustatytą laiką, rezervacija atšaukiama — vieta laisva, klaida grąžinama klientui.
6. **Biblioteka tik skaitymui:** worker sukuriamas su bendros bibliotekos katalogu, prijungtu tik skaitymui; worker negali bibliotekos keisti.

### Scenarijai būsimiems testams

| Scenarijus | Pradinės sąlygos ir konkreti įvestis | Veiksmas | Tikslus laukiamas rezultatas |
|---|---|---|---|
| Įprastas atvejis | Veikia 0 worker; įvestis: prisijungimas `{"clientId": "jonas", "password": teisingas}` | `POST /login` | Sukurtas 1 worker su tik skaitymui prijungta biblioteka ir unikaliu prievadų rinkiniu; grąžintas adresas; pakartotinis to paties kliento prisijungimas grąžina tą patį adresą, naujas worker nesukuriamas |
| Ribinis atvejis arba konfliktas | Veikia 5 skirtingų klientų worker; įvestis: šešto kliento teisingas prisijungimas | `POST /login` | Atsisakyta (konfliktas „nėra laisvos vietos“); naujas worker nesukurtas, esančių 5 būsena nepakitusi |
| Klaida arba neįmanomas rezultatas | Įvestis: prisijungimas su neteisingu slaptažodžiu | `POST /login` | Klaida „neteisingi prisijungimo duomenys“; worker nesukurtas, veikiančių worker skaičius nepakito |
| Klaida: paleidimas nepavyko | Veikia 4 worker; įvestis: teisingas prisijungimas, runtime grąžina paleidimo klaidą | `POST /login` | Klaida „nepavyko paleisti worker“; rezervacija atšaukta — veikia tie patys 4 worker, vieta ir prievadas laisvi kitam bandymui |

**Jei modulis naudoja AI:** Netaikoma. Modulis AI nenaudoja — visi sprendimai deterministiniai pagal aukščiau išvardytas taisykles.

## 4. Kokybės atributas

**Pasirinktas atributas:** Klientų duomenų izoliacija ir saugumas (confidentiality/isolation).

**Kodėl svarbus šiai sistemai:** Biblioteka yra bendra, tačiau kiekvieno kliento worker, eilė, grojaraščiai ir būsena yra privatūs. Jei klientas galėtų pasiekti kito kliento worker tik žinodamas jo identifikatorių ar prievadą, izoliacija būtų tik iliuzija — bendrame LAN tinkle tapatybės spėjimas yra realistiškas.

**Tikrinimo scenarijus ir sąlygos:** Veikia bent du klientai su atskirais worker. Klientas A bando: (1) prisijungti su neteisingu slaptažodžiu; (2) atsijungti / peržiūrėti kito kliento B worker pakeitęs kliento identifikatorių užklausoje; (3) tiesiogiai jungtis prie B worker valdymo prievado be B slaptažodžio. Bendra biblioteka šiuo atveju nėra kliento duomenys — tikrinama B worker eilė, būsena ir darbo sutrikdymas.

**Sėkmės kriterijus:** 100 % neteisėtų bandymų atmetama (klaida/403/teisių atsisakymas MPD protokole), B worker ir eilė lieka nepakitę, teisėti savininko veiksmai ir toliau veikia.

**Numatytas projektavimo sprendimas:** Tapatybė nustatoma serveryje: prisijungus išduodamas sesijos tokenas, o vėlesnėse užklausose serveris pagal tokeną nustato klientą ir jo rolę — kliento užklausoje pateiktas identifikatorius vienas pats teisės nesuteikia. Kiekvienas klientas turi atskirą konteinerį, būsenos katalogą ir unikalius prievadus; biblioteka prijungiama tik skaitymui. Worker valdymo protokolu papildomai reikalaujama MPD slaptažodžio autorizacijos (`default_permissions ""`).

**Kaip patikrinsiu vėlesniame etape:** Automatiniais testais (izoliacijos testas: A atsijungimas neturi įtakos B worker; API testai: be token — 401, svetimas identifikatorius — 403) ir rankiniu demonstravimu prototipe (mpc be slaptažodžio gauna teisių atsisakymą, su slaptažodžiu — veikia).

**Sprendimo kaina arba ribojimas:** Bendri grojaraščiai neįmanomi be atskiros dalijimosi teisių sistemos; sesijos laikomos manager atmintyje (perkrovus — prisijungti iš naujo); HTTP garso srautas MPD technologiškai neturi slaptažodžio mechanizmo, todėl lieka prieinamas žinantiems adresą — tai priimama kaip LAN ribojimas ir dokumentuosis kaip žinoma riba.

## 5. Pradinė sistemos struktūra

### Paprasta schema

```text
curl ──POST /login, /logout──► api.go ──► manager.go (MAIN MODULE) ──► WorkerRuntime interface
  ▲                                 │                              │
  │                                 ├─ clients.json → in-memory map ├─ FakeRuntime NOW (records Started/Stopped, FailNext error)
  │                                 ├─ active: client → Endpoint    └─ DockerRuntime NEXT (planned, same interface)
  │                                 └─ quota 5, ports 6601+/8001+            │
  └─ JSON: endpoint / 400 / 401 / 409 / 500 (from api.go)                    │
                                                                             ▼
MPD client app ──TCP 6601+ / HTTP 8001+ (using returned endpoint)──────► MPD worker container (planned): library RO + private state

```

| Sistemos dalis | Atsakomybė |
|---|---|
| HTTP API | JSON užklausų parsavimas, atsakymų ir klaidų kodų (400/401/409/500) formavimas; jokios verslo logikos |
| Worker valdytojas (pagrindinis modulis) | Autentifikacija, 1 worker klientui, maks. 5 vienu metu, prievadų skyrimas, paleidimo atšaukimas, aktyvių worker atvaizdis (apsaugotas mutex) |
| Klientų saugykla | `clients.json` prototipe įkeliama į atminties žemėlapį; pakanka iš anksto paruoštų klientų |
| `WorkerRuntime` sąsaja | `Start(WorkerSpec) → Endpoint`, `Stop(id)` kontraktas tarp valdytojo ir vykdymo aplinkos |
| `FakeRuntime` | Testų realizacija: įrašo priimtus sprendimus, gali imituoti paleidimo klaidą — Docker testuose nereikia |
| Planuojamas Docker runtime | Sukurs MPD konteinerį su tik skaitymui prijungta biblioteka ir privačiu kliento būsenos katalogu; tas pats sąsajos kontraktas |
| MPD worker / kliento programa | Atkūrimą, eiles ir grojaraščius realizuoja pats MPD; klientas jungiasi esama MPD kliento programa |

**Planuojamos technologijos ir pasirinkimo priežastys:** Go programavimo kalbai — vienas vykdomasis failas, standartinės bibliotekos HTTP serveris (prototipui pakanka be išorinių priklausomybių) ir paprastas tekstinis MPD TCP protokolas vėlesnei integracijai. Testavimui numatytas fake runtime — pagrindinio modulio taisyklės tikrinamos automatiškai be Docker ir garso įrenginių. Realiai Docker konteineriai pasirinkti dėl izoliacijos tarp klientų ir galimybės biblioteką montuoti tik skaitymui; pats grotuvas nekuriamas — naudojamas esamas MPD ir jo klientų programos.

## 6. AI panaudojimas

### AI rengiant šį dokumentą

Naudojau AI asistentą rengiant šį dokumentą:

| Priemonė ir užduotis | Ką panaudojau | Ką atmečiau arba perrašiau ir kodėl | Kaip patikrinau |
|---|---|---|---|
| AI asistentas (OpenCode): dokumento struktūra ir skyrių eiliškumas | Pagalba sudarant skyrių struktūrą pagal šabloną ir tvarkant juodraščius | Galutinę struktūrą ir formuluotes pritaikiau pagal užduoties šabloną | Palyginau su užduoties šablonu ir reikalavimais |
| AI asistentas (OpenCode): turinio formuluotės (problema, apimtis, taisyklės, scenarijai) | Pagalbą susisteminant problemą, apimtį, modulio taisykles ir scenarijus | Per siaurą „šeimos“ rėmą pakeičiau į bendresnę LAN grupę; pasiūlymą pačiam kurti grotuvo/eilės logiką atmečiau — paliekamas MPD, o sistema projektuojama kaip worker orkestravimas | Patikrinau skyrių tarpusavio nuoseklumą |
| AI asistentas (OpenCode): vertimas ir kalbos tikrinimas | Idėjų, kurias formuluoju angliškai, vertimą į lietuvių kalbą; rašybos ir sakinių sklandumo tikrinimą | Pažodinį vertimą perrašiau, kad lietuviškai skambėtų natūraliai ir tiksliai atspindėtų mintį | Palyginau vertimą su pradine anglų kalbos formuluote; patikrinau terminus ir rašybą |

### Planuojamas AI naudojimas kuriant sistemą

**Kur ir kam naudosiu AI:** Kuriant sistemą AI naudosiu kaip pagalbą kodui, testams ir dokumentacijai — ne sprendimams priimti už mane. Su technologijomis, su kuriomis pats dar nesu dirbęs (pvz., Docker, Go), AI padės suprasti, kas jomis įmanoma ir realu, kokios yra tipinės praktikos ir apribojimai, ir kaip naujas sąvokas susieti su jau turimomis žiniomis iš kitų sričių (pvz., procesų, tinklų, duomenų bazių pagrindų). Tai leis sąmoningai rinktis sprendimus ir suprasti jų pasekmes.

**Kaip tikrinsiu pasiūlymus ir sugeneruotą kodą:** Peržiūrėsiu kodą, paleisiu testus, o Docker/MPD elgseną tikrinsiu realiais bandymais (paleidimas, logai, `mpc` ir iOS klientai). Be to, prašysiu AI siūlomus sprendimus paaiškinti schemomis, argumentais ir alternatyvomis bei „spitballinti“ idėjas, kad galėčiau įvertinti, ar mano sumanytas požiūris įmanomas ir pagrįstas, prieš jį įgyvendindamas.

**Ar AI bus sistemos funkcionalumo dalis:** Ne.

## 7. Tolesnių darbų planas

| Darbas | Apčiuopiamas rezultatas | Planuojama darbų seka |
|---|---|---|
| MPD docker worker image (`worker/Dockerfile`, `mpd.conf`) ir `DockerRuntime`: realus konteineris kiekvienam prisijungusiam klientui, pašalinimas atsijungus | Veikiantis Alpine+MPD konteineris su bendru bibliotekos katalogu (tik skaitymui) ir privačiu data katalogu; login sukuria izoliuotą worker su unikaliais portais | 1 |
| Izoliacijos testas, bibliotekos atnaujinimas paleidimo metu (`update` kuriant worker) ir gyvavimo ciklas (tvarkingas sustabdymas signalu, našlaičių valymas paleidžiant) | Vieno kliento atsijungimas neturi įtakos kitam; nauji bibliotekos failai matomi naujam worker; sustabdžius manager nepaliekama veikiančių konteinerių | 2 |
| SQLite duombazė su bcrypt hash ir rolėmis | Klientai ir jų slaptažodžių hash laikomi duomenų bazėje, kuriami seed duomenys paleidžiant su tuščia DB; `clients.json` nebereikalingas | 3 |
| Saugumo sluoksnis: per-kliento MPD TCP slaptažodžio fragmentas ir Bearer tokenai su rolės tikrinimu | MPD valdymas be slaptažodžio blokuojamas; svetimo identifikatoriaus užklausa atmetama (403), be token — 401; member mato tik savo worker, admin — visus | 4 |
| Diegimas ir dokumentacija: manager konteineris su compose, README | Švarus klonavimas, `.env` su host keliais, `docker compose up -d --build`; demonstravimas pagal README | 5 |

**Būsimo prototipo veikimo scenarijus:** Šviežiai klonuotame repozitorijuje pagal README paleisiu sistemą compose režimu, prisijungsiu kaip jonas ir ona — kiekvienas gaus atskirą realų MPD konteinerį ir prievadų rinkinį. Per `mpc`/iOS klientą su slaptažodžiu paleisiu skirtingus FLAC kūrinius iš bendros bibliotekos, parodysiu atsisakymą be slaptažodžio, neteisingą slaptažodį (401), kvotos konfliktą šeštam klientui (409) ir bandymą atsijungti kito kliento vardu (403). Atsijungus ir vėl prisijungus eilė turi atsistatyti iš `state` failo; sustabdžius sistemą (`compose down`) konteineriai turi būti pašalinti.

| Rizika arba neaiškumas | Kaip patikrinsiu arba sumažinsiu |
|---|---|
| Konteinerio sustabdymo būdas: priverstinis pašalinimas (SIGKILL) neleidžia MPD įrašyti eilės/būsenos | Naudosiu `docker stop` (SIGTERM, su termino riba) ir tik tada pašalinsiu konteinerį; po sustabdymo tikrinsiu, ar `state` failas atsinaujino ir eilė atsistato |

## Šaltiniai, jei naudojote

- Music Player Daemon dokumentacija: https://mpd.readthedocs.io/en/latest/user.html
