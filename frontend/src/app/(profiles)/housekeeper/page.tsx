"use client";

import { useState } from "react";
import { MapPin } from "lucide-react";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";

import styles from "./page.module.css";

const tasks = [
  { id: 1, residence: "Residence A", building: "Building 1", room: "Room 204" },
  { id: 2, residence: "Residence B", building: "Building 2", room: "Room 105" },
  { id: 3, residence: "Residence A", building: "Building 1", room: "Room 310" },
];

export default function HousekeeperPage() {
  const [currentTask, setCurrentTask] = useState(0);

  function handleSkipTask() {
    setCurrentTask((previous) => previous + 1);
}

  const task = tasks[currentTask];

  function handleNextTask() {
    setCurrentTask((previous) => previous + 1);
  }

  return (
    <>
      <AuthHeader variant="solid" />

      <main className={styles.container}>
        <h1>My Cleaning Tasks</h1>

        {task ? (
          <section className={styles.card}>
            <MapPin size={24} />
            <h2>{task.room}</h2>
            <p>{task.residence}</p>
            <p>{task.building}</p>

            <span>
              Task {currentTask + 1} of {tasks.length}
            </span>

            <div className={styles.actions}>
                <button
                    onClick={handleSkipTask}
                    className={styles.skipButton}
                >
                    Skip
                </button>

                <button
                    onClick={handleNextTask}
                    className={styles.nextButton}
                >
                    Next task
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
