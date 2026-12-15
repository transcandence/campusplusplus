#!/usr/bin/env python3
"""Bridge partner operators into housing's housekeeper_assignments.

GET /partner/shifts joins housing.housekeeper_assignments on
user_id = operator_id AND partner_company_id = <key's company>, but no
HTTP endpoint writes partner_company_id (only the housing seed does, for
its demo operator). Operators created via the partner API therefore have
no housing-side link and partner-shifts returns [].

This script closes that gap for the simulation: it reads the exported
Newman environment (E2E_ENV_FILE), takes e2ePartnerOperators (ids) and
cfgPartnerCompanyId (or $E2E_PARTNER_COMPANY_ID override), and upserts
one housekeeper_assignments row per operator (residence from the
operator's first assignment in e2eAssignments, else
$E2E_PARTNER_ASSIGNMENT_RESIDENCE_ID or residence 1).

Usage (standalone, e.g. after a GUI run with an exported environment):
  E2E_ENV_FILE=path/to/env.json E2E_PARTNER_COMPANY_ID=3 \
    python3 bridge-partner-assignments.py
The Newman runner (run-e2e.sh) invokes it automatically after 07-*.
Set E2E_BRIDGE_PARTNER_ASSIGNMENTS=0 to disable the runner hook.
Exit 0 = bridged or skipped (missing company id / no operators);
exit 1 = database error.
"""
import json
import os
import subprocess
import sys
from pathlib import Path


def load_env_values(path):
    data = json.loads(Path(path).read_text())
    return {v["key"]: v.get("value", "") for v in data.get("values", [])}


def main():
    env_file = os.environ.get("E2E_ENV_FILE")
    if not env_file:
        print("bridge: E2E_ENV_FILE not set, skipping", file=sys.stderr)
        return 0
    values = load_env_values(env_file)

    company_id = os.environ.get("E2E_PARTNER_COMPANY_ID") or values.get("cfgPartnerCompanyId", "")
    if not str(company_id).strip().isdigit() or int(company_id) <= 0:
        print("bridge: cfgPartnerCompanyId not set in environment, skipping "
              "(pass --env-var cfgPartnerCompanyId=<id> to Newman)", file=sys.stderr)
        return 0
    company_id = int(company_id)

    try:
        operators = json.loads(values.get("e2ePartnerOperators") or "[]")
        assignments = json.loads(values.get("e2eAssignments") or "[]")
    except json.JSONDecodeError as e:
        print(f"bridge: cannot parse exported environment: {e}", file=sys.stderr)
        return 1
    if not operators:
        print("bridge: no e2ePartnerOperators in environment, skipping", file=sys.stderr)
        return 0

    default_residence = int(os.environ.get("E2E_PARTNER_ASSIGNMENT_RESIDENCE_ID") or 1)
    residence_by_operator = {}
    for a in assignments:
        residence_by_operator.setdefault(a.get("operatorId"), a.get("residenceId"))

    rows = []
    for op in operators:
        residence_id = residence_by_operator.get(op["id"]) or default_residence
        rows.append(f"({int(op['id'])}, {int(residence_id)}, {company_id})")
    sql = (
        "INSERT INTO housekeeper_assignments (user_id, residence_id, partner_company_id) VALUES "
        + ", ".join(rows)
        + " ON CONFLICT (user_id) DO UPDATE SET partner_company_id = EXCLUDED.partner_company_id;"
    )

    root = Path(__file__).resolve().parents[3]
    compose = root / "infra" / "compose" / "docker-compose.yml"
    cmd = [
        "docker", "compose", "-f", str(compose), "--profile", "all", "exec", "-T", "postgres",
        "psql", "-U", "campus", "-d", "campus_housing", "-v", "ON_ERROR_STOP=1", "-c", sql,
    ]
    result = subprocess.run(cmd, capture_output=True, text=True)
    if result.returncode != 0:
        print(f"bridge: psql failed:\n{result.stdout}\n{result.stderr}", file=sys.stderr)
        return 1
    print(f"bridge: linked {len(rows)} partner operator(s) to company {company_id} "
          f"in housekeeper_assignments")
    return 0


if __name__ == "__main__":
    sys.exit(main())
