"use client";

import { useEffect, useState } from "react";
import { useListContext } from "ra-core";
import { CAMPUSES, USER_ROLES, USER_STATUSES } from "@/lib/admin/users";

type Choice = { id: string; name: string };

/**
 * Plain controlled filter inputs that update the list filter directly.
 *
 * We avoid the kit's <TextInput>/<SelectInput> (and FilterLiveForm) here because
 * they register via ra-core's useInput, which triggers a React 19 dev-only
 * "Cannot update a component while rendering a different component" warning when
 * used inside FilterLiveForm. These inputs update `setFilters` on change instead.
 */
function SearchFilter({
  source,
  placeholder,
}: {
  source: string;
  placeholder: string;
}) {
  const { filterValues, setFilters, displayedFilters } = useListContext();
  const applied = (filterValues[source] as string | undefined) ?? "";
  const [value, setValue] = useState(applied);

  // Keep local input in sync when filters are cleared/changed externally.
  useEffect(() => {
    setValue(applied);
  }, [applied]);

  // Debounce pushing the value into the list filter.
  useEffect(() => {
    if (value === applied) return;

    const timeout = setTimeout(() => {
      const next = { ...filterValues };

      if (value) {
        next[source] = value;
      } else {
        delete next[source];
      }

      setFilters(next, displayedFilters);
    }, 300);

    return () => clearTimeout(timeout);
  }, [value, applied, source, filterValues, setFilters, displayedFilters]);

  return (
    <label className="flex w-full min-w-0 flex-col gap-1 text-sm sm:flex-1">
      <span className="text-muted-foreground">Search</span>
      <input
        type="search"
        className="h-9 w-full rounded-md border border-border bg-background px-2 text-foreground outline-none focus:ring-1 focus:ring-ring"
        placeholder={placeholder}
        value={value}
        onChange={(event) => setValue(event.target.value)}
      />
    </label>
  );
}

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
    <label className="flex w-full flex-col gap-1 text-sm sm:w-44 sm:flex-none">
      <span className="text-muted-foreground">{label}</span>
      <select
        className="h-9 w-full rounded-md border border-border bg-background px-2 text-foreground outline-none focus:ring-1 focus:ring-ring"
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
    <div className="my-2 flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end sm:gap-2">
      <SearchFilter source="q" placeholder="Search users..." />
      <SelectFilter source="role" label="Role" choices={USER_ROLES} />
      <SelectFilter source="status" label="Status" choices={USER_STATUSES} />
      <SelectFilter source="campus" label="Campus" choices={CAMPUSES} />
    </div>
  );
}
