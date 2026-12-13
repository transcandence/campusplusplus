# Demo mode — défense en moins d'une heure

Le mode démo **ne change pas l'algorithme**. Il ne touche qu'aux règles de
calendrier pour éviter d'attendre 20:00 ou le lendemain pendant une soutenance.
La capacité, le travel, le bin packing, la fairness alpha et la règle des
7 jours restent identiques.

## 1. Activer les règles de démo

```bash
make demo-up
```

Cette commande recrée le service `housing` avec :

```text
ENV=demo
DEMO_MODE=true
DEMO_BOOK_FOR_TODAY=true
DEMO_ALLOW_SUNDAY=true
```

Effets :

- une demande cible **aujourd'hui** au lieu de demain ;
- la fenêtre **20:00–23:59** est ignorée ;
- le dimanche n'est plus common-only pour les demandes living.

Garde-fou : `config.Load` refuse ces flags si `ENV=prod`.

Pour revenir au comportement normal :

```bash
make up
```

## 2. Demo bulk : N demandes pour aujourd'hui

```bash
make demo N=1000       # 1000 demandes, réparties (spread)
make demo N=250        # volume plus léger
make demo N=0          # toutes les unités éligibles (peut être long)
make demo N=500 DISTRIBUTION=concentrated  # R1–R4, pour montrer no_capacity
make demo N=500 DISTRIBUTION=concentrated SLOT_RATIO=70/30
```

`DISTRIBUTION=spread` (défaut) sélectionne les unités en round-robin par
résidence. `DISTRIBUTION=concentrated` conserve l'ancien `ORDER BY du.id`, qui
concentre les demandes dans les premières résidences.

`SLOT_RATIO` (défaut `50/50`) contrôle le ratio demandé matin/après-midi. Le
script affiche le ratio accepté, et `plan.txt` ajoute une ligne `slot demand`.

Mesures avec `N=500 DISTRIBUTION=concentrated` : `50/50` → 226/230 acceptés,
`70/30` → 329/135, `30/70` → 131/317. Le ratio accepté suit le ratio demandé.

Le script :

1. supprime le plan du jour et les anciennes données de démo ;
2. sélectionne `N` unités living distinctes, sans stay actif ni demande live ;
3. crée un stay actif + une demande `pending` par unité (slot réparti selon
   `SLOT_RATIO`, `50/50` par défaut) ;
4. lance le vrai scheduler pour aujourd'hui : acceptation/rejet et assignation
   automatique sont synchrones ;
5. assigne un shift à `worker@campus.ma` pour que le compte de démo ait des
   tâches.

Résultat attendu : des demandes `scheduled` et `rejected`, des shifts et des
tâches réels. Les rejets (`no_capacity`, `no_shift`) font partie de la démo.

Le plan verbose complet (tous les shifts et toutes les tâches dans l'ordre) est
écrit dans `plan.txt` à la racine du repo. Le fichier est généré à partir du
plan réellement persisté.

Si le plan initial laisse des `no_capacity`, une phase 2 ciblée déplace des
demi-journées inutilisées d'une résidence sans rejet vers une résidence qui a
encore des rejets. `plan.txt` affiche :

```text
  phase2 moves    : 36
  no_capacity     : 280 -> 145
```

La phase 2 ne s'exécute pas si le plan initial n'a aucun `no_capacity`.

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

- `slot demand` : répartition des demandes matin / après-midi ;
- `common by block` : part des zones communes nettoyées le matin / l'après-midi ;
- `rejected by slot` : part des rejets qui concernent le matin / l'après-midi ;
- `reject rate` : taux de rejet par slot (rejetés / demandes du slot) ;
- `shifts by block` : total des shifts matin / après-midi ;
- `pairs` : opérateurs full-day (matin + après-midi) ;
- `singles` : demi-journées non appairées et leur bloc ;
- `operators` : total opérateurs = full-day + half-day.

Reset :

```bash
make demo-reset
```

## 3. Parcours étudiant cliquable

```bash
make demo-student
```

Le script prépare `student1@campus.ma` avec un stay actif sur une unité
éligible, annule les demandes de la semaine sur cette unité et remet
`last_cleaned_at` à `NULL`.

Ensuite :

1. se connecter comme `student1@campus.ma` / `Student@123456` ;
2. ouvrir `/cleaning/request` et soumettre ;
3. écrire le plan :

```bash
make demo-schedule
```

4. se connecter comme `worker@campus.ma` / `Worker@123456` et compléter la tâche
   dans `/housekeeper` ;
5. retenter la demande étudiante : l'API renvoie `409 cleaning_too_soon` et
   l'UI affiche « This unit was cleaned less than 7 days ago… ».

`make demo-schedule` refuse de réécrire le plan s'il existe déjà des demandes
`scheduled` pour la journée, pour ne pas orpheliner leurs tâches.

## 4. UI opérateur : deux files matin / après-midi

La page `/housekeeper` affiche désormais deux onglets :

- **Morning** avec le nombre de tâches restantes ;
- **Afternoon** avec le nombre de tâches restantes.

Chaque file garde l'ordre `task_order` du scheduler. Le compteur
`Task X of Y` est calculé par bloc à partir de toutes les tâches du shift
(y compris `done` / `skipped`), ce qui reste cohérent après un rechargement.

## 5. Prouver la règle des 7 jours

Test d'intégration dédié :

```bash
make test-7day
```

Il exécute `TestCompleteTaskClosesCleaningAndStampsUnit`, qui vérifie :

- la tâche passe `done` ;
- la demande passe `completed` ;
- `dorm_units.last_cleaned_at` est estampillé ;
- une nouvelle demande pour la même unité est refusée avec
  `ErrUnitCleanedRecently`.

La démo live (section 3) montre la même règle via l'UI avec le message
`cleaning_too_soon`.

## 6. Variables utiles

| Variable | Défaut | Rôle |
|---|---|---|
| `N` | `0` | nombre de demandes ; `0` = toutes les unités éligibles |
| `DISTRIBUTION` | `spread` | `spread` (round-robin par résidence) ou `concentrated` (R1–R4) |
| `SLOT_RATIO` | `50/50` | ratio demandé matin/après-midi |
| `CAMPUS` | `rabat` | campus ciblé |
| `DEMO_DATE` | aujourd'hui (Casablanca) | date du plan |
| `DEMO_STUDENT_EMAIL` | `student1@campus.ma` | étudiant du parcours cliquable |
| `DEMO_API_URL` | `http://localhost:4041` | housing en direct |
| `DEMO_IDENTITY_URL` | `http://localhost:4040` | identity en direct |

## 7. Ordre conseillé pour la soutenance

1. `make demo-up`
2. `make demo-student` → montrer la soumission étudiante
3. `make demo-schedule` → montrer le passage `pending → scheduled`
4. `/housekeeper` → montrer Morning/Afternoon, compléter une tâche
5. retenter la demande → `409 cleaning_too_soon`
6. `N=1000 make demo` → montrer la charge, les acceptations/rejets et les
   assignations automatiques
7. `make demo-reset` pour repartir propre

> Le mode démo est un outil de démonstration. Le code de production reste le
> comportement par défaut, et `ENV=prod` interdit les flags `DEMO_*`.
>
> `make e2e-housing` attend le calendrier de production. Revenez au mode normal
> avec `make up` avant de le lancer : en mode démo, la réservation hors fenêtre
> réussit au lieu de renvoyer `422 outside_booking_window`.
