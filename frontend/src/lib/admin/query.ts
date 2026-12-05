// ra-core passes camelCase field names from the Datagrid columns; the backend
// accepts only these snake_case sort columns.
const SORT_FIELDS: Record<string, string> = {
  firstName: "first_name",
  lastName: "last_name",
  email: "email",
  role: "role",
  status: "status",
  createdAt: "created_at",
  updatedAt: "updated_at",
};

export type ListPagination = { page: number; perPage: number };
export type ListSort = { field: string; order: "ASC" | "DESC" };
export type ListFilter = {
  q?: string;
  role?: string;
  status?: string;
  campus?: string;
};

export type ListParams = {
  pagination?: ListPagination;
  sort?: ListSort;
  filter?: ListFilter;
};

export function buildListQuery(params: ListParams): URLSearchParams
{
  const search = new URLSearchParams();

  if (params.pagination)
  {
    // The backend accepts pageSize 1..100; clamp so stray large requests
    // (e.g. an exporter asking for 1000) don't fail with a 422.
    const page = Math.max(params.pagination.page, 1);
    const perPage = Math.min(Math.max(params.pagination.perPage, 1), 100);
    search.set("page", String(page));
    search.set("pageSize", String(perPage));
  }

  if (params.sort)
  {
    const field = SORT_FIELDS[params.sort.field];
    if (field)
    {
      search.set("sort", field);
    }
    search.set("order", params.sort.order === "ASC" ? "asc" : "desc");
  }

  const filter = params.filter ?? {};

  if (filter.q) search.set("q", String(filter.q));
  if (filter.role) search.set("role", String(filter.role));
  if (filter.status) search.set("status", String(filter.status));
  if (filter.campus) search.set("campus", String(filter.campus));

  return search;
}

export function toListResult<T>(
  page: { data: T[]; meta: { total: number } },
): { data: T[]; total: number }
{
  return { data: page.data, total: page.meta.total };
}
