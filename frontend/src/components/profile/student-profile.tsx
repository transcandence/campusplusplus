
"use client";

import { useEffect, useState } from "react";
import {
  UserRound,
  Mail,
  GraduationCap,
  MapPin,
  CalendarDays,
  House,
  Sparkles,
  ShieldCheck,
  Clock3,
  CircleAlert,
  LoaderCircle,
} from "lucide-react";

import { identityApi } from "../../lib/auth/api";
import styles from "./student-profile.module.css";

type User = Awaited<ReturnType<typeof identityApi.getMe>>;

function formatLabel(value: string) {
  return value
    .replaceAll("_", " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function formatDate(value: string) {
  return new Date(value).toLocaleDateString("en-US", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}

function getInitials(firstName: string, lastName: string) {
  return `${firstName.charAt(0)}${lastName.charAt(0)}`.toUpperCase();
}

export default function StudentProfile() {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;

    async function fetchProfile() {
      try {
        const profile = await identityApi.getMe();

        if (!cancelled) {
          setUser(profile);
        }
      } catch (err) {
        if (!cancelled) {
          setError(
            err instanceof Error
              ? err.message
              : "Unable to load your profile.",
          );
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    }

    fetchProfile();

    return () => {
      cancelled = true;
    };
  }, []);

  if (loading) {
    return (
      <main className={styles.page}>
        <div className={styles.loading}>
          <LoaderCircle className={styles.spinner} />
          <p>Loading your profile...</p>
        </div>
      </main>
    );
  }

  if (error || !user) {
    return (
      <main className={styles.page}>
        <div className={styles.error}>
          <CircleAlert className={styles.errorIcon} />
          <h2>Unable to load profile</h2>
          <p>{error || "Please log in and try again."}</p>
        </div>
      </main>
    );
  }

  const fullName = `${user.firstName} ${user.lastName}`;

  return (
    <main className={styles.page}>
      <div className={styles.container}>
        <header className={styles.pageHeading}>
          <div>
            <p className={styles.eyebrow}>YOUR CAMPUS++ ACCOUNT</p>
            <h1 className={styles.pageTitle}>My Profile</h1>
            <p className={styles.pageSubtitle}>
              Manage your personal information and campus life.
            </p>
          </div>
        </header>

        <section className={styles.profileCard}>
          <div className={styles.profileIdentity}>
            <div className={styles.avatar}>
              {getInitials(user.firstName, user.lastName)}
            </div>

            <div className={styles.profileText}>
              <h2 className={styles.profileName}>{fullName}</h2>

              <div className={styles.profileMeta}>
                <span className={styles.roleBadge}>
                  <GraduationCap size={15} />
                  Student
                </span>

                <span className={styles.profileEmail}>
                  <Mail size={15} />
                  {user.email}
                </span>
              </div>
            </div>
          </div>

          <span
            className={`${styles.statusBadge} ${
              user.status === "active"
                ? styles.statusActive
                : styles.statusOther
            }`}
          >
            <span className={styles.statusDot} />
            {formatLabel(user.status)}
          </span>
        </section>

        <section className={styles.section}>
          <div className={styles.sectionHeading}>
            <div>
              <h2 className={styles.sectionTitle}>Personal Information</h2>
              <p className={styles.sectionSubtitle}>
                Your basic account information.
              </p>
            </div>

            <UserRound className={styles.sectionIcon} />
          </div>

          <div className={styles.infoGrid}>
            <div className={styles.infoItem}>
              <span className={styles.infoLabel}>Full name</span>
              <span className={styles.infoValue}>{fullName}</span>
            </div>

            <div className={styles.infoItem}>
              <span className={styles.infoLabel}>Email address</span>
              <span className={styles.infoValue}>{user.email}</span>
            </div>

            <div className={styles.infoItem}>
              <span className={styles.infoLabel}>Affiliation</span>
              <span className={styles.infoValue}>
                {user.affiliation.toUpperCase()}
              </span>
            </div>

            <div className={styles.infoItem}>
              <span className={styles.infoLabel}>Campus</span>
              <span className={styles.infoValue}>
                <MapPin size={15} />
                {user.campus}
              </span>
            </div>

            <div className={styles.infoItem}>
              <span className={styles.infoLabel}>Account type</span>
              <span className={styles.infoValue}>
                {formatLabel(user.role)}
              </span>
            </div>

            <div className={styles.infoItem}>
              <span className={styles.infoLabel}>Member since</span>
              <span className={styles.infoValue}>
                <CalendarDays size={15} />
                {formatDate(user.createdAt)}
              </span>
            </div>
          </div>
        </section>

        <section className={styles.section}>
          <div className={styles.sectionHeading}>
            <div>
              <h2 className={styles.sectionTitle}>Campus Life</h2>
              <p className={styles.sectionSubtitle}>
                Your student services in one place.
              </p>
            </div>

            <Sparkles className={styles.sectionIcon} />
          </div>

          <div className={styles.featureGrid}>
            <article className={styles.featureCard}>
              <div className={styles.featureIcon}>
                <House size={21} />
              </div>

              <div className={styles.featureContent}>
                <h3>My Accommodation</h3>
                <p>
                  View your residence, room assignment, and stay details.
                </p>
                <span className={styles.comingSoon}>Coming soon</span>
              </div>
            </article>

            <article className={styles.featureCard}>
              <div className={styles.featureIcon}>
                <Sparkles size={21} />
              </div>

              <div className={styles.featureContent}>
                <h3>Cleaning Services</h3>
                <p>
                  Check your cleaning schedule and manage your requests.
                </p>
                <span className={styles.comingSoon}>Coming soon</span>
              </div>
            </article>
          </div>
        </section>

        <section className={styles.section}>
          <div className={styles.sectionHeading}>
            <div>
              <h2 className={styles.sectionTitle}>Account Security</h2>
              <p className={styles.sectionSubtitle}>
                Keep your account safe and secure.
              </p>
            </div>

            <ShieldCheck className={styles.sectionIcon} />
          </div>

          <div className={styles.securityCard}>
            <div className={styles.securityIcon}>
              <Clock3 size={21} />
            </div>

            <div className={styles.featureContent}>
              <h3>Active Sessions</h3>
              <p>
                Review the devices where your Campus++ account is currently
                signed in.
              </p>
              <span className={styles.comingSoon}>Session management coming soon</span>
            </div>
          </div>
        </section>
      </div>
    </main>
  );
}
