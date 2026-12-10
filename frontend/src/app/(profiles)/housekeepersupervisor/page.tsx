"use client";

import { useState} from "react";

import { housingApi } from "@/lib/auth/api";
import type { HousingUserLookup, Residence,  CleaningShift } from "@platform/api-client";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import { getApiErrorMessage } from "@/lib/utils/problem-details";

import styles from "./page.module.css";

export default function HousekeeperSupervisorPage() {
  const { shouldWait } = useAuthRedirect({
    whenUnauthenticated: "/login?returnTo=%2Fhousekeepersupervisor",
    requiredWorkerRole: "housekeeper_supervisor",
    whenUnauthorized: "/",
  });

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [email, setEmail] = useState("");

  const [housekeeper, setHousekeeper] = useState<HousingUserLookup | null>(null);
  const [residences, setResidences] = useState<Residence[]>([]);
  const [selectedResidence, setSelectedResidence] = useState<Residence | null>(null);

  const [shifts, setShifts] = useState<CleaningShift[]>([]);
  const [selectedDate, setSelectedDate] = useState<string | null>(null);
  const [shiftsLoading, setShiftsLoading] = useState(false);
  const [shiftsError, setShiftsError] = useState("");

  const [assigningShiftId, setAssigningShiftId] = useState<number | null>(null);
  const [assignmentError, setAssignmentError] = useState("");
  const [unassigningShiftId, setUnassigningShiftId] = useState<number | null>(null);
  const [unassignmentError, setUnassignmentError] = useState("");
  

  if (shouldWait) {
    return <p>Checking access permission...</p>;
  }

  async function findHousekeeper() {

    if (loading || assigningShiftId !== null ||
        unassigningShiftId !== null) {
    return;
  }
    setError("");
    setHousekeeper(null);
    setResidences([]);
    setSelectedResidence(null);
    setShifts([]);
    setShiftsError("");
    setAssignmentError("");
    setUnassignmentError("");
    setSelectedDate(null);
    setShiftsLoading(false);

    if (!email.trim()) {
      setError("Please enter a housekeeper email.");
      return;
    }

    try {
      setLoading(true);

      const user = await housingApi.lookupHousingUser({
        email: email.trim(),
      });

      if (user.role !== "worker") {
        setError("This user is not a worker.");
        return;
      }

      if (user.workerRole !== "housekeeper_operator") {
        setError("This user is not a housekeeper operator.");
        return;
      }

      if (user.status !== "active") {
        setError("This housekeeper is not active.");
        return;
      }

      setHousekeeper(user);

      try {
        const data = await housingApi.listResidences();

        setResidences(data);

        if (data.length === 0) {
          setError("No residences are currently available.");
        }
      } catch (residenceError) {
        setError(
          getApiErrorMessage(
            residenceError,
            "Housekeeper found, but failed to load residences.",
          ),
        );
      }
    } catch (error) {
      setError(
        getApiErrorMessage(
          error,
          "Housekeeper not found. Please check the email.",
        ),
      );
    } finally {
      setLoading(false);
    }
  }

  async function loadShifts(residenceId: number, date: string | null) {
    setShiftsError("");
    setShifts([]);
    setAssignmentError("");
    setUnassignmentError("");

    if (!date) 
    {
        setShiftsLoading(false);
        return;
    }

    try {
        setShiftsLoading(true);

        const data = await housingApi.listShifts({
        residenceId,
        date,
        });

        setShifts(data);
    } catch (error) {
            setShiftsError(
            getApiErrorMessage(error, "Failed to load shifts."),
            );
    } finally {
            setShiftsLoading(false);
    }
    }

    const availableShifts = shifts.filter(
    (shift) => shift.status === "planned" && shift.operatorId === null,
    );

    async function assignHousekeeperToShift(shiftId: number) {
    if (!housekeeper || !selectedResidence ||!selectedDate) 
        return;

    setAssignmentError("");

    try {
        setAssigningShiftId(shiftId);

        await housingApi.assignShiftOperator(shiftId, {
        operatorId: housekeeper.id,
        });

        await loadShifts(selectedResidence.id, selectedDate);
    } catch (error) {
        setAssignmentError(
        getApiErrorMessage(error, "Failed to assign housekeeper to shift."),
        );
    } finally {
        setAssigningShiftId(null);
    }
    }

     const assignedShifts = shifts.filter(
    (shift) => shift.status === "planned" && shift.operatorId === housekeeper?.id,
    );

    async function unassignHousekeeperFromShift(shiftId: number) {
    if (!selectedResidence || !selectedDate) 
        return;

    setUnassignmentError("");

    try {
        setUnassigningShiftId(shiftId);

        await housingApi.unassignShiftOperator(shiftId);

        await loadShifts(selectedResidence.id, selectedDate);
    } catch (error) {
        setUnassignmentError(
        getApiErrorMessage(error, "Failed to unassign housekeeper from shift."),
        );
    } finally {
        setUnassigningShiftId(null);
    }
    }

  return (
    <section className={styles.layout}>
      <div className={styles.navbar}>
        <AuthHeader variant="solid" />
      </div>

      <main className={styles.page}>
        <div className={styles.container}>
          <header className={styles.header}>
            <h1 className={styles.title}>Housekeeper Management</h1>

            <p className={styles.description}>
              Find a housekeeper, select a residence, and manage their shifts.
            </p>
          </header>

          <section className={styles.card}>
            <h2 className={styles.sectionTitle}>
              1. Find a housekeeper
            </h2>

            <label
              className={styles.fieldLabel}
              htmlFor="housekeeper-email"
            >
              Housekeeper email
            </label>

            <input
              className={styles.input}
              id="housekeeper-email"
              type="email"
              placeholder="Enter the housekeeper's email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              disabled={loading}
            />

            <div className={styles.actionRow}>
              <button
                className={styles.button}
                type="button"
                onClick={findHousekeeper}
                disabled={loading || assigningShiftId !== null ||
                unassigningShiftId !== null}
              >
                {loading ? "Searching..." : "Find housekeeper"}
              </button>

              {error && (
                <div
                  className={`${styles.message} ${styles.error}`}
                  role="alert"
                >
                  {error}
                </div>
              )}
            </div>

            {housekeeper && (
              <div className={styles.housekeeperDetails}>
                <h3>Housekeeper found</h3>

                <p className={styles.description}>
                  Name:{" "}
                  <strong>
                    {housekeeper.firstName} {housekeeper.lastName}
                  </strong>
                </p>

                <p className={styles.description}>
                  Email: <strong>{housekeeper.email}</strong>
                </p>

                <p className={styles.description}>
                  Status: <strong>{housekeeper.status}</strong>
                </p>

                <p className={styles.description}>
                  Campus ID: <strong>{housekeeper.campusId}</strong>
                </p>
              </div>
            )}
          </section>

          
            <section className={styles.card}>
              <h2 className={styles.sectionTitle}>
                2. Select a residence
              </h2>

              <p className={styles.description}>
                Choose the residence where you want to manage shifts for this
                housekeeper.
              </p>

              {residences.length === 0 ? (
                <p className={styles.description}>
                  No residences to display.
                </p>
              ) : (
                <div className={styles.actionRow}>
                  {residences.map((residence) => (
                    <button
                      key={residence.id}
                      type="button"
                      className={`${styles.button} ${
                        selectedResidence?.id === residence.id
                          ? styles.selected
                          : ""
                      }`}
                      disabled={!housekeeper || shiftsLoading || assigningShiftId !== null ||
                        unassigningShiftId !== null}
                      onClick={() => {
                        setSelectedResidence(residence)
                        loadShifts(residence.id, selectedDate);}}
                    >
                      {residence.name}
                    </button>
                  ))}
                </div>
              )}

              {selectedResidence && (
                <p className={styles.description}>
                  Selected residence:{" "}
                  <strong>{selectedResidence.name}</strong>
                </p>
              )}

              
                <section className={styles.card}>
                    <h2 className={styles.sectionTitle}>
                    3. Manage shifts
                    </h2>

                    <label className={styles.fieldLabel} htmlFor="shift-date">
                    Select shift date
                    </label>

                    <input
                    className={styles.input}
                    id="shift-date"
                    type="date"
                    value={selectedDate ?? ""}
                    disabled={!selectedResidence || shiftsLoading ||
                        assigningShiftId !== null || unassigningShiftId !== null}
                    onChange={(event) => {
                        const date = event.target.value;
                        setSelectedDate(date);
                        if(selectedResidence)
                        {
                            loadShifts(selectedResidence.id, date);
                        }
                    }}
                    />

                    {shiftsLoading && <p>Loading shifts...</p>}

                    {shiftsError && (
                    <div className={`${styles.message} ${styles.error}`} role="alert">
                        {shiftsError}
                    </div>
                    )}

                    {assignmentError && (
                    <div
                        className={`${styles.message} ${styles.error}`}
                        role="alert"
                    >
                        {assignmentError}
                    </div>
                    )}

                    {!shiftsLoading && !shiftsError &&
                        availableShifts.length === 0 &&
                        assignedShifts.length === 0 && (
                    <p className={styles.description}>
                        No shifts found for this residence on this date.
                    </p>
                    )}

                    {!shiftsLoading && !shiftsError && availableShifts.length > 0 && (
                    <div>
                        {availableShifts.map((shift) => (
                        <div key={shift.id} className={styles.housekeeperDetails}>
                            <h3>Shift #{shift.id}</h3>

                            <p className={styles.description}>
                            Time: {shift.startTime} – {shift.endTime}
                            </p>

                            <p className={styles.description}>
                            Status: {shift.status}
                            </p>

                            <p className={styles.description}>
                            No operator assigned
                            </p>

                            <button
                            className={styles.button}
                            type="button"
                            onClick={() => assignHousekeeperToShift(shift.id)}
                            disabled={assigningShiftId !== null || unassigningShiftId !== null}
                            >
                            {assigningShiftId === shift.id
                                ? "Assigning..."
                                : "Assign housekeeper"}
                            </button>
                        </div>
                        ))}
                    </div>
                    )}

                    {unassignmentError && (
                      <div
                        className={`${styles.message} ${styles.error}`}
                        role="alert"
                      >
                        {unassignmentError}
                      </div>
                    )}

                    <h3>Assigned shifts</h3>

                    {!shiftsLoading && assignedShifts.length === 0 && (
                      <p className={styles.description}>
                        No assigned shifts for this residence on this date.
                      </p>
                    )}

                    {!shiftsLoading && assignedShifts.length > 0 && (
                      <div>
                        {assignedShifts.map((shift) => (
                          <div
                            key={shift.id}
                            className={styles.housekeeperDetails}
                          >
                            <h3>Shift #{shift.id}</h3>

                            <p className={styles.description}>
                              Time: {shift.startTime} – {shift.endTime}
                            </p>

                            <p className={styles.description}>
                              Status: {shift.status}
                            </p>

                            <p className={styles.description}>
                              Operator ID: {shift.operatorId}
                            </p>

                            <button
                              className={styles.button}
                              type="button"
                              onClick={() =>
                                unassignHousekeeperFromShift(shift.id)
                              }
                              disabled={unassigningShiftId !== null || assigningShiftId !== null}
                            >
                              {unassigningShiftId === shift.id
                                ? "Unassigning..."
                                : "Unassign"}
                            </button>
                          </div>
                        ))}
                      </div>
                    )}
                </section>
            </section>
        </div>
      </main>

      <AuthFooter />
    </section>
  );
}
