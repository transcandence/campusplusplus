
import { describe, it, expect, vi, beforeEach } from "vitest";

import { createHousingApi } from "./housing.api";
import type { HttpClient } from "../client/types";

import type {
  CreateStayRequest,
  CleaningRequestInput,
  CreateHousekeeperAssignmentRequest,
  AssignShiftOperatorRequest,
} from "./housing.types";

describe("Housing API", () => {
  const request = vi.fn();

  const http = {
    request,
  } as unknown as HttpClient;

  const housingApi = createHousingApi(http);

  beforeEach(() => {
    vi.clearAllMocks();
  });

  // -------------------------
  // Stays
  // -------------------------

  describe("Stays", () => {
    it("should list stays", async () => {
      request.mockResolvedValue([]);

      await housingApi.listStays();

      expect(request).toHaveBeenCalledWith("/housing/stays");
    });

    it("should list stays with filters", async () => {
      request.mockResolvedValue([]);

      await housingApi.listStays({ studentId: 10 });

      expect(request).toHaveBeenCalledWith(
        "/housing/stays?studentId=10",
      );
    });

    it("should create a stay", async () => {
      const data = {
        studentId: 10,
        dormUnitId: 5,
        startDate: "2026-12-05",
        endDate: "2027-06-05",
      } as CreateStayRequest;

      request.mockResolvedValue({ id: 1 });

      await housingApi.createStay(data);

      expect(request).toHaveBeenCalledWith("/housing/stays", {
        method: "POST",
        body: JSON.stringify(data),
      });
    });

    it("should get a stay by ID", async () => {
      request.mockResolvedValue({ id: 1 });

      await housingApi.getStay(1);

      expect(request).toHaveBeenCalledWith("/housing/stays/1");
    });

    it("should check in a student", async () => {
      request.mockResolvedValue({ id: 1 });

      await housingApi.checkInStay(1);

      expect(request).toHaveBeenCalledWith(
        "/housing/stays/1/check-in",
        { method: "POST" },
      );
    });

    it("should check out a student", async () => {
      request.mockResolvedValue({ id: 1 });

      await housingApi.checkOutStay(1);

      expect(request).toHaveBeenCalledWith(
        "/housing/stays/1/check-out",
        { method: "POST" },
      );
    });

    it("should cancel a stay", async () => {
      const data = { reason: "Student request" };

      request.mockResolvedValue({ id: 1 });

      await housingApi.cancelStay(1, data);

      expect(request).toHaveBeenCalledWith(
        "/housing/stays/1/cancel",
        {
          method: "POST",
          body: JSON.stringify(data),
        },
      );
    });

    it("should get the current student's stay", async () => {
      request.mockResolvedValue({ id: 1 });

      await housingApi.getMyStay();

      expect(request).toHaveBeenCalledWith("/housing/me/stay");
    });
  });

  // -------------------------
  // Cleaning requests
  // -------------------------

  describe("Cleaning requests", () => {
    it("should create a cleaning request", async () => {
      const data = {
        scheduledDate: "2026-12-05",
        slot: "morning",
      } as CleaningRequestInput;

      request.mockResolvedValue({ id: 1 });

      await housingApi.createCleaningRequest(data);

      expect(request).toHaveBeenCalledWith(
        "/housing/cleaning-requests",
        {
          method: "POST",
          body: JSON.stringify(data),
        },
      );
    });

    it("should list the student's cleaning requests", async () => {
      request.mockResolvedValue([]);

      await housingApi.listMyCleaningRequests();

      expect(request).toHaveBeenCalledWith(
        "/housing/me/cleaning-requests",
      );
    });
  });

  // -------------------------
  // Housekeeper operations
  // -------------------------

  describe("Housekeeper operations", () => {
    it("should list the housekeeper's shifts", async () => {
      request.mockResolvedValue([]);

      await housingApi.listMyShifts({
        date: "2026-12-04",
      });

      expect(request).toHaveBeenCalledWith(
        "/housing/me/shifts?date=2026-12-04",
      );
    });

    it("should list cleaning tasks", async () => {
      request.mockResolvedValue([]);

      await housingApi.listCleaningTasks();

      expect(request).toHaveBeenCalledWith(
        "/housing/cleaning-tasks",
      );
    });

    it("should start a cleaning task", async () => {
      request.mockResolvedValue({ id: 1 });

      await housingApi.startCleaningTask(1);

      expect(request).toHaveBeenCalledWith(
        "/housing/cleaning-tasks/1/start",
        { method: "POST" },
      );
    });

    it("should complete a cleaning task", async () => {
      request.mockResolvedValue({ id: 1 });

      await housingApi.completeCleaningTask(1);

      expect(request).toHaveBeenCalledWith(
        "/housing/cleaning-tasks/1/complete",
        { method: "POST" },
      );
    });

    it("should skip a cleaning task", async () => {
      request.mockResolvedValue({ id: 1, status: "skipped" });

      await housingApi.skipCleaningTask(1);

      expect(request).toHaveBeenCalledWith(
        "/housing/cleaning-tasks/1/skip",
        { method: "POST" },
      );
    });
  });

  // -------------------------
  // User lookup
  // -------------------------

  describe("User lookup", () => {
    it("should look up a user by email", async () => {
      request.mockResolvedValue({
        id: 10,
        email: "student@example.com",
        firstName: "John",
        lastName: "Doe",
        role: "student",
      });

      await housingApi.lookupHousingUser({
        email: "student@example.com",
      });

      expect(request).toHaveBeenCalledWith(
        "/housing/users/lookup?email=student%40example.com",
      );
    });
  });

  // -------------------------
  // Residence management
  // -------------------------

  describe("Residence management", () => {
    it("should list residences", async () => {
      request.mockResolvedValue([]);

      await housingApi.listResidences();

      expect(request).toHaveBeenCalledWith(
        "/housing/residences",
      );
    });

    it("should list dorm units", async () => {
      request.mockResolvedValue([]);

      await housingApi.listDormUnits({
        residenceId: 3,
      });

      expect(request).toHaveBeenCalledWith(
        "/housing/dorm-units?residenceId=3",
      );
    });

    it("should create a housekeeper assignment", async () => {
      const data = {
        userId: 15,
        residenceId: 3,
      } as CreateHousekeeperAssignmentRequest;

      request.mockResolvedValue({ id: 1 });

      await housingApi.createHousekeeperAssignment(data);

      expect(request).toHaveBeenCalledWith(
        "/housing/housekeeper-assignments",
        {
          method: "POST",
          body: JSON.stringify(data),
        },
      );
    });

    it("should list all housekeeper assignments", async () => {
      request.mockResolvedValue([]);

      await housingApi.listHousekeeperAssignments();

      expect(request).toHaveBeenCalledWith(
        "/housing/housekeeper-assignments",
      );
    });

    it("should list housekeeper assignments by residence", async () => {
      request.mockResolvedValue([]);

      await housingApi.listHousekeeperAssignments({
        residenceId: 3,
      });

      expect(request).toHaveBeenCalledWith(
        "/housing/housekeeper-assignments?residenceId=3",
      );
    });
  });

  // -------------------------
  // Shift management (Supervisor)
  // -------------------------

  describe("Shift management", () => {
    it("should list shifts", async () => {
      request.mockResolvedValue([]);

      await housingApi.listShifts();

      expect(request).toHaveBeenCalledWith("/housing/shifts");
    });

    it("should list shifts with date and residence filters", async () => {
      request.mockResolvedValue([]);

      await housingApi.listShifts({
        date: "2026-12-10",
        residenceId: 3,
      });

      expect(request).toHaveBeenCalledWith(
        "/housing/shifts?date=2026-12-10&residenceId=3",
      );
    });

    it("should assign an operator to a shift", async () => {
      const data = {
        operatorId: 15,
      } as AssignShiftOperatorRequest;

      request.mockResolvedValue({
        id: 1,
        operatorId: 15,
      });

      await housingApi.assignShiftOperator(1, data);

      expect(request).toHaveBeenCalledWith(
        "/housing/shifts/1/assign",
        {
          method: "POST",
          body: JSON.stringify(data),
        },
      );
    });

    it("should unassign an operator from a shift", async () => {
      request.mockResolvedValue({
        id: 1,
        operatorId: null,
      });

      await housingApi.unassignShiftOperator(1);

      expect(request).toHaveBeenCalledWith(
        "/housing/shifts/1/unassign",
        { method: "POST" },
      );
    });
  });
});
