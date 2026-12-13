import type { Metadata } from "next";

import LegalPage from "@/components/legal/legal-page";
import styles from "@/components/legal/legal-page.module.css";

export const metadata: Metadata = {
  title: "Privacy Policy | Campus++",
  description: "How Campus++ collects, uses, and protects your data.",
};

export default function PrivacyPolicyPage() {
  return (
    <LegalPage title="Privacy Policy" lastUpdated="December 3, 2026">
      <section>
        <h2 className={styles.sectionTitle}>
          1. Data We Collect
        </h2>
        <p className={styles.paragraph}>
          Campus++ collects only the account details you provide (full name,
          email, optional phone number, gender, campus, and affiliation) along
          with your housing and room-cleaning requests.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          2. How We Use It
        </h2>
        <p className={styles.paragraph}>
          Your information is used solely to authenticate your account, manage
          your profile, and schedule or track campus cleaning and housing
          services.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          3. Security & Storage
        </h2>
        <p className={styles.paragraph}>
          Traffic is transmitted over HTTPS, passwords are stored as salted hashes, and authentication uses an HttpOnly refresh token cookie 
          to maintain user sessions. The application also uses browser storage 
          to remember theme and session preferences.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          4. Your Rights
        </h2>
        <p className={styles.paragraph}>
          You can view or update your personal details from your profile page at
          any time, or contact campus administration to request account
          deletion.
        </p>
      </section>
    </LegalPage>
  );
}
