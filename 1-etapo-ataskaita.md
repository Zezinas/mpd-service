# Vietinio tinklo muzikos transliavimo MPD paslauga

Kursinio darbo I dalis: projektavimo dokumentas

## 1. Problema ir idėja

**Sistema vienu sakiniu:** Vietiniame tinkle (LAN) veikianti sistema, kuri grupei suteikia vieną bendrą muzikos biblioteką ir kiekvienam klientui — privatų MPD egzempliorių (worker).

**Problema ir dabartinis procesas:** Klientų grupė, esanti tame pačiame vietiniame tinkle (pvz., šeima), muziką dažniausiai klausosi iš skirtingų savo įrenginių. Lokaliai kiekvienas įrenginys paprastai turi atskirą muzikos rinkinio kopiją, todėl failai dubliuojasi, užima vietą ir juos sunku sinchronizuoti. Bendras failų katalogas serveryje šią problemą išsprendžia tik iš dalies: atkūrimas ir eilė vis tiek valdomi kiekviename įrenginyje atskirai, be bendros sistemos. Kitas sprendimas - mokama transliavimo paslauga - kainuoja kas mėnesį visai grupei ir priklauso nuo interneto ryšio.

**Nauda:** Bendra muzikos biblioteka saugoma vieną kartą, viename serveryje, kurią skaito visi klientai. Kiekvienas klientas prisijungęs gauna savo privatų MPD egzempliorių su savais grojaraščiais ir atkūrimo eile, kurie netrukdo kitiems. Sistema veikia tik vietiniame tinkle, todėl nereikia prenumeratos ir interneto ryšio.

**Naudotojai:**
- Klientas — prisijungia prie sistemos, gauna savo MPD serverio paslaugos adresą ir juo naudojasi per MPD klientą: ieško kūrinių bendroje bibliotekoje, sudaro grojaraščius ir eiles, valdo atkūrimą.
- Administratorius — klientas, prižiūrintis serverį: tvarko bendrą muzikos biblioteką ir gali paleisti bei sustabdyti naudotojų MPD serverius.

**Prielaidos:** [Ką žinote, o ką laikote prielaida?] 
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

**Logika, kurią reikės projektuoti ir testuoti:** Sprendimai, priklausantys tik nuo serverio saugomos būsenos (klientas → worker atvaizdis): ar prisijungimo duomenys teisingi; ar klientas jau turi veikiantį worker; ar yra laisva vieta (veikiančių worker skaičius < 5); kurį laisvą TCP valdymo ir HTTP srauto prievadų rinkinį skirti; ar worker paleidimas pavyko — jei ne, rezervaciją atšaukti. Visi sprendimai deterministiniai ir tikrinami atskirai, Docker ir MPD testuose keičiant fišine (fake) runtime realizacija, kuri įrašo valdytojo priimtus sprendimus.

**Įvestis:** Prisijungimo užklausa — kliento identifikatorius ir jo prisijungimo duomenys (pvz., slaptažodis); atsijungimo užklausa — kliento identifikatorius. Pavyzdys: `POST /login {"clientId": "jonas", "password": "..."}`.

**Išvestis:** Sėkmės atveju — worker adresas: valdymo adresas `host:TCP prievadas`, HTTP srauto adresas ir būsena „veikia“. Nesėkmės atveju — konkreti klaida (neteisingi prisijungimo duomenys / nėra laisvos vietos / worker nepavyko paleisti) ir nesukurtas worker. Pavyzdys: `{"status": "running", "tcpPort": 6602, "streamUrl": "http://192.168.1.10:8002/"}`.

**Veikimo eiga:**
1. Patikrinami prisijungimo duomenys; neteisingi → klaida, worker nekuriama.
2. Jei klientas jau turi veikiantį worker → grąžinamas tas pats adresas, naujas worker nesukuriamas.
3. Jei laisvos vietos yra → rezervuojamas laisvas prievadų rinkinys ir sukuriamas konteineris su atskiru kliento būsenos katalogu ir tik skaitymui prijungtu bendros bibliotekos katalogu; laukiama, kol MPD pradeda veikti.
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

**Pasirinktas atributas:** [...]

**Kodėl svarbus šiai sistemai:** [...]

**Tikrinimo scenarijus ir sąlygos:** [Kas įvyksta, kokia duomenų apimtis, apkrova arba pakeitimas?]

**Sėkmės kriterijus:** [Kokia konkreti, patikrinama sąlyga reikš, kad tikslas pasiektas?]

**Numatytas projektavimo sprendimas:** [...]

**Kaip patikrinsiu vėlesniame etape:** [Testas, matavimas arba pakeitimo demonstracija.]

**Sprendimo kaina arba ribojimas:** [Kokių trūkumų ar papildomo darbo jis turi?]

[Jei pasirenkate antrą atributą, pakartokite šią struktūrą.]

## 5. Pradinė sistemos struktūra

### Paprasta schema

[Įterpkite schemą, rodančią pagrindines sistemos dalis ir jų ryšius: kaip naudotojas pateiks duomenis, kur veiks pagrindinė logika ir kur saugosite duomenis, jei to reikės.]

| Sistemos dalis | Atsakomybė |
|---|---|
| [...] | [...] |
| [...] | [...] |
| [...] | [...] |

**Planuojamos technologijos ir pasirinkimo priežastys:** [Programavimo kalba ir kitos svarbiausios technologijos.]

## 6. AI panaudojimas

### AI rengiant šį dokumentą

[Nurodykite, ar naudojote AI. Jei taip, užpildykite lentelę.]

| Priemonė ir užduotis | Ką panaudojau | Ką atmečiau arba perrašiau ir kodėl | Kaip patikrinau |
|---|---|---|---|
| [...] | [...] | [...] | [...] |

### Planuojamas AI naudojimas kuriant sistemą

**Kur ir kam naudosiu AI:** [...]

**Kaip tikrinsiu pasiūlymus ir sugeneruotą kodą:** [...]

**Ar AI bus sistemos funkcionalumo dalis:** [Taip / ne. Jei taip, kokia jo paskirtis?]

## 7. Tolesnių darbų planas

| Darbas | Apčiuopiamas rezultatas | Planuojama darbų seka |
|---|---|---|
| [...] | [...] | [...] |
| [...] | [...] | [...] |
| [...] | [...] | [...] |

**Būsimo prototipo veikimo scenarijus:** [Kokį pagrindinės funkcijos veiksmą norėsite parodyti? Kokius duomenis pateiksite ir kokio rezultato tikėsitės?]

| Rizika arba neaiškumas | Kaip patikrinsiu arba sumažinsiu |
|---|---|
| [...] | [...] |

## Šaltiniai, jei naudojote

[Nurodykite šaltinius, kuriais grindėte idėją ar sprendimus. Jei nenaudojote, taip ir parašykite. AI naudojimą aprašykite 6 skyriuje.]
