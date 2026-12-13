import styles from "./status-badge.module.css";

type StatusBadgeProps = {
  status: string;
  showDot?: boolean;
  variant?: "default" | "profile";
};

export default function StatusBadge({
  status,
  showDot = false,
  variant = "default",
}: StatusBadgeProps) {
  let statusClass = styles.warning;

  switch (status) {
    case "active":
    case "completed":
      statusClass = styles.success;
      break;

    case "pending":
      statusClass = styles.warning;
      break;

    case "scheduled":
      statusClass = styles.information;
      break;

    case "cancelled":
    case "rejected":
      statusClass = styles.error;
      break;
  }

  return (
    <span
      className={`${styles.badge} ${styles[variant]} ${statusClass}`}
    >
      {showDot && <span className={styles.dot} />}
      {status}
    </span>
  );
}