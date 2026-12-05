"use client";

import { useEffect, useState } from "react";
import {
  UserRound,
  Mail,
  GraduationCap,
  CircleAlert,
  LoaderCircle,
  Pencil,
  Save,
  X,
  Sparkles,
  Building2,
  ArrowRight,
} from "lucide-react";
import { useRouter } from "next/navigation";
import { identityApi } from "../../lib/auth/api";
import styles from "./student-profile.module.css";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";

type User = Awaited<ReturnType<typeof identityApi.getMe>>;
type Gender = "male" | "female" | "other" | "";

type ProfileForm = {
  fullName: string;
  email: string;
  phone: string;
  gender: Gender;
};

function formatLabel(value: string) {
  return value.replaceAll("_", " ").replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function getInitials(firstName: string, lastName: string) {
  return `${firstName.charAt(0)}${lastName.charAt(0)}`.toUpperCase();
}

export default function StudentProfile() {
  const router = useRouter();
  const { isLoading, isAuthenticated } = useAuthRedirect({
  whenUnauthenticated: "/login",
  });

  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [isEditing, setIsEditing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [saveSuccess, setSaveSuccess] = useState("");

  const [formData, setFormData] = useState<ProfileForm>({
    fullName: "",
    email: "",
    phone: "",
    gender: "",
  });

  useEffect(() => {
    if (isLoading || !isAuthenticated) 
        return;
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
  }, [isLoading, isAuthenticated]);

  function handleEdit() {
    if (!user) return;

    setFormData({
      fullName: `${user.firstName} ${user.lastName}`,
      email: user.email,
      phone: "",
      gender: "",
    });

    setSaveError("");
    setSaveSuccess("");
    setIsEditing(true);
  }

  function handleCancel() {
    setIsEditing(false);
    setSaveError("");
  }

  function handleChange(field: keyof ProfileForm, value: string) {
    setFormData((previous) => ({
      ...previous,
      [field]: value,
    }));
  }

  async function handleSave() {
    const fullName = formData.fullName.trim();
    const email = formData.email.trim();

    if (!fullName || !email) {
      setSaveError("Full name and email are required.");
      return;
    }

    setSaving(true);
    setSaveError("");
    setSaveSuccess("");

    try {
      const updatedUser = await identityApi.updateMe({
        fullName,
        email,
        ...(formData.phone.trim()
          ? { phone: formData.phone.trim() }
          : {}),
        ...(formData.gender
          ? { gender: formData.gender }
          : {}),
      });

      setUser(updatedUser);
      setIsEditing(false);
      setSaveSuccess("Your profile has been updated successfully.");
    } catch (err) {
      setSaveError(
        err instanceof Error
          ? err.message
          : "Unable to update your profile. Please try again.",
      );
    } finally {
      setSaving(false);
    }
  }

  if (loading) {
    return (
      <div className={styles.page}>
        <div className={styles.loading}>
          <LoaderCircle className={styles.spinner} />
          <p>Loading your profile...</p>
        </div>
      </div>
    );
  }

  if (error || !user) {
    return (
      <div className={styles.page}>
        <div className={styles.error}>
          <CircleAlert className={styles.errorIcon} />
          <h2>Unable to load profile</h2>
          <p>{error || "Please log in and try again."}</p>
        </div>
      </div>
    );
  }

  const fullName = `${user.firstName} ${user.lastName}`;

  return (
    <div className={styles.page}>
      <div className={styles.container}>
        <header className={styles.pageHeading}>
          <p className={styles.eyebrow}>YOUR CAMPUS++ ACCOUNT</p>
          <h1 className={styles.pageTitle}>My Profile</h1>
          <p className={styles.pageSubtitle}>
            Manage your personal information.
          </p>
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
              <h2 className={styles.sectionTitle}>
                Personal Information
              </h2>
              <p className={styles.sectionSubtitle}>
                Your basic account information.
              </p>
            </div>

            {!isEditing ? (
              <button
                type="button"
                className={styles.editButton}
                onClick={handleEdit}
              >
                <Pencil size={16} />
                Edit Profile
              </button>
            ) : (
              <button
                type="button"
                className={styles.cancelButton}
                onClick={handleCancel}
                disabled={saving}
              >
                <X size={16} />
                Cancel
              </button>
            )}
          </div>

          {saveSuccess && (
            <p className={styles.successMessage}>{saveSuccess}</p>
          )}

          {saveError && (
            <p className={styles.formError}>
              <CircleAlert size={16} />
              {saveError}
            </p>
          )}

          {isEditing ? (
            <div className={styles.editForm}>
              <div className={styles.formField}>
                <label htmlFor="fullName">Full name</label>
                <input
                  id="fullName"
                  type="text"
                  value={formData.fullName}
                  onChange={(e) =>
                    handleChange("fullName", e.target.value)
                  }
                  maxLength={150}
                  required
                />
              </div>

              <div className={styles.formField}>
                <label htmlFor="email">Email address</label>
                <input
                  id="email"
                  type="email"
                  value={formData.email}
                  onChange={(e) =>
                    handleChange("email", e.target.value)
                  }
                  maxLength={254}
                  required
                />
              </div>

              <div className={styles.formField}>
                <label htmlFor="phone">Phone number</label>
                <input
                  id="phone"
                  type="tel"
                  value={formData.phone}
                  onChange={(e) =>
                    handleChange("phone", e.target.value)
                  }
                  maxLength={20}
                  placeholder="Enter your phone number"
                />
              </div>

              <div className={styles.formField}>
                <label htmlFor="gender">Gender</label>
                <select
                  id="gender"
                  value={formData.gender}
                  onChange={(e) =>
                    handleChange("gender", e.target.value)
                  }
                >
                  <option value="">Select gender</option>
                  <option value="male">Male</option>
                  <option value="female">Female</option>
                  <option value="other">Other</option>
                </select>
              </div>

              <div className={styles.formActions}>
                <button
                  type="button"
                  className={styles.cancelButton}
                  onClick={handleCancel}
                  disabled={saving}
                >
                  Cancel
                </button>

                <button
                  type="button"
                  className={styles.saveButton}
                  onClick={handleSave}
                  disabled={saving}
                >
                  {saving ? (
                    <LoaderCircle size={16} className={styles.spinner} />
                  ) : (
                    <Save size={16} />
                  )}
                  {saving ? "Saving..." : "Save Changes"}
                </button>
              </div>
            </div>
          ) : (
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
                <span className={styles.infoValue}>{user.campus}</span>
              </div>

              <div className={styles.infoItem}>
                <span className={styles.infoLabel}>Account type</span>
                <span className={styles.infoValue}>
                  {formatLabel(user.role)}
                </span>
              </div>
            </div>
          )}
        </section>

        <section className={styles.accommodationSection}>
        <div className={styles.accommodationHeader}>
          <div className={styles.accommodationIcon}>
            <Building2 size={22} />
          </div>

          <div>
            <h2>My Accommodation</h2>
            <p>Your current university accommodation details.</p>
          </div>

          <span className={styles.statusBadge}>
            Active
          </span>
        </div>

        <div className={styles.accommodationDetails}>
          <div>
            <span>Unit ID</span>
            <strong>DORM-A-204</strong>
          </div>

          <div>
            <span>Start Date</span>
            <strong>September 1, 2026</strong>
          </div>

          <div>
            <span>End Date</span>
            <strong>June 30, 2027</strong>
          </div>
        </div>

        <button
          type="button"
          className={styles.accommodationButton}
          onClick={() => router.push("/accommodation")}
        >
          View Accommodation
          <ArrowRight size={16} />
        </button>
      </section>

        <section className={styles.cleaningSection}>
          <div className={styles.cleaningContent}>
            <div className={styles.cleaningIcon}>
              <Sparkles size={22} />
            </div>

            <div>
              <h2>Need cleaning assistance?</h2>
              <p>
                Submit a request for cleaning services at your accommodation.
              </p>
            </div>
          </div>

          <button
            type="button"
            className={styles.cleaningButton}
            onClick={() => router.push("/cleaning/request")}
          >
            Submit a Cleaning Request
          </button>
        </section>

        <section className={styles.cleaningSection}>
        <div className={styles.cleaningContent}>
          <div className={styles.cleaningIcon}>
            <Sparkles size={22} />
          </div>

          <div>
            <h2>My Cleaning Requests</h2>
            <p>
              View your cleaning bookings and track their status.
            </p>
          </div>
        </div>

        <button
          type="button"
          className={styles.cleaningButton}
          onClick={() => router.push("/cleaning/requests")}
        >
          View My Requests
          <ArrowRight size={16} />
        </button>
      </section>
      </div>
    </div>
  );
}
