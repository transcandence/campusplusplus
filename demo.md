# Démo Campus++ — procédure complète

Ce document décrit la procédure à suivre pour tester **tout le flux cleaning**
en moins d'une heure : demandes étudiantes, planification par l'algorithme,
assignation des shifts, tâches de l'opérateur et règle des 7 jours.

> Le mode démo ne modifie **pas l'algorithme**. Il compresse uniquement le
> calendrier (réservation pour aujourd'hui, fenêtre horaire ignorée, dimanche
> autorisé). La capacité, le travel, le bin packing et la fairness restent
> identiques.

---

## 0. Résumé express (5 minutes)

```bash
make demo-up            # housing en règles démo
N=20 make demo          # seed 20 demandes + plan + assignation
```

Puis :

1. ouvrir `https://localhost` (accepter le certificat auto-signé) ;
2. se connecter avec `worker@campus.ma` / `Worker@123456` ;
3. aller sur `/housekeeper`.

Tu dois voir deux onglets : **Morning** et **Afternoon**, avec le nombre de
tâches restantes, puis la carte de la tâche courante.

---

## 1. Pré-requis

### Stack

```bash
make up
make ps
```

Services attendus : `postgres`, `identity`, `housing`, `api-gateway`, `nginx`,
`frontend`.

Si l'image housing a été modifiée :

```bash
docker compose -f infra/compose/docker-compose.yml --profile all build housing
```

### Seeds

```bash
make seed service=identity
make seed service=housing
make seed service=assignments
```

`service=assignments` est important : il remplit `housekeeper_assignments`, la
table qui indique au scheduler quels opérateurs sont disponibles par résidence.

### Outils

- `curl`
- `jq`
- Go (le scheduler est lancé avec `go run`)
- Docker Compose

### Frontend / API

- Frontend : `https://localhost` (ou `http://localhost:3000`)
- API : `https://localhost/api/v1`
- Accepter le certificat auto-signé en ouvrant `https://localhost` une fois.

---

## 2. Comptes de démonstration

| Rôle | Email | Mot de passe | Page |
|---|---|---|---|
| Étudiant | `student1@campus.ma` | `Student@123456` | `/cleaning/request` |
| Étudiante | `sara.benali@campus.ma` | `Sara@benali1234` | `/cleaning/requests` |
| Opérateur | `worker@campus.ma` | `Worker@123456` | `/housekeeper` |
| Opérateur bulk | `operator1@campus.ma` … `operator113@campus.ma` | `Operator@123456` | `/housekeeper` |
| Superviseur | `supervisor@campus.ma` | `Supervisor@123456` | `/housekeepersupervisor` |
| Manager | `manager@campus.ma` | `Manager@123456` | `/housingmanager` |
| Housing operator | `housing@campus.ma` | `housing@123456` | `/housingoperator` |

---

## 3. Mode démo backend

```bash
make demo-up
```

Recrée le service `housing` avec :

```text
ENV=demo
DEMO_MODE=true
DEMO_BOOK_FOR_TODAY=true
DEMO_ALLOW_SUNDAY=true
```

Effets :

- la demande cible **aujourd'hui** au lieu de demain ;
- la fenêtre **20:00–23:59** est ignorée ;
- le dimanche n'est plus common-only.

Garde-fou : si `ENV=prod`, le service refuse de démarrer avec ces flags.

Pour revenir au comportement production :

```bash
make up
```

> `make demo-up` n'est **pas** nécessaire pour le demo bulk (le script insère
> les demandes en base). Il est nécessaire pour le parcours étudiant cliquable.

---

## 4. Scénario A — Bulk opérateur (algorithme + UI)

### 4.1 Seeder et planifier

```bash
N=20 make demo
```

`N` contrôle le nombre de demandes :

```bash
make demo N=1000     # 1000 demandes, réparties (spread)
make demo N=250      # volume plus léger
make demo N=0        # toutes les unités éligibles (peut être long)

# Mode concentré : toutes les demandes dans les premières résidences (R1–R4).
# Utile pour démontrer no_capacity et la réallocation du surplus.
make demo N=500 DISTRIBUTION=concentrated

# Ratio matin/après-midi de la demande (défaut 50/50).
make demo N=500 DISTRIBUTION=concentrated SLOT_RATIO=50/50
make demo N=500 DISTRIBUTION=concentrated SLOT_RATIO=70/30
make demo N=500 DISTRIBUTION=concentrated SLOT_RATIO=30/70
```

`SLOT_RATIO` contrôle le ratio **demandé** matin/après-midi. Le script affiche
le ratio accepté correspondant, et `plan.txt` ajoute une ligne `slot demand`.

`DISTRIBUTION` vaut `spread` par défaut. En mode `spread`, les unités sont
prises en round-robin par résidence ; en mode `concentrated`, le script garde
l'ancien `ORDER BY du.id LIMIT N`, qui concentre les demandes dans R1–R4.

Résultats mesurés avec `N=500 DISTRIBUTION=concentrated` :

| `SLOT_RATIO` | Accepté matin | Accepté après-midi | Total |
|---|---:|---:|---:|
| `50/50` | 226 / 250 (90,4 %) | 230 / 250 (92,0 %) | 456 |
| `70/30` | 329 / 350 (94,0 %) | 135 / 150 (90,0 %) | 464 |
| `30/70` | 131 / 150 (87,3 %) | 317 / 350 (90,6 %) | 448 |

Le ratio accepté suit bien le ratio demandé.

Le script :

1. supprime le plan du jour et les anciennes données de démo ;
2. crée `N` stays actifs + demandes `pending` pour aujourd'hui ;
3. lance le **vrai scheduler** :
   - acceptation/rejet immédiats ;
   - assignation automatique des shifts aux opérateurs ;
4. assigne **un shift du matin et un shift de l'après-midi** à
   `worker@campus.ma` ;
5. affiche le résumé et les comptes.

Exemple de sortie avec `N=20` :

```text
Plan written for 2026-12-12: 105 half-day shifts, 838 tasks, 18 scheduled, 2 rejected

worker@campus.ma       23 tasks
operator13@campus.ma   20 tasks
...
```

Les rejets (`no_capacity`, `no_shift`) sont normaux : c'est la capacité réelle
de l'algorithme.

### 4.2 Le fichier `plan.txt`

Chaque `make demo` et chaque `make demo-schedule` écrit :

```text
plan.txt
```

à la racine du repo. Il contient **le plan verbose exact qui vient d'être écrit
en base** (pas un second calcul) :

```bash
head -40 plan.txt
```

On y trouve :

- l'en-tête : date, campus, résidences, demandes, operator-days ;
- shifts, accepted/rejected et raisons ;
- common areas placées, minutes de tâches et de trajet ;
- `slot demand` : répartition des demandes matin / après-midi ;
- `common by block` : répartition des communes matin / après-midi ;
- `rejected by slot` : part des rejets dans chaque bloc ;
- `reject rate` : rejetés / demandes du slot ;
- `shifts by block` : total des shifts matin / après-midi ;
- `pairs` : nombre d'opérateurs full-day (matin + après-midi) ;
- `singles` : demi-journées non appairées, avec leur bloc ;
- `operators` : total opérateurs = full-day + half-day ;
- **tous les shifts** triés par résidence / bloc / slot ;
- pour chaque shift, **toutes les tâches dans l'ordre** : code d'unité, type,
  durée, common ou `living req=...`.

Exemple :

```text
  detailed shifts (task order within each half-day):
    residence 1 morning   slot 1  | fill 225/240, travel 7 | 9 task(s)
      1. 1A0-CORR   corridor 15 min  (common)
      2. 1A0-2      room     30 min  (living req=671)
      ...
```

Le fichier est ignoré par git (`.gitignore`).

### 4.2.1 Réallocation du surplus (phase 2)

Quand le plan initial laisse des `no_capacity`, le scheduler lance une phase
ciblée : il déplace des demi-journées **inutilisées** d'une résidence sans
rejet vers une résidence qui a encore des rejets.

`plan.txt` affiche le résultat :

```text
  rejected        : 150
    no_capacity   : 145
  phase2 moves    : 36
  no_capacity     : 280 -> 145
```

- `phase2 moves` = nombre de demi-journées déplacées ;
- `no_capacity : 280 -> 145` = avant / après la phase 2 ;
- `(cap reached)` apparaît si la borne de sécurité a été atteinte.

`plan.txt` donne aussi la répartition par bloc :

```text
  slot demand     : morning 250/500 (50.0%) | afternoon 250/500 (50.0%)
  common by block : morning 398/820 (48.5%) | afternoon 422/820 (51.5%)
  rejected by slot: morning 24/44 (54.5%) | afternoon 20/44 (45.5%)
  reject rate     : morning 24/250 (9.6%) | afternoon 20/250 (8.0%)
  shifts by block : morning 109/217 (50.2%) | afternoon 108/217 (49.8%)
  pairs           : 108
  singles         : 1 (morning 1 / afternoon 0)
  operators       : 109 (108 full-day + 1 half-day)
```

- `common by block` : part des zones communes nettoyées le matin / l'après-midi ;
- `rejected by slot` : part des rejets qui concernent le matin / l'après-midi ;
- `reject rate` : taux de rejet par slot (rejetés / demandes du slot).

Exemple mesuré avec `N=500 DISTRIBUTION=concentrated` :

| Métrique | Valeur |
|---|---:|
| Demandes | 500 |
| `no_capacity` avant C | 280 |
| `phase2 moves` | 36 |
| `no_capacity` après C | 145 |
| accepted après C | 350 |

En mode `spread`, il n'y a pratiquement plus de `no_capacity`, donc la phase 2
ne s'exécute pas (aucune ligne `phase2` dans `plan.txt`).

### 4.3 Vérifier en base

```bash
docker compose -f infra/compose/docker-compose.yml exec -T postgres \
  psql -U campus -d campus_housing -c "
  select status, count(*)
  from cleaning_requests
  where scheduled_date = current_date
  group by 1;"
```

### 4.4 Voir les deux files dans l'UI

1. `https://localhost`
2. Login `worker@campus.ma` / `Worker@123456`
3. `/housekeeper`

Tu dois voir :

- **Morning** avec le nombre de tâches restantes ;
- **Afternoon** avec le nombre de tâches restantes ;
- la carte : code d'unité, résidence, bâtiment, étage, type ;
- l'heure planifiée (`Planned 08:00 – 08:15`) ;
- `Task X of Y` **par bloc** ;
- les boutons **Skip** et **Complete task**.

Le compteur `X of Y` tient compte des tâches déjà `done`/`skipped` du shift :
il reste cohérent après un rechargement de la page.

### 4.5 Assignation superviseur (optionnel)

1. Login `supervisor@campus.ma` / `Supervisor@123456`
2. `/housekeepersupervisor`
3. Chercher `worker@campus.ma`
4. Choisir la résidence `R1` et la date du jour
5. Dans **Assigned shifts**, cliquer **Unassign**
6. Le shift apparaît dans **No operator assigned** avec **Assign housekeeper**
7. Cliquer **Assign housekeeper**

> Après un `scheduler --write`, tous les shifts sont déjà assignés. Le bouton
> « Assign » n'apparaît donc qu'après un **Unassign** (ou pour un shift créé
> sans opérateur).

### 4.6 Reset

```bash
make demo-reset
```

Supprime le plan du jour et les données de démo synthétiques.

---

## 5. Scénario B — Parcours étudiant cliquable + règle des 7 jours

### 5.1 Préparer l'étudiant

```bash
make demo-up
make demo-student
```

Le script :

- supprime le plan du jour et les anciennes données de démo ;
- annule les demandes live de `student1` ;
- utilise son stay actif (ou en crée un) ;
- rend l'unité éligible (annule les demandes de la semaine, remet
  `last_cleaned_at` à `NULL`).

Il affiche l'unité utilisée, par exemple `student unit=2 is eligible`.

### 5.2 Soumettre la demande

1. Login `student1@campus.ma` / `Student@123456`
2. `/cleaning/request`
3. Choisir Morning ou Afternoon
4. **Submit Request**

La demande est `pending` (pas encore acceptée : c'est le cutoff qui décide).

### 5.3 Écrire le plan

```bash
make demo-schedule
```

Le script :

1. supprime le plan du jour s'il existe ;
2. lance le scheduler sur les demandes `pending` ;
3. assigne le shift contenant la tâche de l'étudiant à `worker@campus.ma` ;
4. assigne aussi le shift le plus chargé de l'autre bloc à `worker@campus.ma`.

La demande passe `scheduled`.

> `make demo-schedule` refuse de réécrire le plan s'il existe déjà des demandes
> `scheduled` pour la journée. Dans ce cas, faire `make demo-reset` avant.

### 5.4 Compléter la tâche

1. Login `worker@campus.ma` / `Worker@123456`
2. `/housekeeper`
3. Aller dans le bloc contenant l'unité de l'étudiant
4. **Complete task**

La tâche passe `done`, la demande passe `completed`, et
`dorm_units.last_cleaned_at` est estampillé.

### 5.5 Montrer la règle des 7 jours

1. Se reconnecter comme `student1@campus.ma`
2. Retourner sur `/cleaning/request`
3. Soumettre à nouveau

Résultat attendu :

```text
HTTP 409
code: cleaning_too_soon
detail: This unit was cleaned less than 7 days ago
```

L'UI affiche :

> This unit was cleaned less than 7 days ago. It becomes bookable again 7 days
> after its last cleaning.

### 5.6 Preuve automatisée

```bash
make test-7day
```

```text
=== RUN   TestCompleteTaskClosesCleaningAndStampsUnit
--- PASS: TestCompleteTaskClosesCleaningAndStampsUnit
```

Ce test vérifie `last_cleaned_at`, le statut `completed` et le refus
`ErrUnitCleanedRecently`.

---

## 6. Scénario C — Prouver que l'algorithme tourne

### Dry-run

```bash
make scheduler mode=dry
```

Par défaut, le dry-run planifie **demain**. Pour aujourd'hui :

```bash
cd services/housing/api
set -a; . ./.env; set +a
go run ./cmd/scheduler \
  --campus rabat \
  --date "$(TZ=Africa/Casablanca date +%F)" \
  --verbose
```

La sortie montre :

- résidences et demandes ;
- operator-days ;
- nombre de shifts ;
- acceptés/rejetés avec raisons ;
- common areas placées ;
- minutes de tâches et de trajet ;
- pairing global.

### Write

```bash
make scheduler mode=write SUPERVISOR_ID=5
```

Écrit le plan pour **demain**. Le plan du jour est écrit par `make demo` ou
`make demo-schedule`.

> `WritePlan` refuse d'écrire si un plan existe déjà pour la date/campus. En
> démo, `make demo` et `make demo-schedule` suppriment d'abord le plan du jour.

---

## 7. Tests et vérifications

### Tests Go

```bash
cd services/housing/api
go test ./...
go vet ./...
```

### Tests d'intégration repository

```bash
make test-7day
```

### E2E HTTP complet

```bash
make up          # revenir au calendrier production
make e2e-housing
```

L'e2e crée un campus isolé, seed des demandes, lance le scheduler, complète une
tâche et vérifie `last_cleaned_at`. Il vérifie aussi que la tâche contient
`dormUnitCode`, `residenceName` et `buildingCode`.

> L'e2e attend le calendrier production : ne pas le lancer après
> `make demo-up`, sinon la réservation hors fenêtre réussit au lieu de renvoyer
> `422 outside_booking_window`.

### Frontend

```bash
docker exec campus-frontend sh -lc \
  'cd /workspace/frontend && ./node_modules/.bin/tsc --noEmit -p tsconfig.json'

docker exec campus-frontend sh -lc \
  'cd /workspace/frontend && ./node_modules/.bin/eslint "src/app/(profiles)/housekeeper/page.tsx" "src/app/(main)/cleaning/request/page.tsx"'
```

### Vérifications SQL utiles

```bash
q(){ docker compose -f infra/compose/docker-compose.yml exec -T postgres \
  psql -U campus -d campus_housing -c "$1"; }

# demandes du jour
q "select status, count(*) from cleaning_requests
   where scheduled_date = current_date group by 1 order by 1;"

# shifts et tâches du jour
q "select s.id, s.operator_id, s.block, count(t.id) as tasks
   from cleaning_shifts s left join cleaning_tasks t on t.shift_id = s.id
   where s.shift_date = current_date
   group by 1,2,3 order by tasks desc limit 10;"

# unités nettoyées récemment
q "select id, code, last_cleaned_at from dorm_units
   where last_cleaned_at is not null order by last_cleaned_at desc limit 10;"
```

---

## 8. Dépannage

### « All tasks completed! » alors que je viens de me connecter

L'opérateur n'a aucun shift aujourd'hui. Causes possibles :

- le compte n'est pas dans `housekeeper_assignments` et le scheduler ne l'a pas
  assigné ;
- le plan du jour n'a pas été écrit.

Solution :

```bash
N=20 make demo
```

Le script assigne un shift matin et un shift après-midi à
`worker@campus.ma`. Sinon, utiliser `operator1@campus.ma`.

### Les onglets Morning/Afternoon n'apparaissent pas

Le frontend n'a pas recompilé ou tu regardes une ancienne version. Vérifier :

```bash
docker logs --tail 20 campus-frontend
```

Puis recharger avec `Ctrl+Shift+R`.

### « Unable to load your tasks »

C'était l'ancien bug du `403 /housing/dorm-units`. La page ne l'appelle plus.
Si le message persiste :

- vérifier que l'image housing est à jour :
  ```bash
  docker compose -f infra/compose/docker-compose.yml --profile all build housing
  make up
  ```
- recharger le frontend.

### `make demo` échoue avec « a plan already exists »

Le script supprime le plan du jour, mais si un plan existe pour une autre date
ou si la suppression a échoué :

```bash
make demo-reset
N=20 make demo
```

### `make demo-schedule` refuse

Il existe déjà des demandes `scheduled` pour la journée. Réinitialiser :

```bash
make demo-reset
```

Puis refaire le parcours étudiant.

### `409 operator_already_assigned`

L'opérateur a déjà un shift sur `(date, block)`. Choisir un autre opérateur ou
un autre bloc. Le script évite ce conflit pour `worker@campus.ma`.

### Dimanche

- En production : common-only, les demandes living sont refusées.
- En démo : `DEMO_ALLOW_SUNDAY=true` et le script passe
  `DEMO_ALLOW_SUNDAY=true` au scheduler.
- Si `make e2e-housing` est lancé un samedi, il décale automatiquement au lundi
  (sauf `E2E_PLAN_DATE` explicite).

### `make e2e-housing` échoue avec `422` au lieu de `201`

Le housing tourne en mode démo. Revenir au calendrier production :

```bash
make up
make e2e-housing
```

### Le mode démo n'est pas actif

```bash
docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' compose-housing-1 | grep DEMO
```

Attendu :

```text
DEMO_BOOK_FOR_TODAY=true
DEMO_ALLOW_SUNDAY=true
DEMO_MODE=true
ENV=demo
```

Sinon :

```bash
make demo-up
```

### N=0 est trop long

`N=0` signifie « toutes les unités éligibles » (plus de 5000). Pour une démo
courte, utiliser `N=1000` ou `N=250`.

---

## 9. Checklist jour de soutenance

- [ ] `make ps` : stack healthy
- [ ] `make demo-up` : mode démo actif
- [ ] `N=1000 make demo` : plan + assignations
- [ ] Login `worker@campus.ma` : deux onglets Morning/Afternoon
- [ ] Compléter une tâche
- [ ] `supervisor@campus.ma` : Unassign puis Assign (optionnel)
- [ ] `make demo-student` + soumission étudiante (optionnel)
- [ ] `make demo-schedule` : passage `pending → scheduled`
- [ ] `make test-7day` : règle des 7 jours
- [ ] `make demo-reset` : repartir propre

---

## 10. Fichiers utiles

| Fichier | Rôle |
|---|---|
| `tools/demo/demo.sh` | script seed/reset/student/schedule |
| `docs/demo-mode.md` | détails du mode démo |
| `infra/compose/docker-compose.demo.yml` | override `housing` en mode démo |
| `tools/e2e/cleaning.sh` | e2e HTTP complet |
| `services/housing/api/internal/scheduler` | algorithme et tests |
| `frontend/src/app/(profiles)/housekeeper/page.tsx` | UI deux files |
| `frontend/src/app/(main)/cleaning/request/page.tsx` | parcours étudiant |
