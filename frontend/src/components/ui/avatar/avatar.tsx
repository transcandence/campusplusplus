
import { UserRound } from "lucide-react";
import styles from "./avatar.module.css";

export type AvatarProps = {
  iconSize?: number;
};

export default function Avatar({ iconSize = 32 }: AvatarProps) {
  return (
    <div className={styles.avatar} aria-hidden="true">
      <UserRound size={iconSize} strokeWidth={1.8} />
    </div>
  );
}
