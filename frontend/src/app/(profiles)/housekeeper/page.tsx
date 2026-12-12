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


type HousekeeperTask = {
  task: CleaningTask;
  shift: CleaningShift;
};

export default function HousekeeperPage() {
  
    const [tasks, setTasks] = useState<HousekeeperTask[]>([]);
    const [totalTasks, setTotalTasks] = useState(0);
    const [processedTasks, setProcessedTasks] = useState(0);

    const [isLoading, setIsLoading] = useState(true);
    const [isProcessing, setIsProcessing] = useState(false);
    const [error, setError] = useState("");

    const { shouldWait } = useAuthRedirect({
    whenUnauthenticated: "/login?returnTo=%2Fhousekeeper",
    requiredWorkerRole: "housekeeper_operator",
    whenUnauthorized: "/",
    });

    useEffect(() => {
    if (shouldWait) return;

    async function loadTasks() {
        try {
        setIsLoading(true);
        setError("");

        const shifts = await housingApi.listMyShifts();
        
        const activeShifts = shifts.filter(
        (shift) => shift.status !== "completed" && shift.status !== "cancelled",
        );

        const tasksByShift = await Promise.all(
        activeShifts.map(async (shift) => {
            const shiftTasks = await housingApi.listCleaningTasks({
            shiftId: shift.id,
            });

            return shiftTasks.filter((task) =>
                task.status === "pending" ||
                task.status === "in_progress",      );
        }),
        );

        const combinedTasks: HousekeeperTask[] = [];

        activeShifts.forEach((shift, index) => {
        tasksByShift[index].forEach((task) => {
            combinedTasks.push({
            task,
            shift,
            });
        });
        });

        setTasks(combinedTasks);
        setTotalTasks(combinedTasks.length);

        }catch (err) {
        setError(getApiErrorMessage(err, "Unable to load your tasks."),
        );
        } finally {
        setIsLoading(false);
        }
    }

    loadTasks();
    }, [shouldWait]);

    const currentTask = tasks[0];

    if (shouldWait) {
    return (
        <>
        <AuthHeader variant="solid" />
        <main className={styles.container}>
            <h1>My Cleaning Tasks</h1>
            <p className={styles.message}>Checking access permission...</p>
        </main>
        <AuthFooter />
        </>
    );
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


    async function handleNextTask() {
    if (!currentTask || isProcessing) 
        return;

    try {
        setIsProcessing(true);
        setError("");

        const task = currentTask.task;

        if (task.status === "pending") {
            await housingApi.startCleaningTask(task.id);
        }

        await housingApi.completeCleaningTask(task.id);

        setTasks((previous) => previous.filter((item) => item.task.id !== task.id),
        );
        setProcessedTasks((previous) => previous + 1);
    } catch (err) {
        setError(getApiErrorMessage(err, "Unable to complete this task."),);
    } finally {
        setIsProcessing(false);
    }
    }


    async function handleSkipTask() {
    if (!currentTask || isProcessing) 
        return;

    try {
        setIsProcessing(true);
        setError("");

        const taskId = currentTask.task.id;

        await housingApi.skipCleaningTask(taskId);

        setTasks((previous) => previous.filter((item) => item.task.id !== taskId),
        );
        setProcessedTasks((previous) => previous + 1);
    } catch (err) {
        setError(getApiErrorMessage(err, "Unable to skip this task."),);
    } finally {
        setIsProcessing(false);
    }
    }
 
  
  return (
    <>
      <AuthHeader variant="solid" />

      <main className={styles.container}>
        <h1>My Cleaning Tasks</h1>

        {error && <p className={styles.message}>{error}</p>}

        {currentTask ? (
          <section className={styles.card}>
            <MapPin size={24} />
            <h2>{currentTask.task.dormUnitCode}</h2>
            <p>
              {currentTask.task.residenceName} · Building{" "}
              {currentTask.task.buildingCode} · Floor{" "}
              {currentTask.task.floorNumber} · {currentTask.task.dormUnitType}
            </p>
            <p>{currentTask.shift.shiftDate}</p>
            <p>{currentTask.shift.block}</p>

            <span>
              Task {processedTasks + 1} of {totalTasks}
            </span>

            <div className={styles.actions}>
                <button
                    onClick={handleSkipTask}
                    className={styles.skipButton}
                    disabled={isProcessing}
                >
                    Skip
                </button>

                <button
                    onClick={handleNextTask}
                    className={styles.nextButton}
                    disabled={isProcessing}
                >
                    Complete task
                </button>
            </div>
          </section>
        ) : (
          <p className={styles.message}>All tasks completed!</p>
        )}
      </main>

      <AuthFooter />
    </>
  );
}
