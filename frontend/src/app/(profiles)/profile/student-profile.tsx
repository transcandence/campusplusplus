
"use client";

import { useState , useEffect} from "react";
import {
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
  UserRound,
} from "lucide-react";
import { useRouter } from "next/navigation";
import { useAuth } from "@/providers/auth-provider";
import styles from "./student-profile.module.css";
import { identityApi, housingApi } from "@/lib/auth/api";
import { ApiError } from "@platform/api-client";
import Avatar from "@/components/ui/avatar/avatar";
import StatusBadge from "@/components/ui/status-badge/status-badge";
import { getApiErrorMessage } from "@/lib/utils/problem-details";


type Stay = Awaited<ReturnType<typeof housingApi.getMyStay>>;

type Gender = "male" | "female" | "";

type ProfileForm = {
  fullName: string;
  email: string;
  phone: string;
  gender: Gender;
};


export default function StudentProfile(){

  const router = useRouter();
  const { user, isLoading, updateUser } = useAuth();

  const [stay, setStay] = useState<Stay | null>(null);
  const [stayError, setStayError] = useState<string | null>(null);
  const [stayLoading, setStayLoading] = useState(true);

  useEffect(() => {

  if (isLoading || !user || user.role !== "student") {
    return;
  }

  let canceled = false;

  async function fetchStay() {
    try {
      const data = await housingApi.getMyStay();

      if (!canceled) {
        setStay(data);
        setStayError(null);
      }
    } catch (err) {
      if (!canceled) {
        setStay(null);

        if (err instanceof ApiError && err.status === 404) {
          setStayError("You don't have an accommodation yet.");
        } else {
          setStayError(
            getApiErrorMessage(
              err,
              "Failed to load your accommodation.",
            ),
          );
        }
      }
    } finally {
      if (!canceled) {
        setStayLoading(false);
      }
    }
  }

  fetchStay();

  return () => {
    canceled = true;
  };
  }, [isLoading, user]);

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

  function handleEdit() {
    if (!user) 
      return;

    setFormData({
      fullName: `${user.firstName} ${user.lastName}`,
      email: user.email,
      phone: user.phone ?? "",
      gender:
        user.gender === "male" || user.gender === "female"
          ? user.gender
          : "",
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
    const phone = formData.phone.trim();

    if (!fullName || !email) {
      setSaveError("Full name and email are required.");
      return;
    }

    if (phone.length > 20) {
      setSaveError("Phone number cannot exceed 20 characters.");
      return;
    }

    setSaving(true);
    setSaveError("");
    setSaveSuccess("");

    try {
      const updatedUser = await identityApi.updateMe({
      fullName,
      email,
        ...(phone ? { phone } : {}),
        ...(formData.gender ? { gender: formData.gender } : {}),
    });


      updateUser(updatedUser);
      setIsEditing(false);
      setSaveSuccess("Your profile has been updated successfully.");
    } catch (err) {
      setSaveError(
        getApiErrorMessage(
          err,
          "Unable to update your profile. Please try again.",
        ),
      );
    } 
    finally {
      setSaving(false);
    }
  }

  if (isLoading) {
    return (
      <div className={styles.page}>
        <div className={styles.loading}>
          <LoaderCircle className={styles.spinner} />
          <p>Loading your profile...</p>
        </div>
      </div>
    );
  }
  if (!user) 
    return null;
  if (user.role !== "student") {
  return (
    <div className={styles.page}>
      <div className={styles.container}>
        <section className={styles.profileCard}>
          <h1>Access Denied</h1>
          <p>You don't have permission to access this page.</p>

          <button
            type="button"
            onClick={() => {

               if (user.role === "admin") {
                  router.push("/admin");
                    return;
              }
              if (user.role === "worker") {
                switch (user.workerRole) {
                  case "housing_manager":
                    router.push("/housingmanager");
                    break;
                  case "housing_operator":
                    router.push("/housingoperator");
                    break;
                  case "housekeeper_supervisor":
                    router.push("/housekeepersupervisor");
                    break;
                  case "housekeeper_operator":
                    router.push("/housekeeper");
                    break;
                  default:
                    router.push("/login");
                }
              } else {
                router.push("/login");
              }
            }}
          >
              <ArrowRight size={30} />
             <span>Back to Your Dashboard</span>
          </button>
        </section>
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
            <Avatar />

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

          <StatusBadge
          status={user.status}
          showDot
          variant="profile"
        />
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
                <span className={styles.infoLabel}>Phone number</span>
                <span className={styles.infoValue}>{user.phone ? user.phone : "None"}</span>
              </div>

              <div className={styles.infoItem}>
                <span className={styles.infoLabel}>Gender</span>
                <span className={styles.infoValue}>{user.gender ? user.gender : "None"}</span>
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
        </div>

        {stayLoading ? (
          <p className={styles.sectionSubtitle}>
            Loading your accommodation details...
          </p>
        ) : stayError ? (
          <p className={styles.sectionSubtitle}>
            {stayError}
          </p>
        ) : stay ? (
          <>
            <div className={styles.accommodationDetails}>
              <div>
                <span>Unit ID</span>
                <strong>{stay.dormUnitId}</strong>
              </div>

              <div>
                <span>Start Date</span>
                <strong>{stay.startDate}</strong>
              </div>

              <div>
                <span>End Date</span>
                <strong>{stay.endDate}</strong>
              </div>
            </div>

            <p className={styles.sectionSubtitle}>
              Status: <strong>{stay.status}</strong>
            </p>
          </>
        ) : null}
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
