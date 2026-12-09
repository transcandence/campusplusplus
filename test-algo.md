# Tester l'algorithme de planification du ménage

Ce fichier explique comment lancer les tests de l'algorithme (`internal/scheduler`)
et comment voir un plan réel, de la manière la plus simple possible.

> **Où se placer ?** Sauf mention contraire, les commandes Go se lancent depuis
> `services/housing/api`. Depuis la racine du dépôt :
>
> ```bash
> cd services/housing/api
> ```

---

## 1. Test rapide (aucune base de données)

C'est le test à lancer en premier. Il ne touche ni PostgreSQL ni HTTP.

```bash
cd services/housing/api
go test ./internal/scheduler -count=1
```

Durée attendue : **~7 secondes**. Résultat attendu :

```text
ok  github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler  7.3s
```

Pour voir le détail des scénarios :

```bash
go test ./internal/scheduler -v -count=1
```

Ce que couvre cette suite :

| Fichier | Contenu |
|---|---|
| `scheduler_test.go` | tests ciblés : alpha, trajet, capacité, pairing, équilibrage, dimanche, over-budget |
| `comprehensive_test.go` | invariants globaux, scénarios réels, semaines aléatoires, scénario infaisable |

Les invariants vérifiés sur **chaque** plan :

- aucune zone commune perdue ;
- `fill + trajet ≤ 240` par shift ;
- une tâche placée exactement une fois ;
- `max(matin, après-midi) ≤ N` (une opératrice = au plus un shift par bloc) ;
- déterminisme (deux runs donnent le même plan) ;
- `accepted + rejected = toutes les demandes`, avec une raison de rejet valide.

---

## 2. Stress test (30 semaines aléatoires)

Le test le plus parlant pour la soutenance : 30 semaines de 6 jours sur le layout
réel du campus, avec un état « due / nettoyée » qui évolue.

```bash
cd services/housing/api
SCHEDULER_WEEK_SEEDS=30 go test ./internal/scheduler \
  -run TestComprehensiveRandomizedWeeks -v -count=1
```

Sans `SCHEDULER_WEEK_SEEDS`, le test tourne sur 10 seeds (suffisant en local).

Résultat attendu, par seed :

```text
seed=1 coverage=94.1% valid=100.0% accepted=5401/5740 shifts=1356
```

Les seuils d'échec sont `coverage >= 80 %` et `valid >= 95 %`. En pratique on
obtient **93,8–94,2 % de couverture** et **99,9–100 % de shifts valides**.

---

## 3. Détecteur de data races

```bash
cd services/housing/api
go test -race ./internal/scheduler -count=1
```

Plus lent (~40 s), mais utile avant de présenter. Le scheduler est pur, donc il
ne devrait jamais échouer ; c'est une ceinture de sécurité.

---

## 4. Tests d'intégration base de données (optionnel)

Ces tests écrivent réellement en base (`WritePlan`, scope campus, cycle de vie).
Ils sont **ignorés automatiquement** si `TEST_DATABASE_URL` n'est pas défini.

### 4.1 Démarrer PostgreSQL et appliquer les migrations

```bash
# depuis la racine
make up svc=identity
make migrate-up-housing

# ou, si la base tourne déjà, appliquer les migrations :
cd services/housing/api
set -a && . ./.env && set +a
go run ./cmd/migrate up
```

### 4.2 Lancer les tests repository

L'URL se trouve dans `services/housing/api/.env` (`DATABASE_URL`). Exemple avec
la configuration Docker par défaut :

```bash
cd services/housing/api
TEST_DATABASE_URL='postgres://campus:123456@localhost:5432/campus_housing?sslmode=disable' \
  go test ./internal/repository -count=1 -v
```

Tests utiles en particulier :

- `TestWritePlanPersistsHalfDayPlan` : plan → shifts + tâches → demande `scheduled`, idempotence ;
- `TestLoadPlanInputKeepsOtherCampusesPending` : un run sur le campus A ne rejette jamais les demandes du campus B ;
- `TestCompleteTaskClosesCleaningAndStampsUnit` : complétion → `last_cleaned_at` → règle des 7 jours.

Toute la suite du service :

```bash
TEST_DATABASE_URL='postgres://campus:123456@localhost:5432/campus_housing?sslmode=disable' \
  go test ./... -count=1
```

---

## 5. Test end-to-end HTTP + scheduler (démo)

Le scénario complet : création d'un campus isolé, inscription d'un étudiant,
demandes de ménage, exécution du **vrai** binaire scheduler, puis start/complete
de la tâche via l'API.

### Prérequis

```bash
make up svc=identity      # postgres + identity + housing
make seed-identity        # worker@campus.ma, supervisor@campus.ma
make e2e-housing          # lance tools/e2e/cleaning.sh
```

Ou directement :

```bash
bash tools/e2e/cleaning.sh
```

Le script :

- vérifie que la stack tourne ;
- crée un campus/résidence jetable (8 chambres + zones communes) ;
- teste la fenêtre de réservation (201 entre 20:00 et 23:59, sinon 422
  `outside_booking_window`, puis insère des demandes pending directement en base) ;
- lance `go run ./cmd/scheduler --write` pour ce campus ;
- vérifie que la demande passe `scheduled`, puis `completed` après start/complete ;
- nettoie ses données à la fin.

Options utiles :

```bash
E2E_KEEP=1 bash tools/e2e/cleaning.sh          # garder les données pour debug
E2E_API_URL=http://localhost:8080/api/v1 bash tools/e2e/cleaning.sh  # via le gateway
```

> Le script utilise `docker compose exec postgres psql` et `jq`. Les ports par
> défaut sont identity `4040` et housing `4041`.

---

## 6. Voir un plan sans écrire en base (dry-run)

Après `make seed-housing` et `make seed-assignments` :

```bash
# depuis la racine
make scheduler-dry-run
make scheduler-dry-run CAMPUS=rabat NMAX=113
```

Le binaire affiche : nombre de demandes, acceptées/rejetées par raison, zones
communes placées, minutes de tâches et de trajet, et le détail matin/après-midi
par résidence.

Pour écrire réellement le plan (idempotent par campus/date) :

```bash
make scheduler-write SUPERVISOR_ID=<id utilisateur superviseur>
```

Pour lancer le daemon quotidien (07:00, avec retry et catch-up 07:00–12:00) :

```bash
make scheduler-daemon SUPERVISOR_ID=<id utilisateur superviseur>
```

---

## 7. Référence Python (analyse d'écart à l'optimal)

Le prototype Python sert de référence pour la décomposition de la couverture
(structure vs trajet). Depuis la racine :

```bash
python3 tools/algo2_test.py
```

Il vérifie les mêmes invariants (common jamais rejetées, shifts ≤ 240,
déterminisme, modèle de trajet) et affiche la décomposition :

```text
algo2  92.0%  ...  trajet −5.7 pts / structure −2.3 pts
```

---

## 8. Dépannage rapide

| Problème | Solution |
|---|---|
| `TEST_DATABASE_URL is not set` | normal : les tests d'intégration sont ignorés ; exporter la variable pour les lancer |
| `connection refused` sur 5432 | `make up svc=identity` (PostgreSQL est dans la stack) |
| `relation ... does not exist` | appliquer les migrations : `make migrate-up-housing` (ou `go run ./cmd/migrate up` depuis `services/housing/api`) |
| Le scheduler dit `no housekeeper operator is assigned` | lancer `make seed-assignments` |
| Le plan est vide | vérifier que des demandes `pending` existent pour la date/campus, et que `last_cleaned_at` n'est pas < 7 jours |
| Résultat de test inattendu | relancer avec `-count=1` pour ignorer le cache Go |
| E2E : `missing seed supervisor` | `make seed-identity` |

---

## 9. Récapitulatif des commandes

```bash
# tests algo (sans DB)
cd services/housing/api
go test ./internal/scheduler -count=1
SCHEDULER_WEEK_SEEDS=30 go test ./internal/scheduler -run TestComprehensiveRandomizedWeeks -v
go test -race ./internal/scheduler

# tests avec DB
TEST_DATABASE_URL='postgres://campus:123456@localhost:5432/campus_housing?sslmode=disable' \
  go test ./... -count=1

# démo end-to-end
make e2e-housing

# voir un plan
make scheduler-dry-run

# référence Python
python3 tools/algo2_test.py
```
