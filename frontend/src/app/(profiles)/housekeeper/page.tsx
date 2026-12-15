"use client";

import { useState, useEffect } from "react";
import { MapPin } from "lucide-react";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import type { CleaningShift, CleaningTask } from "@platform/api-client";
import { housingApi } from "@/lib/auth/api";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import { getApiErrorMessage } from "@/lib/utils/problem-details";
import styles from "./page.module.css";
import AccessDenied from "@/components/auth/access-denied/access-denied";

type TaskBlock = "morning" | "afternoon";

type HousekeeperTask = {
  task: CleaningTask;
  shift: CleaningShift;
};

const EMPTY_COUNTS: Record<TaskBlock, number> = {
  morning: 0,
  afternoon: 0,
};

export default function HousekeeperPage() {
  const [tasks, setTasks] = useState<HousekeeperTask[]>([]);
  const [initialCounts, setInitialCounts] =
    useState<Record<TaskBlock, number>>(EMPTY_COUNTS);
  const [activeBlock, setActiveBlock] = useState<TaskBlock>("morning");

  const [isLoading, setIsLoading] = useState(true);
  const [isProcessing, setIsProcessing] = useState(false);
  const [error, setError] = useState("");

  const { shouldWait, isUnauthorized } = useAuthRedirect({
    whenUnauthenticated: "/login?returnTo=%2Fhousekeeper",
    requiredWorkerRole: "housekeeper_operator",
  });

  useEffect(() => {
    if (shouldWait) return;
    
    let cancelled = false;

    async function loadTasks() {
      try {
        setIsLoading(true);
        setError("");

        const shifts = await housingApi.listMyShifts();
        if (cancelled) 
          return;

        const activeShifts = shifts.filter(
          (shift) =>
            shift.status !== "completed" && shift.status !== "cancelled",
        );

        const perShift = await Promise.all(
          activeShifts.map(async (shift) => {
            const shiftTasks = await housingApi.listCleaningTasks({
              shiftId: shift.id,
            });

            const counts: Record<TaskBlock, number> = {
              morning: 0,
              afternoon: 0,
            };

            shiftTasks.forEach((task) => {
              counts[task.block] += 1;
            });

            return {
              shift,
              counts,
              tasks: shiftTasks.filter(
                (task) =>
                  task.status === "pending" || task.status === "in_progress",
              ),
            };
          }),
        );

        if (cancelled) 
          return;

        const combinedTasks: HousekeeperTask[] = [];
        const counts: Record<TaskBlock, number> = {
          morning: 0,
          afternoon: 0,
        };

        perShift.forEach(
          ({ shift, counts: shiftCounts, tasks: shiftTasks }) => {
            counts.morning += shiftCounts.morning;
            counts.afternoon += shiftCounts.afternoon;

            shiftTasks.forEach((task) => {
              combinedTasks.push({ task, shift });
            });
          },
        );

        setTasks(combinedTasks);
        setInitialCounts(counts);

        const morningRemaining = combinedTasks.filter(
          (item) => item.task.block === "morning",
        ).length;

        const afternoonRemaining = combinedTasks.filter(
          (item) => item.task.block === "afternoon",
        ).length;

        setActiveBlock(
          morningRemaining > 0
            ? "morning"
            : afternoonRemaining > 0
              ? "afternoon"
              : "morning",
        );
      } catch (err) {
         if (!cancelled) {
          setError(getApiErrorMessage(err, "Unable to load your tasks."));
        } 
      } finally {
        if(!cancelled)
        {
          setIsLoading(false);
        }
    }
  }

    loadTasks();

    return () => {
      cancelled = true;
    };
  }, [shouldWait]);

  const morningTasks = tasks.filter(
    (item) => item.task.block === "morning",
  );

  const afternoonTasks = tasks.filter(
    (item) => item.task.block === "afternoon",
  );

  const blockTasks =
    activeBlock === "morning" ? morningTasks : afternoonTasks;

  const currentTask = blockTasks[0];
  const blockTotal = initialCounts[activeBlock];
  const blockProcessed = Math.max(blockTotal - blockTasks.length, 0);

  async function handleNextTask() {
    if (!currentTask || isProcessing) return;

    try {
      setIsProcessing(true);
      setError("");

      const task = currentTask.task;

      if (task.status === "pending") {
        await housingApi.startCleaningTask(task.id);

        setTasks((previous) =>
          previous.map((item) =>
            item.task.id === task.id
              ? {
                  ...item,
                  task: {
                    ...item.task,
                    status: "in_progress",
                  },
                }
              : item,
          ),
        );

        return;
      }

      if (task.status === "in_progress") {
        await housingApi.completeCleaningTask(task.id);
        setTasks((previous) =>
          previous.filter((item) => item.task.id !== task.id),
        );
      }
    } catch (err) {
      setError(getApiErrorMessage(err, "Unable to process this task."));
    } finally {
      setIsProcessing(false);
    }
  }

  async function handleSkipTask() {
    if (!currentTask || isProcessing) return;

    try {
      setIsProcessing(true);
      setError("");

      const taskId = currentTask.task.id;

      await housingApi.skipCleaningTask(taskId);

      setTasks((previous) =>
        previous.filter((item) => item.task.id !== taskId),
      );
    } catch (err) {
      setError(getApiErrorMessage(err, "Unable to skip this task."));
    } finally {
      setIsProcessing(false);
    }
  }

  if (shouldWait) {
    return (
      <>
        <AuthHeader variant="solid" />

        <main className={styles.container}>
          <h1>My Cleaning Tasks</h1>
          <p className={styles.message}>
            Checking access permission...
          </p>
        </main>

        <AuthFooter />
      </>
    );
  }
  if (isUnauthorized) {
    return <AccessDenied />;
  }

  if (isLoading) {
    return (
      <>
        <AuthHeader variant="solid" />

        <main className={styles.container}>
          <h1>My Cleaning Tasks</h1>
          <p className={styles.message}>Loading your tasks...</p>
        </main>

        <AuthFooter />
      </>
    );
  }

  if (error && tasks.length === 0) {
    return (
      <>
        <AuthHeader variant="solid" />

        <main className={styles.container}>
          <h1>My Cleaning Tasks</h1>
          <p className={styles.message}>{error}</p>
        </main>

        <AuthFooter />
      </>
    );
  }

  return (
    <>
      <main className={styles.container}>
        <h1>My Cleaning Tasks</h1>

        <div
          className={styles.tabs}
          role="tablist"
          aria-label="Cleaning blocks"
        >
          <button
            type="button"
            role="tab"
            aria-selected={activeBlock === "morning"}
            className={`${styles.tab} ${
              activeBlock === "morning" ? styles.tabActive : ""
            }`}
            onClick={() => setActiveBlock("morning")}
          >
            Morning
            <span className={styles.tabCount}>
              {morningTasks.length}
            </span>
          </button>

          <button
            type="button"
            role="tab"
            aria-selected={activeBlock === "afternoon"}
            className={`${styles.tab} ${
              activeBlock === "afternoon" ? styles.tabActive : ""
            }`}
            onClick={() => setActiveBlock("afternoon")}
          >
            Afternoon
            <span className={styles.tabCount}>
              {afternoonTasks.length}
            </span>
          </button>
        </div>

        {error && <p className={styles.message}>{error}</p>}

        {currentTask ? (
          <section className={styles.card}>
            <MapPin size={24} />

            <h2>{currentTask.task.dormUnitCode}</h2>

            <p>
              {currentTask.task.residenceName} · Building{" "}
              {currentTask.task.buildingCode} · Floor{" "}
              {currentTask.task.floorNumber} ·{" "}
              {currentTask.task.dormUnitType}
            </p>

            {currentTask.task.plannedStartTime && (
              <p>
                Planned {currentTask.task.plannedStartTime}
                {currentTask.task.plannedEndTime
                  ? ` – ${currentTask.task.plannedEndTime}`
                  : ""}
              </p>
            )}

            <p>{currentTask.shift.shiftDate}</p>
            <p>{currentTask.task.block}</p>

            <span>
              Task {blockProcessed + 1} of {blockTotal}
            </span>

            <div className={styles.actions}>
              <button
                type="button"
                onClick={handleSkipTask}
                className={styles.skipButton}
                disabled={isProcessing}
              >
                Skip
              </button>

              <button
                type="button"
                onClick={handleNextTask}
                className={styles.nextButton}
                disabled={isProcessing}
              >
                {isProcessing
                  ? "Processing..."
                  : currentTask.task.status === "pending"
                    ? "Start task"
                    : "Complete task"}
              </button>
            </div>
          </section>
        ) : (
          <p className={styles.message}>
            {blockTotal === 0
              ? `No ${activeBlock} tasks.`
              : `All ${activeBlock} tasks completed!`}
          </p>
        )}
      </main>
    </>
  );
}
