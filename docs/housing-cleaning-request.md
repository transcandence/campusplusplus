# Housing — Demandes de ménage (cleaning requests)

Ce document décrit le **comportement actuel** du domaine « cleaning » du
service housing : création d’une demande, fenêtre de réservation, statuts,
cutoff et rejets.

## 1. Parcours de vie d’une demande

```text
Étudiant crée une demande
        │  20:00 → 23:59 (heure locale)
        ▼
     status = pending
        │  (la demande attend le cutoff)
        ▼
Cutoff 07:00 ── le scheduler traite toutes les demandes "pending" du jour
        │
        ├── acceptée  → status = scheduled (une tâche est créée)
        └── refusée   → status = rejected + rejectionReason
```

La demande n’est **jamais acceptée au moment de la création**. Elle reste
`pending` jusqu’au cutoff. C’est le modèle « batch au cutoff » : il n’y a pas
d’acceptation en temps réel, et il n’y a pas d’annulation par l’étudiant.

## 2. Fenêtre de réservation

Une demande ne peut être créée qu’entre **20:00 et 23:59**, en heure locale du
campus (`Africa/Casablanca`). La date d’exécution est **toujours demain**.

| Heure locale | Résultat |
|---|---|
| `19:59` | ❌ `422 outside_booking_window` |
| `20:00` | ✅ demande pour demain |
| `23:59` | ✅ demande pour demain |
| `00:00` | ❌ `422 outside_booking_window` |
| `06:59` | ❌ `422 outside_booking_window` |
| `07:00` | ❌ `422 outside_booking_window` |

La fenêtre étant entièrement **avant minuit**, il n’y a pas de cas ambigu où
la cible serait « aujourd’hui ». C’est volontaire et plus simple.

## 3. Règles métier

Au moment de créer une demande, le service vérifie :

1. **Stay actif** : l’étudiant a un `stay` de statut `active`.
2. **Fenêtre** : l’heure locale est entre 20:00 et 23:59.
3. **Date** : `scheduledDate` est strictement demain (ou omis → demain).
4. **Dimanche** : la cible n’est pas un dimanche (dimanche = common-only).
5. **7 jours** : l’unité n’a pas été nettoyée depuis moins de 7 jours
   (`dorm_units.last_cleaned_at`).
6. **Une seule requête live** : l’unité n’a pas déjà une requête `pending` ou
   `scheduled`.

## 4. Statuts

| Statut | Signification |
|---|---|
| `pending` | Créée, en attente du cutoff. |
| `scheduled` | Acceptée au cutoff ; une tâche a été planifiée. |
| `completed` | La tâche a été terminée par l’opérateur. |
| `rejected` | Refusée au cutoff ; voir `rejectionReason`. |
| `cancelled` | Réservé (ex. skip de tâche). L’étudiant ne peut pas annuler. |

## 5. Motifs de rejet

Le scheduler écrit `rejection_reason` sur les demandes refusées au cutoff :

- `no_capacity` : plus de capacité d’opérateurs pour la résidence ;
- `no_shift` : la demande ne rentre dans aucun shift valide ;
- `stay_ended` : le stay n’est plus actif à la date planifiée ;
- `expired` : la demande est restée `pending` au-delà de sa date.

Ces raisons sont exposées dans `CleaningRequest.rejectionReason`.

## 6. Endpoints

| Méthode | Route | Rôle | Description |
|---|---|---|---|
| `POST` | `/housing/cleaning-requests` | student | Créer une demande (demain). |
| `GET` | `/housing/me/cleaning-requests` | student | Mes demandes. |
| `GET` | `/housing/cleaning-requests` | supervisor / manager | Toutes les demandes du campus (filtres `date`, `status`, `residenceId`). |
| `GET` | `/housing/me/shifts` | operator | Mes shifts du jour. |
| `GET` | `/housing/shifts` | supervisor / manager | Shifts du campus (filtres `date`, `residenceId`). |
| `GET` | `/housing/cleaning-tasks` | operator / supervisor / manager | Tâches (filtres `shiftId`, `status`, `dormUnitId`). |
| `POST` | `/housing/cleaning-tasks/{taskId}/start` | operator | `pending → in_progress`. |
| `POST` | `/housing/cleaning-tasks/{taskId}/complete` | operator | `in_progress → done`. |
| `POST` | `/housing/cleaning-tasks/{taskId}/skip` | operator | Tâche `skipped` ; la requête liée devient `cancelled`. |
| `GET` | `/housing/housekeeper-assignments` | supervisor / manager | Affectations du campus. |
| `POST` | `/housing/housekeeper-assignments` | manager | Assigner un opérateur. |
| `DELETE` | `/housing/housekeeper-assignments/{id}` | manager | Supprimer une affectation. |

## 7. Erreurs de création d’une demande

| Cas | HTTP | Code |
|---|---|---|
| Succès | `201` | `CleaningRequest` |
| Pas de token | `401` | `unauthorized` |
| Rôle non student | `403` | `forbidden` |
| Body invalide | `400` | `invalid_body` |
| Slot invalide | `422` | `invalid_slot` |
| Hors fenêtre | `422` | `outside_booking_window` |
| Date ≠ demain | `422` | `not_tomorrow` |
| Dimanche | `422` | `sunday_no_living` |
| Pas de stay actif | `422` | `no_active_stay` |
| Nettoyée < 7 jours | `409` | `cleaning_too_soon` |
| Déjà une requête live | `409` | `cleaning_already_requested` |

## 8. Scheduler

- Le scheduler est un binaire batch : `services/housing/api/cmd/scheduler`.
- Le **daemon** (`--daemon`) tourne chaque jour à 07:00 et écrit le plan.
- Si le run échoue (base indisponible, verrou…), le daemon réessaie **5 fois**
  avec un backoff exponentiel (5 s → 1 min) avant de logguer l’échec.
- Au démarrage entre **07:00 et 12:00**, un **catch-up** planifie le jour
  courant s’il n’a pas déjà été traité ; plus tard, la journée est considérée
  comme perdue et aucun plan rétroactif n’est écrit.
- `WritePlan` est **idempotent** par campus et date ; un second run est refusé.
- Le nombre d’opérateurs (`N`) est calculé depuis les affectations
  (`housekeeper_assignments`), sauf override `--nmax`.

Commandes utiles :

```bash
make scheduler-dry-run
make scheduler-write SUPERVISOR_ID=<id>
make scheduler-daemon SUPERVISOR_ID=<id>
make seed-assignments
```

## 9. Fichiers principaux

- Contrat : `services/housing/contracts/openapi.yaml`
- Modèle : `services/housing/api/internal/model/cleaning.go`
- Service : `services/housing/api/internal/service/cleaning.go`
- Repository : `services/housing/api/internal/repository/cleaning.go`
- Scheduler : `services/housing/api/internal/scheduler/*`
- CLI : `services/housing/api/cmd/scheduler/main.go`
- Migrations : `services/housing/api/migrations/0010_cleaning_scheduler`,
  `0011_split_shifts_by_block`

## 10. Tests

```bash
cd services/housing/api
go test ./...
```

Couvre notamment :

- fenêtre 20:00–23:59 (service, horloge injectée) ;
- refus hors fenêtre, dimanche, 7 jours ;
- catch-up du daemon (`nextCutoff`, `catchUpCutoff`) ;
- mapper d’erreurs du handler ;
- intégration DB (`TEST_DATABASE_URL`) : complétion, skip, vues campus,
  écriture du plan.
