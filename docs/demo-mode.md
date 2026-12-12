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
make demo N=1000       # 1000 demandes
make demo N=250        # volume plus léger
make demo N=0          # toutes les unités éligibles (peut être long)
```

Le script :

1. supprime le plan du jour et les anciennes données de démo ;
2. sélectionne `N` unités living distinctes, sans stay actif ni demande live ;
3. crée un stay actif + une demande `pending` par unité (matin/après-midi
   alternés) ;
4. lance le vrai scheduler pour aujourd'hui : acceptation/rejet et assignation
   automatique sont synchrones ;
5. assigne un shift à `worker@campus.ma` pour que le compte de démo ait des
   tâches.

Résultat attendu : des demandes `scheduled` et `rejected`, des shifts et des
tâches réels. Les rejets (`no_capacity`, `no_shift`) font partie de la démo.

Le plan verbose complet (tous les shifts et toutes les tâches dans l'ordre) est
écrit dans `plan.txt` à la racine du repo. Le fichier est généré à partir du
plan réellement persisté.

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
