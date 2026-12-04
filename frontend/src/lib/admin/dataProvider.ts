import type {
  CreateParams,
  DataProvider,
  DeleteManyParams,
  DeleteManyResult,
  DeleteParams,
  GetListParams,
  GetManyParams,
  GetManyReferenceParams,
  GetOneParams,
  RaRecord,
  UpdateManyParams,
  UpdateManyResult,
  UpdateParams,
} from "ra-core";
import type {
  AdminCreateUserRequest,
  AdminUpdateUserRequest,
  HttpClient,
  UserAdminView,
  UsersPage,
} from "@platform/api-client";

import { diffUpdate } from "./diff";
import { buildListQuery, toListResult, type ListFilter } from "./query";

type ListLikeParams = {
  pagination?: { page: number; perPage: number };
  sort?: { field: string; order: "ASC" | "DESC" };
  filter?: ListFilter;
};

function resourcePath(resource: string): string
{
  return `/identity/${resource}`;
}

export function createAdminDataProvider(http: HttpClient): DataProvider
{
  async function list<RecordType extends RaRecord = any>(
    resource: string,
    params: ListLikeParams,
  ): Promise<{ data: RecordType[]; total: number }>
  {
    const query = buildListQuery({
      pagination: params.pagination,
      sort: params.sort,
      filter: params.filter,
    });

    const page = await http.request<UsersPage>(
      `${resourcePath(resource)}?${query.toString()}`,
    );
    const { data, total } = toListResult(page);

    return { data: data as unknown as RecordType[], total };
  }

  return {
    async getList<RecordType extends RaRecord = any>(
      resource: string,
      params: GetListParams,
    )
    {
      return list<RecordType>(resource, {
        pagination: params.pagination,
        sort: params.sort,
        filter: params.filter as ListFilter,
      });
    },

    async getOne<RecordType extends RaRecord = any>(
      resource: string,
      params: GetOneParams<RecordType>,
    )
    {
      const data = await http.request<UserAdminView>(
        `${resourcePath(resource)}/${params.id}`,
      );
      return { data: data as unknown as RecordType };
    },

    async getMany<RecordType extends RaRecord = any>(
      resource: string,
      params: GetManyParams<RecordType>,
    )
    {
      const data = await Promise.all(
        params.ids.map((id) =>
          http.request<UserAdminView>(`${resourcePath(resource)}/${id}`),
        ),
      );
      return { data: data as unknown as RecordType[] };
    },

    async getManyReference<RecordType extends RaRecord = any>(
      resource: string,
      params: GetManyReferenceParams,
    )
    {
      const filter = {
        ...(params.filter as ListFilter),
        [params.target]: params.id,
      } as ListFilter;

      return list<RecordType>(resource, {
        pagination: params.pagination,
        sort: params.sort,
        filter,
      });
    },

    async create<
      RecordType extends Omit<RaRecord, "id"> = any,
      ResultRecordType extends RaRecord = RecordType & { id: string | number },
    >(resource: string, params: CreateParams)
    {
      const data = await http.request<UserAdminView>(resourcePath(resource), {
        method: "POST",
        body: JSON.stringify(params.data as AdminCreateUserRequest),
      });
      return { data: data as unknown as ResultRecordType };
    },

    async update<RecordType extends RaRecord = any>(
      resource: string,
      params: UpdateParams,
    )
    {
      const patch = diffUpdate(
        params.previousData as Record<string, unknown> | undefined,
        params.data as Record<string, unknown>,
      );

      // Nothing changed → don't send an empty PATCH (backend returns 422).
      if (Object.keys(patch).length === 0)
      {
        return { data: params.data as unknown as RecordType };
      }

      const data = await http.request<UserAdminView>(
        `${resourcePath(resource)}/${params.id}`,
        {
          method: "PATCH",
          body: JSON.stringify(patch as AdminUpdateUserRequest),
        },
      );
      return { data: data as unknown as RecordType };
    },

    async delete<RecordType extends RaRecord = any>(
      resource: string,
      params: DeleteParams<RecordType>,
    )
    {
      await http.request<void>(`${resourcePath(resource)}/${params.id}`, {
        method: "DELETE",
      });
      return { data: (params.previousData ?? ({ id: params.id } as RecordType)) };
    },

    async updateMany<RecordType extends RaRecord = any>(
      _resource: string,
      _params: UpdateManyParams,
    ): Promise<UpdateManyResult<RecordType>>
    {
      throw new Error("updateMany is not supported: the admin API has no bulk endpoint.");
    },

    async deleteMany<RecordType extends RaRecord = any>(
      _resource: string,
      _params: DeleteManyParams<RecordType>,
    ): Promise<DeleteManyResult<RecordType>>
    {
      throw new Error("deleteMany is not supported: the admin API has no bulk endpoint.");
    },
  };
}
