import type { HttpClient } from "../client/types";
import type {
  Stay,
  ListStaysQuery,
  CreateStayRequest,
  CancelStayRequest,
  CleaningRequest,
  CleaningRequestInput,
  CleaningShift,
  CleaningTask,
  ListMyShiftsQuery,
  ListCleaningTasksQuery,
  Residence,
  DormUnit,
  HousekeeperAssignment,
  CreateHousekeeperAssignmentRequest,
  ListResidencesQuery,
  ListDormUnitsQuery,
  HousingUserLookup,
  LookupHousingUserQuery,
  ListHousekeeperAssignmentsQuery,
  ListShiftsQuery,
  AssignShiftOperatorRequest,
} from "./housing.types";

export function createHousingApi(http: HttpClient) {
  return {
    async listStays(filters?: ListStaysQuery): Promise<Stay[]> {
      const query = new URLSearchParams();

      if (filters) {
        Object.entries(filters).forEach(([key, value]) => {
          if (value !== undefined) {
            query.set(key, String(value));
          }
        });
      }

      const queryString = query.toString();

      return http.request<Stay[]>(
        `/housing/stays${queryString ? `?${queryString}` : ""}`,
      );
    },

    async createStay(data: CreateStayRequest): Promise<Stay> {
      return http.request<Stay>("/housing/stays", {
        method: "POST",
        body: JSON.stringify(data),
      });
    },

    async lookupHousingUser(
        filters: LookupHousingUserQuery,
        ): Promise<HousingUserLookup> {
            const query = new URLSearchParams({
            email: filters.email,
        });

        return http.request<HousingUserLookup>(
        `/housing/users/lookup?${query.toString()}`,
        );
    },

    async getStay(stayId: number): Promise<Stay> {
      return http.request<Stay>(`/housing/stays/${stayId}`);
    },

    async checkInStay(stayId: number): Promise<Stay> {
      return http.request<Stay>(`/housing/stays/${stayId}/check-in`, {
        method: "POST",
      });
    },

    async checkOutStay(stayId: number): Promise<Stay> {
      return http.request<Stay>(`/housing/stays/${stayId}/check-out`, {
        method: "POST",
      });
    },

    async cancelStay(
      stayId: number,
      data?: CancelStayRequest,
    ): Promise<Stay> {
      return http.request<Stay>(`/housing/stays/${stayId}/cancel`, {
        method: "POST",
        ...(data && { body: JSON.stringify(data) }),
      });
    },

    async getMyStay(): Promise<Stay> {
      return http.request<Stay>("/housing/me/stay");
    },

    async createCleaningRequest(
      data: CleaningRequestInput,
    ): Promise<CleaningRequest> {
      return http.request<CleaningRequest>("/housing/cleaning-requests", {
        method: "POST",
        body: JSON.stringify(data),
      });
    },

    async listMyCleaningRequests(): Promise<CleaningRequest[]> {
      return http.request<CleaningRequest[]>("/housing/me/cleaning-requests");
    },

    async listMyShifts(
      filters?: ListMyShiftsQuery,
    ): Promise<CleaningShift[]> {
      const query = new URLSearchParams();

      if (filters) {
        Object.entries(filters).forEach(([key, value]) => {
          if (value !== undefined) {
            query.set(key, String(value));
          }
        });
      }

      const queryString = query.toString();

      return http.request<CleaningShift[]>(
        `/housing/me/shifts${queryString ? `?${queryString}` : ""}`,
      );
    },

    async listCleaningTasks(
      filters?: ListCleaningTasksQuery,
    ): Promise<CleaningTask[]> {
      const query = new URLSearchParams();

      if (filters) {
        Object.entries(filters).forEach(([key, value]) => {
          if (value !== undefined) {
            query.set(key, String(value));
          }
        });
      }

      const queryString = query.toString();

      return http.request<CleaningTask[]>(
        `/housing/cleaning-tasks${queryString ? `?${queryString}` : ""}`,
      );
    },

    async startCleaningTask(taskId: number): Promise<CleaningTask> {
      return http.request<CleaningTask>(
        `/housing/cleaning-tasks/${taskId}/start`,
        { method: "POST" },
      );
    },

    async completeCleaningTask(taskId: number): Promise<CleaningTask> {
      return http.request<CleaningTask>(
        `/housing/cleaning-tasks/${taskId}/complete`,
        { method: "POST" },
      );
    },

    async skipCleaningTask(taskId: number): Promise<CleaningTask> {
        return http.request<CleaningTask>(
        `/housing/cleaning-tasks/${taskId}/skip`,
        {
            method: "POST",
        },
    );    
    },

    async listResidences(
      filters?: ListResidencesQuery,
    ): Promise<Residence[]> {
      const query = new URLSearchParams();

      if (filters) {
        Object.entries(filters).forEach(([key, value]) => {
          if (value !== undefined) {
            query.set(key, String(value));
          }
        });
      }

      const queryString = query.toString();

      return http.request<Residence[]>(
        `/housing/residences${queryString ? `?${queryString}` : ""}`,
      );
    },

    async listDormUnits(
      filters?: ListDormUnitsQuery,
    ): Promise<DormUnit[]> {
      const query = new URLSearchParams();

      if (filters) {
        Object.entries(filters).forEach(([key, value]) => {
          if (value !== undefined) {
            query.set(key, String(value));
          }
        });
      }

      const queryString = query.toString();

      return http.request<DormUnit[]>(
        `/housing/dorm-units${queryString ? `?${queryString}` : ""}`,
      );
    },

    async createHousekeeperAssignment(
      data: CreateHousekeeperAssignmentRequest,
    ): Promise<HousekeeperAssignment> {
      return http.request<HousekeeperAssignment>(
        "/housing/housekeeper-assignments",
        {
          method: "POST",
          body: JSON.stringify(data),
        },
      );
    },

    async listHousekeeperAssignments(
        filters?: ListHousekeeperAssignmentsQuery,
        ): Promise<HousekeeperAssignment[]> {
        const query = new URLSearchParams();

        if (filters?.residenceId !== undefined) {
            query.set("residenceId", String(filters.residenceId));
        }

        const queryString = query.toString();

        return http.request<HousekeeperAssignment[]>(
            `/housing/housekeeper-assignments${queryString ? `?${queryString}` : ""}`,
        );  
    },

    async listShifts(
    filters?: ListShiftsQuery,
    ): Promise<CleaningShift[]> {
        const query = new URLSearchParams();

        if (filters?.date !== undefined) {
            query.set("date", filters.date);
        }

        if (filters?.residenceId !== undefined) {
            query.set("residenceId", String(filters.residenceId));
        }

        const queryString = query.toString();

        return http.request<CleaningShift[]>(
            `/housing/shifts${queryString ? `?${queryString}` : ""}`,
        );
    },

    async assignShiftOperator(
    shiftId: number,
    data: AssignShiftOperatorRequest,
    ): Promise<CleaningShift> {
        return http.request<CleaningShift>(
            `/housing/shifts/${shiftId}/assign`,
            {
                method: "POST",
                body: JSON.stringify(data),
            },
        );
    },

    async unassignShiftOperator(
        shiftId: number,
        ): Promise<CleaningShift> {
        return http.request<CleaningShift>(
            `/housing/shifts/${shiftId}/unassign`,
            {
            method: "POST",
            },
        );
    },
  };
}
