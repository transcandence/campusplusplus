"use client";

import { useListContext } from "ra-core";
import { CAMPUSES, USER_ROLES, USER_STATUSES } from "@/lib/admin/users";

type Choice = { id: string; name: string };

/**
 * A plain controlled <select> that updates the list filter directly.
 *
 * We avoid the kit's <SelectInput> here because it registers with ra-core's
 * FilterLiveForm, which triggers a React 19 dev-only "setState during render"
 * warning. A native select updates `setFilters` on change instead.
 */
function SelectFilter({
  source,
  label,
  choices,
}: {
  source: string;
  label: string;
  choices: Choice[];
}) {
  const { filterValues, setFilters, displayedFilters } = useListContext();
  const value = (filterValues[source] as string | undefined) ?? "";

  return (
    <label className="flex flex-col gap-1 text-sm">
      <span className="text-muted-foreground">{label}</span>
      <select
        className="h-9 rounded-md border border-border bg-background px-2 text-foreground outline-none focus:ring-1 focus:ring-ring"
        style={{ accentColor: "var(--foreground)", outlineColor: "var(--ring)" }}
        value={value}
        onChange={(event) => {
          const next = { ...filterValues };

          if (event.target.value) {
            next[source] = event.target.value;
          } else {
            delete next[source];
          }

          setFilters(next, displayedFilters);
        }}
      >
        <option value="">All</option>
        {choices.map((choice) => (
          <option key={choice.id} value={choice.id}>
            {choice.name}
          </option>
        ))}
      </select>
    </label>
  );
}

export function UserFilterBar() {
  return (
    <div className="my-2 flex flex-wrap items-end gap-2">
      <SelectFilter source="role" label="Role" choices={USER_ROLES} />
      <SelectFilter source="status" label="Status" choices={USER_STATUSES} />
      <SelectFilter source="campus" label="Campus" choices={CAMPUSES} />
    </div>
  );
}
