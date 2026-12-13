// Nullable fields where an empty form input must mean "clear this" (null),
// not "save an empty string" (which the backend rejects).
const CLEARABLE = new Set(["phone", "gender", "workerRole"]);

/**
 * Returns the fields whose value differs between `previous` and `next`.
 * A cleared nullable field becomes `null` so the backend clears it.
 * Returns an empty object when nothing changed.
 */
export function diffUpdate(
  previous: Record<string, unknown> | undefined,
  next: Record<string, unknown>,
): Record<string, unknown>
{
  if (!previous)
  {
    return { ...next };
  }

  const patch: Record<string, unknown> = {};

  for (const key of Object.keys(next))
  {
    const value = next[key];

    if (value !== previous[key])
    {
      patch[key] = CLEARABLE.has(key) && value === "" ? null : value;
    }
  }

  return patch;
}
