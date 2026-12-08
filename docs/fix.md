# Récapitulatif des corrections

Ce document liste les grandes lignes des changements effectués sur **Identity** et **Housing**, ainsi que la spécification cible du scheduler.
Il ne remplace pas les ADR, les contrats OpenAPI ou les migrations : c'est une vue d'ensemble.

> **Mise à jour 2026-12-08.** Les sections cleaning/scheduler ci-dessous décrivent
> l’état intermédiaire (quota hebdomadaire, scheduler à écrire). Le comportement
> actuel est documenté dans `docs/housing-cleaning-request.md` :
> fenêtre 20:00–23:59, cutoff 07:00, règle glissante de 7 jours, rejets
> `no_capacity`/`no_shift`/`stay_ended`/`expired`, vues superviseur/manager et
> skip de tâche.

---

## 1. Identity

### D2 — Timing login

- Quand l'email est inconnu, le service exécute désormais un **bcrypt factice** avant de renvoyer `401 invalid_credentials`.
- Objectif : éviter de révéler l'existence d'un email par le temps de réponse.
- Aucun changement d'API, de statut HTTP ou de base de données.
- Fichier : `services/identity/api/internal/service/auth.go`.

---

## 2. Housing — Stays

### P0.1 / B1 — Assignation housekeeper

- `POST /housing/housekeeper-assignments` valide maintenant la cible via Identity :
  - utilisateur existant ;
  - `role = worker` ;
  - `worker_role = housekeeper_operator` ;
  - statut `active` ;
  - même campus que la résidence.
- Le manager ne peut assigner que dans son propre campus.
- Codes : `422 unknown_user`, `422 invalid_operator`, `422 inactive_user`, `422 campus_mismatch`, `403 forbidden`, `503 identity_unavailable`.
- Fichiers : `internal/client/identity.go`, `internal/service/cleaning.go`, `internal/handler/handler_cleaning.go`, `internal/repository/cleaning.go`.

### P0.2 — Validation étudiant

- La création d'un stay et le check-in valident l'étudiant via Identity :
  - `role = student` ;
  - statut `active` ;
  - même campus que l'unité ;
  - genre compatible avec la politique de la résidence.
- La validation est refaite au check-in (`planned → active`).
- Fail-closed si Identity est indisponible.
- Codes : `422 unknown_student`, `422 invalid_student_role`, `422 inactive_student`, `422 student_campus_mismatch`, `422 student_gender_missing`, `422 gender_policy_mismatch`, `503 identity_unavailable`.
- Fichiers : `internal/service/stay.go`, `internal/service/directory.go`.

### P0.3 / B3 — Campus scope

- `campus_id <= 0` n'est plus interprété comme « tous les campus ».
- Les rôles scopés (manager, superviseur) reçoivent `403` si leur token n'a pas de campus.
- Le campus du token est forcé sur :
  - `GET /housing/stays`
  - `GET /housing/stays/{id}`
  - `GET /housing/residences`
  - `GET /housing/dorm-units`
  - `GET /housing/cleaning-tasks` (superviseur)
- Un manager valide qui lit un stay d'un autre campus reçoit `404`.
- Fichiers : `internal/model/account.go`, `internal/service/stay.go`, `internal/service/inventory.go`, `internal/service/cleaning.go`.

### B2 — Chevauchement de stays

- Un étudiant ne peut plus avoir deux stays `planned`/`active` dont les plages `[start_date, end_date)` se chevauchent.
- Un transfert same-day reste autorisé (`end_date == next start_date`).
- Migration `0006_student_stay_overlap` :
  - extension `btree_gist` ;
  - audit des conflits existants ;
  - contrainte d'exclusion `ex_student_stay_overlap`.
- Codes : `409 student_stay_overlap`.
- Fichiers : `internal/model/error.go`, `internal/repository/error.go`, `internal/service/stay.go`, migration `0006`.

---

## 3. Housing — Cleaning

### B5 — Statut `rejected`

- Ajout du statut `rejected` pour les requests que le scheduler ne peut pas accepter.
- Le rejet libère le quota hebdomadaire de l'unité.
- Colonnes d'audit : `rejected_at`, `rejected_by`, `rejection_reason`.
- Raisons : `no_capacity`, `no_shift`, `expired`, `stay_ended`.
- Méthode interne `Reject(...)` dans le repository et le service.
- **Pas d'endpoint HTTP de cancel** et **pas de waitlist** (décision produit).
- `pending`, `scheduled` et `completed` bloquent toujours la semaine ; `rejected` et `cancelled` la libèrent.
- Migrations : `0007_cleaning_request_rejected_status`, `0008_cleaning_request_rejected_quota`.
- Fichiers : `internal/model/cleaning.go`, `internal/repository/cleaning.go`, `internal/service/cleaning.go`, `contracts/openapi.yaml`.

### D5 — Début et durée réelle des tâches

- `cleaning_tasks.started_at` rempli au passage `pending → in_progress`.
- `actual_duration_seconds` calculé au passage `in_progress → done`.
- Les champs sont exposés dans l'API `CleaningTask`.
- Migration : `0009_cleaning_task_timing`.
- Fichiers : `internal/model/cleaning.go`, `internal/repository/cleaning.go`, `internal/handler/handler_cleaning.go`, `contracts/openapi.yaml`.

---

## 4. Quick wins / ops

### D7 — Timezone fail-fast

- `time.LoadLocation("Africa/Casablanca")` ne retombe plus silencieusement sur UTC : le service refuse de démarrer si le fuseau est introuvable.
- Fichier : `services/housing/api/cmd/server/main.go`.

### Audit B2

- Script read-only : `services/housing/api/scripts/audit_student_stay_overlaps.sql`.
- Liste les paires de stays qui se chevauchent avant migration en production.

### Tests

- Tests unitaires Housing : assignation, validation étudiant, campus scope, chevauchement, rejet, timing des tâches.
- Les tests sont sur la branche `test/SCRUM-XX-FIX`.
- Un test D5 (`handler_cleaning_task_test.go`) reste à commiter sur la branche courante.

### Documentation

- `docs/domain-model.md` : invariants mis à jour (occupation unique, campus scope, rejet scheduler).
- `docs/housing-cleaning-request.md` : assignation validée via Identity.
- `contracts/openapi.yaml` : nouveaux champs et statuts.

---

## 5. Décisions / hors scope

- **B4 — rate limiting** : abandonné par décision.
- **Nginx `/healthz`** : abandonné, aucune modification conservée.
- **Cancel étudiant** : non implémenté.
- **Suspension immédiate** : non tranchée.
- **Partner API** : contrats non implémentés.

---

## 6. Scheduler — spécification cible

### 6.1 Décisions produit

| Élément | Décision |
|---|---|
| Fenêtre de réservation | **20:00 → 23:59** locales |
| Cutoff | **07:00** |
| Run | **07:00**, pour les nettoyages du jour (+ catch-up au démarrage) |
| Date cible d'une request | **Toujours demain** (lundi 22:00 → mardi ; mardi 20:00 → mercredi) |
| Request hors fenêtre | Refusée (`422 outside_booking_window`) |
| Zones communes | **Toutes, quotidiennement** |
| Shift | **08:00–17:00** |
| Pause | **12:00–13:00** |
| Temps productif | **480 min**, deux blocs de 240 |
| Opérateurs | Nombre **dynamique** = opérateurs assignés au campus |
| Politique de rejet | `no_capacity` / `no_shift` / `stay_ended` / `expired` |
| Après un rejet | L'étudiant crée une **nouvelle request le lendemain** |
| Idempotence | **Un run par jour**, re-run safe |
| Périmètre MVP | **Zones communes + requests étudiantes** |

> La règle de date cible et le refus hors fenêtre modifient `resolveScheduledDate` : c'est un prérequis direct du scheduler.

### 6.2 Tâches et durées

| Code | Catégorie | Durée actuelle | Durée cible |
|---|---|---|---|
| `room` | living unit | 30 min | à confirmer |
| `apart` | living unit | 60 min | à confirmer |
| `corridor` | common area | 15 min | à confirmer |
| `kitchen` | common area | 45 min | à confirmer |
| `laundry` | common area | 50 min | à confirmer |
| `deportation` | ? | ? | à définir |

### 6.3 Bloquant pour le scheduler

| Élément | Pourquoi |
|---|---|
| Durées définitives par type de tâche | Le scheduler a besoin d'une durée par tâche |
| Nature de `deportation` | Type réel ou à retirer |
| Granularité de `apart` | Une tâche par appartement ou par pièce |
| Source du nombre d'opérateurs | Par résidence ? par jour ? table d'entrée ? |
| Créneaux morning/afternoon | 08:00–12:00 / 13:00–17:00 ? |
| Périmètre MVP | Faisabilité seule, ou aussi proximité et fairness |
| Schéma `task_types` / `scheduling_runs` | Données nécessaires au scheduler |
| Algorithme | Collecte, faisabilité, affectation, ordonnancement, rejet |
| Appel à `Reject` | Rend B5 réellement opérationnel |
| Tests scheduler | Unitaires + intégration |

### 6.4 Qualité / production

| Élément | Pourquoi |
|---|---|
| D10 — harnais d'intégration | Éviter les régressions |
| B7 — contrat d'erreur unifié | Cohérence gateway/services/OpenAPI |
| B6 — décision suspension | Documenter ou implémenter |
| Migrations from empty + rollback | Déploiement neuf |
| Observabilité | Logs/metrics des runs, échecs, rejets |
| Tests de concurrence | Dernière chambre, refresh reuse, quota, reject vs schedule |
| Tests de dépendance | Identity/DB down, timeouts |
| Pagination / filtres / tri | Listes |
| Validation exhaustive | Bornes, Unicode, content-type, champs extra |
| D9 — contrats partner | Implémenter ou retirer |
| Revalidation périodique des assignments | Si rôle/campus change dans Identity |

### 6.5 Backlog optionnel

| Élément | Statut |
|---|---|
| Partner endpoints | Optionnel |
| Duration learning (estimé vs réel) | Optionnel |
| Absence / réassignation opérateur | Optionnel |
| Modèle de capacité des zones communes | Optionnel |
| `last_cleaned` dédié | Dérivable, pas prioritaire |
| Règles de transfert / changement de chambre | Optionnel |
