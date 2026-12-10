# Needs-data settlement handoff — corner finals

Generated from the live database. 53 fixtures, 508 legs still `needs_data`.

## Task

For each fixture below, find its **final corner count** (home team corners, away team corners) from a reliable source (ScanGoal, FotMob, AiScore, SofaScore, Flashscore, ESPN, UEFA official match pages — e.g. uefa.com/uefayouthleague/match/<id>--<slug>/statistics/ for Youth League, or the league's official match page).

## Rules — read carefully

1. **Never guess.** If you cannot verify the exact final corner count from a source you actually opened, leave the row blank. Blank stays waiting — nothing gets fabricated.
2. **One row = one fixture.** Enter integers 0–100 for `home_corners` and `away_corners`. Do not change `event_id`, team names, kickoff, or competition.
3. **Record where you saw it** in `source_url` — the exact page URL you read. A row without a source URL will not be applied.
4. Only settle fixtures that are **finished** (final score known). Skip live/scheduled ones.
5. If two sources disagree, leave the row blank and note the disagreement in `note`.

## How to return it

Fill in `needs-data-fixtures.csv` (same folder) and send it back. Each filled row will be validated (fixture exists, teams/kickoff unchanged, counts in range, source present) and entered through the manual-final API, which grades all legs of that fixture at once.

## Fixtures

| event_id | home | away | kickoff | competition | legs |
|---|---|---|---|---|---|
| 19984 | Kahrbaa Alasmalia | Haras El Hodoud | 2026-12-03 13:30:00+01 | Egypt. Second Division | 1 |
| 20072 | Canon | Aigle Royal Moungo | 2026-12-03 15:30:00+01 | Cameroon. Elite One | 6 |
| 20153 | Doqara U21 | Al Baqaa U21 | 2026-12-03 18:00:00+01 | Jordan. Shield Cup U21 | 2 |
| 20180 | ACS Bacau | Voluntari | 2026-12-03 19:00:00+01 | Romanian Cup | 8 |
| 20304 | CA Independiente Avellaneda II | Boca Juniors II | 2026-12-03 22:30:00+01 | Argentina. Reserve League | 26 |
| 20652 | PIFA Sports | Mumbai Prodigies | 2026-12-04 07:30:00+01 | India. Mumbai. Premier League | 21 |
| 20782 | De La Salle Green Archers | UST Golden Booters | 2026-12-04 09:30:00+01 | Philippines. UAAP | 4 |
| 20868 | Ironi Sport Hadera | MS Dimona | 2026-12-04 11:00:00+01 | Israel. Liga Alef. South | 5 |
| 20989 | Masar | Mega Sport | 2026-12-04 13:30:00+01 | Egypt. Second Division | 1 |
| 21027 | Al-Nasr | Al Salibikhaet | 2026-12-04 15:15:00+01 | Kuwait. Premier League | 2 |
| 21121 | Liege | Lokeren Oost-Vlaanderen | 2026-12-04 20:00:00+01 | Belgium. Challenger Pro League | 18 |
| 21187 | Zaglebie Lubin | Wisla Krakow | 2026-12-04 20:30:00+01 | Poland. Ekstraklasa | 10 |
| 21230 | Royale Union Saint-Gilloise | K.V.C. Westerlo | 2026-12-04 21:00:00+01 | Belgium Cup | 5 |
| 21267 | Envigado | Corporacion Deportiva Real Cartagena | 2026-12-04 22:00:00+01 | Colombia. Categoria Primera B | 24 |
| 21285 | Argentina (Women) | Uruguay (Women) | 2026-12-04 23:00:00+01 | Friendlies. National Teams. Women | 5 |
| 21297 | Sociedade Esportiva Palmeiras U20 | Atletico Mineiro U20 | 2026-12-05 00:00:00+01 | Brazil. Copa do Brasil U20 | 17 |
| 21397 | NTUS | Hang Yuen II | 2026-12-05 07:00:00+01 | Chinese Taipei. Division 2 | 15 |
| 21548 | Club Olimpia II | Sportivo San Lorenzo II | 2026-12-05 11:30:00+01 | Paraguay. Reserve League | 7 |
| 21597 | Citta di Palermo U19 | Ascoli Calcio 1898 U19 | 2026-12-05 12:00:00+01 | Italy. Campionato Nazionale Primavera 2 | 1 |
| 21812 | Selangor | Brunei DPMM | 2026-12-05 14:00:00+01 | Malaysia. SuperLeague | 4 |
| 21808 | ES Hammam-Sousse | Etoile du Sahel | 2026-12-05 14:00:00+01 | Tunisia. Ligue 1 | 1 |
| 21884 | Catanzaro 1929 U19 | Benevento Calcio U19 | 2026-12-05 14:30:00+01 | Italy. Campionato Nazionale Primavera 2 | 1 |
| 21857 | S.S.D. Citta di Campobasso | Delfino Pescara 1936 | 2026-12-05 14:30:00+01 | Italy. Serie C. Group B | 1 |
| 22128 | Club Atletico Atenas | Colon Montevideo | 2026-12-05 20:00:00+01 | Uruguay. Segunda Division | 8 |
| 22129 | Casa de Portugal Andorra La Vella | Penya Encarnada d'Andorra | 2026-12-05 20:30:00+01 | Andorra. Primera | 22 |
| 22148 | Club Atletico Talleres Remedios de Escalada | Atletico Camioneros | 2026-12-05 21:00:00+01 | Argentina. Primera B Metropolitana | 8 |
| 22171 | Club Xelajú | Deportivo Guastatoya | 2026-12-05 22:00:00+01 | Guatemala. Liga Nacional | 10 |
| 22225 | Club Deportivo Plaza Amador | Club Deportivo Árabe Unido | 2026-12-06 00:00:00+01 | Panama. Liga Panamena de Futbol | 31 |
| 22237 | 2 de Mayo II | Club Nacional II | 2026-12-06 00:30:00+01 | Paraguay. Reserve League | 28 |
| 22250 | Mount Pleasant Academy | Portmore United | 2026-12-06 01:00:00+01 | CONCACAF Caribbean Cup | 15 |
| 22251 | Club Nacional Montevideo | Juventud de las Piedras | 2026-12-06 01:00:00+01 | Uruguay Cup | 17 |
| 22268 | Sporting+ | Rasing Club Aruba | 2026-12-06 01:30:00+01 | Aruba Championship | 6 |
| 22281 | Nueva Santa Rosa | Deportivo Mictlan | 2026-12-06 02:00:00+01 | Guatemala. Primera Division de Ascenso | 14 |
| 22484 | Hang Yuen | Taiwan Leopard Cat | 2026-12-06 08:00:00+01 | Chinese Taipei. Premier League | 3 |
| 23309 | Stride Sports | Parikrama | 2026-12-07 09:00:00+01 | India. Bangalore. Super Division | 14 |
| 23389 | SGU Saratov | SPbPU | 2026-12-07 10:30:00+01 | Russian Championship. National Student Football League | 26 |
| 23541 | Tikvesh | FK Sileks | 2026-12-07 13:00:00+01 | Republic of North Macedonia. First League | 1 |
| 23603 | CS M'saken | Megrine | 2026-12-07 14:00:00+01 | Tunisia. Ligue 2 | 2 |
| 23671 | Shabab Al Ordon Al Quadisiya U20 | Al Baqaa U20 | 2026-12-07 15:00:00+01 | Jordan. Youth League | 6 |
| 23935 | SPbGuPTD | MGU Saransk | 2026-12-08 08:00:00+01 | Russian Championship. National Student Football League | 14 |
| 24064 | SGUS Smolensk | SGU Saratov | 2026-12-08 10:30:01+01 | Russian Championship. National Student Football League | 25 |
| 24175 | Uskok | Jarun | 2026-12-08 13:00:00+01 | Croatia. 2. NL | 3 |
| 24206 | Cambuur U21 | Groningen U21 | 2026-12-08 14:00:00+01 | Netherlands Championship U21 | 8 |
| 24213 | Kalaa Kebira Sport | Avenir Sportif de Kasserine | 2026-12-08 14:00:00+01 | Tunisia. Ligue 2 | 3 |
| 24237 | 1. Köln II (Women) | Essen-Schonebeck (Women) | 2026-12-08 15:00:01+01 | Germany. 2. Bundesliga. Women | 3 |
| 24294 | Altamura | Calcio Desenzano | 2026-12-08 16:30:00+01 | Coppa Italia. Serie C | 6 |
| 24345 | Armee Patriotique Rwandaise | Etoile de L'Est | 2026-12-08 17:30:00+01 | Rwanda. National League | 5 |
| 24360 | Al-Ahli Jeddah | Shabab Al-Ahli Dubai | 2026-12-08 19:15:00+01 | AFC Champions League Elite | 28 |
| 24436 | Wigan Athletic | Doncaster Rovers | 2026-12-08 20:00:00+01 | England. Football League Trophy | 1 |
| 24428 | Accrington Stanley | Tranmere Rovers | 2026-12-08 20:00:00+01 | England. Football League Trophy | 4 |
| 24429 | Cambridge United | Exeter City | 2026-12-08 20:00:00+01 | England. Football League Trophy | 2 |
| 24430 | Chesterfield | Oldham Athletic | 2026-12-08 20:00:00+01 | England. Football League Trophy | 4 |
| 24523 | Manchester United | RasenBallsport Leipzig | 2026-12-08 21:00:00+01 | UEFA Champions League | 6 |
